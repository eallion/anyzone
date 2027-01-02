//go:build server

package main

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"testing/fstest"

	"anyzone/internal/core/config"
	"anyzone/internal/core/store"
)

func newServerTestApp(t *testing.T) *App {
	t.Helper()
	configPath := filepath.Join(t.TempDir(), "anyzone.json")
	s, err := store.NewStoreAt(configPath)
	if err != nil {
		t.Fatalf("NewStoreAt failed: %v", err)
	}
	return newAppWithStore(s)
}

func newTestHandler(t *testing.T, app *App, opts httpServerOptions) http.Handler {
	t.Helper()
	staticFS := fstest.MapFS{
		"index.html":    &fstest.MapFile{Data: []byte("<!DOCTYPE html><html><head><script type=\"module\" src=\"./assets/app.js\"></script></head><body><div id=\"root\"></div></body></html>")},
		"assets/app.js": &fstest.MapFile{Data: []byte("console.log('anyzone');")},
	}
	h, err := newHTTPHandler(app, staticFS, opts)
	if err != nil {
		t.Fatalf("newHTTPHandler failed: %v", err)
	}
	return h
}

func newRPCServer(t *testing.T, app *App, opts httpServerOptions) (*httptest.Server, *http.Client) {
	t.Helper()
	srv := httptest.NewServer(newTestHandler(t, app, opts))
	t.Cleanup(srv.Close)
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("cookiejar.New failed: %v", err)
	}
	return srv, &http.Client{Jar: jar}
}

func rpcRequest(t *testing.T, client *http.Client, baseURL, method string, args ...any) (*http.Response, map[string]any) {
	t.Helper()
	if args == nil {
		args = []any{}
	}
	body, err := json.Marshal(map[string]any{"args": args})
	if err != nil {
		t.Fatalf("marshal rpc args failed: %v", err)
	}
	req, err := http.NewRequest(http.MethodPost, baseURL+"/api/rpc/"+method, bytes.NewReader(body))
	if err != nil {
		t.Fatalf("new request failed: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-AnyZone-Request", "1")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("rpc %s failed: %v", method, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read response failed: %v", err)
	}
	var decoded map[string]any
	_ = json.Unmarshal(raw, &decoded)
	return resp, decoded
}

func requireStatus(t *testing.T, resp *http.Response, decoded map[string]any, want int) {
	t.Helper()
	if resp.StatusCode != want {
		t.Fatalf("expected status %d, got %d body=%v", want, resp.StatusCode, decoded)
	}
}

func TestRPCAuthAndCSRF(t *testing.T) {
	app := newServerTestApp(t)
	srv, client := newRPCServer(t, app, httpServerOptions{})

	resp, decoded := rpcRequest(t, client, srv.URL, "ListAccounts")
	requireStatus(t, resp, decoded, http.StatusUnauthorized)

	noHeaderReq, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/rpc/ListAccounts", strings.NewReader(`{"args":[]}`))
	noHeaderResp, err := http.DefaultClient.Do(noHeaderReq)
	if err != nil {
		t.Fatalf("request without header failed: %v", err)
	}
	noHeaderResp.Body.Close()
	if noHeaderResp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 without custom header, got %d", noHeaderResp.StatusCode)
	}

	evilReq, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/rpc/ListAccounts", strings.NewReader(`{"args":[]}`))
	evilReq.Header.Set("X-AnyZone-Request", "1")
	evilReq.Header.Set("Origin", "http://evil.example")
	evilResp, err := http.DefaultClient.Do(evilReq)
	if err != nil {
		t.Fatalf("request with evil origin failed: %v", err)
	}
	evilResp.Body.Close()
	if evilResp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for foreign origin, got %d", evilResp.StatusCode)
	}

	rebindingReq, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/rpc/GetSettings", strings.NewReader(`{"args":[]}`))
	rebindingReq.Host = "evil.example"
	rebindingReq.Header.Set("X-AnyZone-Request", "1")
	rebindingReq.Header.Set("Origin", "http://evil.example")
	rebindingResp, err := http.DefaultClient.Do(rebindingReq)
	if err != nil {
		t.Fatalf("request with forged host/origin failed: %v", err)
	}
	rebindingResp.Body.Close()
	if rebindingResp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for forged host/origin rebinding request, got %d", rebindingResp.StatusCode)
	}

	resp, decoded = rpcRequest(t, client, srv.URL, "NoSuchMethod")
	requireStatus(t, resp, decoded, http.StatusNotFound)
	resp, decoded = rpcRequest(t, client, srv.URL, "startup", "x")
	requireStatus(t, resp, decoded, http.StatusNotFound)
	resp, decoded = rpcRequest(t, client, srv.URL, "checkUnlockedKey")
	requireStatus(t, resp, decoded, http.StatusNotFound)

	resp, decoded = rpcRequest(t, client, srv.URL, "VerifyPin", "1234")
	requireStatus(t, resp, decoded, http.StatusBadRequest)
	for _, c := range resp.Cookies() {
		if c.Name == "anyzone_session" && c.Value != "" {
			t.Fatal("failed VerifyPin must not issue a session cookie")
		}
	}
	resp, decoded = rpcRequest(t, client, srv.URL, "ListAccounts")
	requireStatus(t, resp, decoded, http.StatusUnauthorized)

	resp, decoded = rpcRequest(t, client, srv.URL, "SetupPin", "1234")
	requireStatus(t, resp, decoded, http.StatusOK)
	var sessionCookie *http.Cookie
	for _, c := range resp.Cookies() {
		if c.Name == "anyzone_session" {
			sessionCookie = c
		}
	}
	if sessionCookie == nil || sessionCookie.Value == "" {
		t.Fatal("expected SetupPin to set anyzone_session cookie")
	}
	if !sessionCookie.HttpOnly || sessionCookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("unexpected cookie attributes: %#v", sessionCookie)
	}
	if sessionCookie.Secure {
		t.Fatal("cookie must not be Secure when secureCookie=false")
	}
	rawSetCookie := resp.Header.Get("Set-Cookie")
	if !strings.Contains(rawSetCookie, "HttpOnly") || !strings.Contains(rawSetCookie, "SameSite=Lax") || strings.Contains(rawSetCookie, "Secure") {
		t.Fatalf("unexpected Set-Cookie header: %q", rawSetCookie)
	}

	resp, decoded = rpcRequest(t, client, srv.URL, "AddAccount", "TestCF", config.ProviderCloudflare, `{"api_token":"test-token-value"}`, "")
	requireStatus(t, resp, decoded, http.StatusOK)
	accounts, ok := decoded["result"].([]any)
	if !ok || len(accounts) != 0 {
		// AddAccount returns the created account object, not the list.
		if obj, ok := decoded["result"].(map[string]any); !ok || obj["id"] == "" {
			t.Fatalf("unexpected AddAccount result: %v", decoded)
		}
	}
	var accountID string
	if obj, ok := decoded["result"].(map[string]any); ok {
		accountID, _ = obj["id"].(string)
	}
	if accountID == "" {
		t.Fatal("expected AddAccount to return created account id")
	}

	resp, decoded = rpcRequest(t, client, srv.URL, "GetAccountDetail", accountID)
	requireStatus(t, resp, decoded, http.StatusOK)
	result, ok := decoded["result"].(map[string]any)
	if !ok {
		t.Fatalf("unexpected GetAccountDetail result: %v", decoded)
	}
	creds, ok := result["credentials"].(map[string]any)
	if !ok || creds["api_token"] != "test-token-value" {
		t.Fatalf("unexpected credentials: %v", result["credentials"])
	}
}

func TestSessionLockAndExpiry(t *testing.T) {
	app := newServerTestApp(t)
	srv, client := newRPCServer(t, app, httpServerOptions{})

	resp, decoded := rpcRequest(t, client, srv.URL, "SetupPin", "1234")
	requireStatus(t, resp, decoded, http.StatusOK)
	baseURL, _ := url.Parse(srv.URL)
	cookies := client.Jar.Cookies(baseURL)
	if len(cookies) == 0 {
		t.Fatal("expected session cookie after SetupPin")
	}
	validToken := cookies[0].Value

	// A forged cookie must be rejected without clearing the valid server token.
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/rpc/ListAccounts", strings.NewReader(`{"args":[]}`))
	req.Header.Set("X-AnyZone-Request", "1")
	req.Header.Set("Cookie", "anyzone_session=forged-token")
	forgedResp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("forged request failed: %v", err)
	}
	forgedResp.Body.Close()
	if forgedResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for forged cookie, got %d", forgedResp.StatusCode)
	}
	resp, decoded = rpcRequest(t, client, srv.URL, "ListAccounts")
	requireStatus(t, resp, decoded, http.StatusOK)

	resp, decoded = rpcRequest(t, client, srv.URL, "Lock")
	requireStatus(t, resp, decoded, http.StatusOK)
	clearHeader := resp.Header.Get("Set-Cookie")
	if !strings.Contains(clearHeader, "anyzone_session=") || !strings.Contains(clearHeader, "Max-Age=0") {
		t.Fatalf("expected Lock to expire session cookie, got %q", clearHeader)
	}
	req, _ = http.NewRequest(http.MethodPost, srv.URL+"/api/rpc/ListAccounts", strings.NewReader(`{"args":[]}`))
	req.Header.Set("X-AnyZone-Request", "1")
	req.Header.Set("Cookie", "anyzone_session="+validToken)
	oldResp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("old cookie request failed: %v", err)
	}
	oldResp.Body.Close()
	if oldResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected old cookie to be rejected after Lock, got %d", oldResp.StatusCode)
	}

	// Re-unlock, then simulate background auto-lock. A request with the valid cookie
	// gets 401 and clears the server token; a later forged request is also rejected.
	resp, decoded = rpcRequest(t, client, srv.URL, "VerifyPin", "1234")
	requireStatus(t, resp, decoded, http.StatusOK)
	app.Lock()
	resp, decoded = rpcRequest(t, client, srv.URL, "ListAccounts")
	requireStatus(t, resp, decoded, http.StatusUnauthorized)
	req, _ = http.NewRequest(http.MethodPost, srv.URL+"/api/rpc/ListAccounts", strings.NewReader(`{"args":[]}`))
	req.Header.Set("X-AnyZone-Request", "1")
	req.Header.Set("Cookie", "anyzone_session=another-forged-token")
	lateResp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("late forged request failed: %v", err)
	}
	lateResp.Body.Close()
	if lateResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 after expiry, got %d", lateResp.StatusCode)
	}
}

func multipartImportRequest(t *testing.T, baseURL, cookieHeader, filename string, data []byte) (*http.Response, map[string]any) {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		t.Fatalf("CreateFormFile failed: %v", err)
	}
	if _, err := part.Write(data); err != nil {
		t.Fatalf("write form file failed: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart writer failed: %v", err)
	}
	req, err := http.NewRequest(http.MethodPost, baseURL+"/api/config/import", &body)
	if err != nil {
		t.Fatalf("new import request failed: %v", err)
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("X-AnyZone-Request", "1")
	if cookieHeader != "" {
		req.Header.Set("Cookie", cookieHeader)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("import request failed: %v", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var decoded map[string]any
	_ = json.Unmarshal(raw, &decoded)
	return resp, decoded
}

func TestConfigHTTPImportExport(t *testing.T) {
	app := newServerTestApp(t)
	srv, client := newRPCServer(t, app, httpServerOptions{})

	resp, decoded := rpcRequest(t, client, srv.URL, "SetupPin", "1234")
	requireStatus(t, resp, decoded, http.StatusOK)

	resp, decoded = rpcRequest(t, client, srv.URL, "AddAccount", "AccountA", config.ProviderCloudflare, `{"api_token":"token-a"}`, "")
	requireStatus(t, resp, decoded, http.StatusOK)

	exportReq, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/config/export", nil)
	exportReq.Header.Set("X-AnyZone-Request", "1")
	exportResp, err := client.Do(exportReq)
	if err != nil {
		t.Fatalf("export request failed: %v", err)
	}
	exportRaw, err := io.ReadAll(exportResp.Body)
	exportResp.Body.Close()
	if err != nil {
		t.Fatalf("read export body failed: %v", err)
	}
	if exportResp.StatusCode != http.StatusOK {
		t.Fatalf("expected export 200, got %d body=%s", exportResp.StatusCode, exportRaw)
	}
	if !strings.Contains(exportResp.Header.Get("Content-Disposition"), "anyzone-backup.json") {
		t.Fatalf("unexpected Content-Disposition: %q", exportResp.Header.Get("Content-Disposition"))
	}
	if !strings.Contains(exportResp.Header.Get("Content-Type"), "application/json") {
		t.Fatalf("unexpected export Content-Type: %q", exportResp.Header.Get("Content-Type"))
	}
	var exported map[string]any
	if err := json.Unmarshal(exportRaw, &exported); err != nil {
		t.Fatalf("export body is not valid JSON: %v", err)
	}
	if _, ok := exported["settings"]; !ok {
		t.Fatalf("exported config missing settings: %v", exported)
	}

	resp, decoded = rpcRequest(t, client, srv.URL, "AddAccount", "AccountB", config.ProviderCloudflare, `{"api_token":"token-b"}`, "")
	requireStatus(t, resp, decoded, http.StatusOK)
	resp, decoded = rpcRequest(t, client, srv.URL, "ListAccounts")
	requireStatus(t, resp, decoded, http.StatusOK)
	if accounts, _ := decoded["result"].([]any); len(accounts) != 2 {
		t.Fatalf("expected 2 accounts before import, got %v", decoded["result"])
	}
	baseURL, _ := url.Parse(srv.URL)
	cookieHeader := ""
	for _, c := range client.Jar.Cookies(baseURL) {
		if c.Name == "anyzone_session" {
			cookieHeader = c.Name + "=" + c.Value
		}
	}

	importResp, importDecoded := multipartImportRequest(t, srv.URL, cookieHeader, "my-backup.json", exportRaw)
	if importResp.StatusCode != http.StatusOK {
		t.Fatalf("expected import 200, got %d body=%v", importResp.StatusCode, importDecoded)
	}
	if importDecoded["filename"] != "my-backup.json" {
		t.Fatalf("unexpected import filename response: %v", importDecoded)
	}
	if !strings.Contains(importResp.Header.Get("Set-Cookie"), "Max-Age=0") {
		t.Fatalf("expected import to clear cookie, got %q", importResp.Header.Get("Set-Cookie"))
	}

	// Old cookie must now fail.
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/rpc/ListAccounts", strings.NewReader(`{"args":[]}`))
	req.Header.Set("X-AnyZone-Request", "1")
	req.Header.Set("Cookie", cookieHeader)
	oldResp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("old cookie request failed: %v", err)
	}
	oldResp.Body.Close()
	if oldResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected old cookie to fail after import, got %d", oldResp.StatusCode)
	}

	resp, decoded = rpcRequest(t, client, srv.URL, "VerifyPin", "1234")
	requireStatus(t, resp, decoded, http.StatusOK)
	resp, decoded = rpcRequest(t, client, srv.URL, "ListAccounts")
	requireStatus(t, resp, decoded, http.StatusOK)
	accounts, _ := decoded["result"].([]any)
	if len(accounts) != 1 {
		t.Fatalf("expected imported config to contain only AccountA, got %v", decoded["result"])
	}
	if account, _ := accounts[0].(map[string]any); account["name"] != "AccountA" {
		t.Fatalf("expected AccountA after import, got %v", accounts[0])
	}

	baseURL, _ = url.Parse(srv.URL)
	cookieHeader = ""
	for _, c := range client.Jar.Cookies(baseURL) {
		if c.Name == "anyzone_session" {
			cookieHeader = c.Name + "=" + c.Value
		}
	}
	oversize := make([]byte, maxConfigImportBytes+1)
	tooLargeResp, tooLargeDecoded := multipartImportRequest(t, srv.URL, cookieHeader, "too-large.json", oversize)
	if tooLargeResp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413 for oversized import, got %d body=%v", tooLargeResp.StatusCode, tooLargeDecoded)
	}
	resp, decoded = rpcRequest(t, client, srv.URL, "ListAccounts")
	requireStatus(t, resp, decoded, http.StatusOK)
	if accounts, _ := decoded["result"].([]any); len(accounts) != 1 {
		t.Fatalf("oversized import must not replace config, got %v", decoded["result"])
	}
}

func TestRemotePinResetPolicy(t *testing.T) {
	app := newServerTestApp(t)
	if err := app.SetupPin("1234"); err != nil {
		t.Fatalf("SetupPin failed: %v", err)
	}
	app.Lock()

	srv, client := newRPCServer(t, app, httpServerOptions{allowRemotePinReset: false})
	resp, decoded := rpcRequest(t, client, srv.URL, "ResetApp")
	requireStatus(t, resp, decoded, http.StatusForbidden)
	if _, ok := decoded["error"].(string); !ok || decoded["error"] == "" {
		t.Fatalf("expected explicit error message for denied remote reset, got %v", decoded)
	}
	if !app.IsPinConfigured() {
		t.Fatal("denied remote reset must not clear PIN")
	}

	srvAllowed, clientAllowed := newRPCServer(t, app, httpServerOptions{allowRemotePinReset: true})
	resp, decoded = rpcRequest(t, clientAllowed, srvAllowed.URL, "ResetApp")
	requireStatus(t, resp, decoded, http.StatusOK)
	if app.IsPinConfigured() {
		t.Fatal("allowed remote reset must clear PIN configuration")
	}
}

func TestStaticAssetsAndMarker(t *testing.T) {
	app := newServerTestApp(t)
	indexHTML := []byte("<!DOCTYPE html><html><head><script type=\"module\" src=\"./assets/app.js\"></script></head><body><div id=\"root\"></div></body></html>")
	staticFS := fstest.MapFS{
		"index.html":    &fstest.MapFile{Data: append([]byte{}, indexHTML...)},
		"assets/app.js": &fstest.MapFile{Data: []byte("console.log('anyzone');")},
	}
	handler, err := newHTTPHandler(app, staticFS, httpServerOptions{})
	if err != nil {
		t.Fatalf("newHTTPHandler failed: %v", err)
	}
	srv := httptest.NewServer(handler)
	defer srv.Close()

	get := func(path string) (*http.Response, []byte) {
		t.Helper()
		resp, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatalf("GET %s failed: %v", path, err)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		return resp, body
	}

	resp, body := get("/")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected / 200, got %d", resp.StatusCode)
	}
	html := string(body)
	marker := `window.__ANYZONE_TRANSPORT__="http";`
	markerIdx := strings.Index(html, marker)
	moduleIdx := strings.Index(html, `<script type="module"`)
	if markerIdx < 0 || moduleIdx < 0 || markerIdx > moduleIdx {
		t.Fatalf("expected transport marker before module script, got %s", html)
	}
	if resp.Header.Get("Cache-Control") != "no-cache" {
		t.Fatalf("expected no-cache for index, got %q", resp.Header.Get("Cache-Control"))
	}
	if string(staticFS["index.html"].Data) != string(indexHTML) {
		t.Fatal("embedded index.html bytes must not be modified")
	}
	if resp.Header.Get("X-Content-Type-Options") != "nosniff" || resp.Header.Get("X-Frame-Options") != "DENY" || resp.Header.Get("Referrer-Policy") != "no-referrer" {
		t.Fatalf("missing security headers: %v", resp.Header)
	}

	resp, body = get("/index.html")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected /index.html 200, got %d", resp.StatusCode)
	}
	if !strings.Contains(string(body), marker) {
		t.Fatalf("expected /index.html to include transport marker, got %s", body)
	}
	if resp.Header.Get("Cache-Control") != "no-cache" {
		t.Fatalf("expected no-cache for /index.html, got %q", resp.Header.Get("Cache-Control"))
	}

	resp, body = get("/assets/app.js")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected asset 200, got %d", resp.StatusCode)
	}
	if !strings.Contains(resp.Header.Get("Content-Type"), "javascript") {
		t.Fatalf("expected JavaScript MIME, got %q", resp.Header.Get("Content-Type"))
	}
	if resp.Header.Get("Cache-Control") != "public, max-age=31536000, immutable" {
		t.Fatalf("unexpected asset cache header: %q", resp.Header.Get("Cache-Control"))
	}
	if string(body) != "console.log('anyzone');" {
		t.Fatalf("unexpected asset body: %q", body)
	}

	resp, body = get("/assets/missing.js")
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected missing asset 404, got %d", resp.StatusCode)
	}
	if strings.Contains(strings.ToLower(string(body)), "<html") || strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "html") {
		t.Fatalf("missing asset must not return HTML, type=%q body=%q", resp.Header.Get("Content-Type"), body)
	}

	resp, body = get("/settings")
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), marker) {
		t.Fatalf("expected SPA fallback for /settings, got %d body=%s", resp.StatusCode, body)
	}

	resp, body = get("/healthz")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected /healthz 200, got %d", resp.StatusCode)
	}
	var health map[string]any
	if err := json.Unmarshal(body, &health); err != nil || health["status"] != "ok" {
		t.Fatalf("unexpected health response: %q err=%v", body, err)
	}
	if strings.Contains(strings.ToLower(strings.Join(resp.Header.Values("Access-Control-Allow-Origin"), ",")), "*") {
		t.Fatal("must not emit CORS headers")
	}

	nonGetResp, err := http.Post(srv.URL+"/settings", "text/plain", nil)
	if err != nil {
		t.Fatalf("POST /settings failed: %v", err)
	}
	nonGetResp.Body.Close()
	if nonGetResp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 for non-GET static request, got %d", nonGetResp.StatusCode)
	}
}

func TestHostAllowlist(t *testing.T) {
	app := newServerTestApp(t)
	srv, _ := newRPCServer(t, app, httpServerOptions{})

	rejectedGet, err := http.NewRequest(http.MethodGet, srv.URL+"/", nil)
	if err != nil {
		t.Fatalf("new GET request failed: %v", err)
	}
	rejectedGet.Host = "evil.example"
	rejectedGetResp, err := http.DefaultClient.Do(rejectedGet)
	if err != nil {
		t.Fatalf("GET with evil host failed: %v", err)
	}
	rejectedGetResp.Body.Close()
	if rejectedGetResp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for non-allowlisted Host on static request, got %d", rejectedGetResp.StatusCode)
	}

	allowedSrv, _ := newRPCServer(t, app, httpServerOptions{allowedHosts: []string{"anyzone.example.com:8443"}})
	req, err := http.NewRequest(http.MethodPost, allowedSrv.URL+"/api/rpc/IsPinConfigured", strings.NewReader(`{"args":[]}`))
	if err != nil {
		t.Fatalf("new allowed-host request failed: %v", err)
	}
	req.Host = "anyzone.example.com:9999"
	req.Header.Set("X-AnyZone-Request", "1")
	req.Header.Set("Origin", "http://anyzone.example.com:9999")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("allowed host request failed: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for configured allowed host, got %d", resp.StatusCode)
	}
}

func TestGetSettingsRedaction(t *testing.T) {
	app := newServerTestApp(t)
	if err := app.SetupPin("1234"); err != nil {
		t.Fatalf("SetupPin failed: %v", err)
	}
	if err := app.SaveSettings(config.Settings{
		Theme:           config.ThemeDark,
		ProxyRouting:    config.ProxyRoutingSmart,
		ProxyEnabled:    true,
		ProxyURL:        "socks5://127.0.0.1:1080",
		AutoLockMinutes: 5,
		ZonePageSize:    50,
	}); err != nil {
		t.Fatalf("SaveSettings failed: %v", err)
	}
	if err := app.ToggleHideZone("acc_1", "example.com", true); err != nil {
		t.Fatalf("ToggleHideZone failed: %v", err)
	}
	app.Lock()

	srv, client := newRPCServer(t, app, httpServerOptions{})
	resp, decoded := rpcRequest(t, client, srv.URL, "GetSettings")
	requireStatus(t, resp, decoded, http.StatusOK)
	lockedSettings, ok := decoded["result"].(map[string]any)
	if !ok {
		t.Fatalf("unexpected locked GetSettings result: %v", decoded)
	}
	if lockedSettings["proxy_url"] != "" {
		t.Fatalf("expected locked GetSettings to redact proxy_url, got %v", lockedSettings["proxy_url"])
	}
	if zones, ok := lockedSettings["hidden_zones"].([]any); !ok || len(zones) != 0 {
		t.Fatalf("expected locked GetSettings to redact hidden_zones, got %v", lockedSettings["hidden_zones"])
	}
	stored := app.Store.GetSettings()
	if stored.ProxyURL != "socks5://127.0.0.1:1080" || len(stored.HiddenZones) != 1 {
		t.Fatalf("redaction must not modify stored settings: %#v", stored)
	}

	resp, decoded = rpcRequest(t, client, srv.URL, "VerifyPin", "1234")
	requireStatus(t, resp, decoded, http.StatusOK)
	resp, decoded = rpcRequest(t, client, srv.URL, "GetSettings")
	requireStatus(t, resp, decoded, http.StatusOK)
	unlockedSettings, ok := decoded["result"].(map[string]any)
	if !ok {
		t.Fatalf("unexpected unlocked GetSettings result: %v", decoded)
	}
	if unlockedSettings["proxy_url"] != "socks5://127.0.0.1:1080" {
		t.Fatalf("expected unlocked GetSettings to return proxy_url, got %v", unlockedSettings["proxy_url"])
	}
	if zones, ok := unlockedSettings["hidden_zones"].([]any); !ok || len(zones) != 1 {
		t.Fatalf("expected unlocked GetSettings to return hidden_zones, got %v", unlockedSettings["hidden_zones"])
	}
}

func TestGetSettingsRequiresValidSessionForSensitiveFields(t *testing.T) {
	app := newServerTestApp(t)
	if err := app.SetupPin("1234"); err != nil {
		t.Fatalf("SetupPin failed: %v", err)
	}
	if err := app.SaveSettings(config.Settings{
		Theme:           config.ThemeDark,
		ProxyRouting:    config.ProxyRoutingSmart,
		ProxyEnabled:    true,
		ProxyURL:        "socks5://127.0.0.1:1080",
		AutoLockMinutes: 5,
		ZonePageSize:    50,
	}); err != nil {
		t.Fatalf("SaveSettings failed: %v", err)
	}
	if err := app.ToggleHideZone("acc_1", "example.com", true); err != nil {
		t.Fatalf("ToggleHideZone failed: %v", err)
	}
	app.Lock()

	srv, client := newRPCServer(t, app, httpServerOptions{})
	resp, decoded := rpcRequest(t, client, srv.URL, "VerifyPin", "1234")
	requireStatus(t, resp, decoded, http.StatusOK)
	resp, decoded = rpcRequest(t, client, srv.URL, "GetSettings")
	requireStatus(t, resp, decoded, http.StatusOK)
	fullSettings, ok := decoded["result"].(map[string]any)
	if !ok {
		t.Fatalf("unexpected GetSettings result: %v", decoded)
	}
	if fullSettings["proxy_url"] != "socks5://127.0.0.1:1080" {
		t.Fatalf("expected valid session to return proxy_url, got %v", fullSettings["proxy_url"])
	}
	if zones, ok := fullSettings["hidden_zones"].([]any); !ok || len(zones) != 1 {
		t.Fatalf("expected valid session to return hidden_zones, got %v", fullSettings["hidden_zones"])
	}

	cases := []struct {
		name   string
		cookie string
	}{
		{name: "without cookie"},
		{name: "forged cookie", cookie: "anyzone_session=forged-token"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req, err := http.NewRequest(http.MethodPost, srv.URL+"/api/rpc/GetSettings", strings.NewReader(`{"args":[]}`))
			if err != nil {
				t.Fatalf("new request failed: %v", err)
			}
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("X-AnyZone-Request", "1")
			if tc.cookie != "" {
				req.Header.Set("Cookie", tc.cookie)
			}
			noSessionResp, err := (&http.Client{}).Do(req)
			if err != nil {
				t.Fatalf("request failed: %v", err)
			}
			defer noSessionResp.Body.Close()
			if noSessionResp.StatusCode != http.StatusOK {
				t.Fatalf("expected 200 for public GetSettings, got %d", noSessionResp.StatusCode)
			}
			var payload map[string]any
			if err := json.NewDecoder(noSessionResp.Body).Decode(&payload); err != nil {
				t.Fatalf("decode response failed: %v", err)
			}
			settings, ok := payload["result"].(map[string]any)
			if !ok {
				t.Fatalf("unexpected GetSettings result: %v", payload)
			}
			if settings["proxy_url"] != "" {
				t.Fatalf("expected redacted proxy_url without valid session, got %v", settings["proxy_url"])
			}
			if zones, ok := settings["hidden_zones"].([]any); !ok || len(zones) != 0 {
				t.Fatalf("expected redacted hidden_zones without valid session, got %v", settings["hidden_zones"])
			}
		})
	}

	stored := app.Store.GetSettings()
	if stored.ProxyURL != "socks5://127.0.0.1:1080" || len(stored.HiddenZones) != 1 {
		t.Fatalf("session redaction must not modify stored settings: %#v", stored)
	}
}

func TestRPCOversizedBody(t *testing.T) {
	app := newServerTestApp(t)
	srv, _ := newRPCServer(t, app, httpServerOptions{})
	payload := `{"args":["` + strings.Repeat("a", maxRPCBodyBytes) + `"]}`
	req, err := http.NewRequest(http.MethodPost, srv.URL+"/api/rpc/IsPinConfigured", strings.NewReader(payload))
	if err != nil {
		t.Fatalf("new oversized request failed: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-AnyZone-Request", "1")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("oversized RPC request failed: %v", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413 for oversized RPC body, got %d body=%s", resp.StatusCode, raw)
	}
}

func TestRPCArgsDecodeAndAllowlist(t *testing.T) {
	var s string
	if err := decodeRPCArgs(nil, &s); err == nil {
		t.Fatal("expected decodeRPCArgs to reject wrong argument count")
	}
	if err := decodeRPCArgs([]json.RawMessage{json.RawMessage(`123`)}, &s); err == nil {
		t.Fatal("expected decodeRPCArgs to reject wrong argument type")
	}
	if err := decodeRPCArgs([]json.RawMessage{json.RawMessage(`"ok"`)}, &s); err != nil {
		t.Fatalf("decodeRPCArgs rejected valid argument: %v", err)
	}
	if s != "ok" {
		t.Fatalf("expected decoded value ok, got %q", s)
	}

	expected := []string{
		"AddAccount", "BatchDeleteRecords", "BatchUpdateRecords", "ChangePin",
		"CheckZonesNSBatch", "CreateRecord", "DeleteAccount", "DeleteRecord",
		"ExecuteRecordMigration", "GetAccountDetail", "GetAppVersion", "GetProviderMetas",
		"GetSettings", "GetZoneLines", "IsPinConfigured", "ListAccounts", "ListAllZones",
		"ListRecords", "ListZones", "Lock", "PreviewRecordMigration", "ResetApp",
		"RestoreAllHiddenZones", "SaveSettings", "SetupPin", "TestAccountByID",
		"TestAccountConnection", "ToggleHideZone", "UpdateAccount", "UpdateRecord", "VerifyPin",
	}
	sort.Strings(expected)
	methods := buildRPCMethods()
	got := make([]string, 0, len(methods))
	for name := range methods {
		got = append(got, name)
	}
	sort.Strings(got)
	if len(got) != 31 {
		t.Fatalf("expected 31 RPC methods, got %d: %v", len(got), got)
	}
	if strings.Join(got, ",") != strings.Join(expected, ",") {
		t.Fatalf("RPC allowlist mismatch\ngot:  %v\nwant: %v", got, expected)
	}
	if _, ok := methods["ExportConfig"]; ok {
		t.Fatal("ExportConfig must not be in RPC allowlist")
	}
	if _, ok := methods["ImportConfig"]; ok {
		t.Fatal("ImportConfig must not be in RPC allowlist")
	}
}
