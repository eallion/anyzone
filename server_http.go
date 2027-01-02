//go:build server

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"path"
	"path/filepath"
	"strings"
	"time"
)

const (
	sessionCookieName = "anyzone_session"
	maxRPCBodyBytes   = 16 << 20
)

type httpServerOptions struct {
	allowRemotePinReset bool
	secureCookie        bool
	allowedHosts        []string
}

type httpHandler struct {
	app          *App
	staticFS     fs.FS
	indexHTML    []byte
	opts         httpServerOptions
	tokens       *sessionTokens
	rpc          map[string]rpcHandler
	allowedHosts map[string]struct{}
}

func newHTTPHandler(app *App, staticFS fs.FS, opts httpServerOptions) (http.Handler, error) {
	indexHTML, err := fs.ReadFile(staticFS, "index.html")
	if err != nil {
		return nil, fmt.Errorf("读取前端 index.html 失败: %w", err)
	}
	headMarker := []byte("<head>")
	if !bytes.Contains(indexHTML, headMarker) {
		return nil, errors.New("前端 index.html 缺少 <head> 标记")
	}
	injected := bytes.Replace(indexHTML, headMarker, []byte(`<head><script>window.__ANYZONE_TRANSPORT__="http";</script>`), 1)
	allowedHosts := map[string]struct{}{
		"localhost": {},
		"127.0.0.1": {},
		"::1":       {},
	}
	for _, host := range opts.allowedHosts {
		if normalized := normalizeHost(host); normalized != "" {
			allowedHosts[normalized] = struct{}{}
		}
	}
	return &httpHandler{
		app:          app,
		staticFS:     staticFS,
		indexHTML:    injected,
		opts:         opts,
		tokens:       &sessionTokens{},
		rpc:          buildRPCMethods(),
		allowedHosts: allowedHosts,
	}, nil
}

func (h *httpHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Referrer-Policy", "no-referrer")

	if !h.hostAllowed(r.Host) {
		writeJSONError(w, http.StatusForbidden, "Host 校验失败")
		return
	}

	switch {
	case r.URL.Path == "/healthz":
		h.handleHealthz(w, r)
	case strings.HasPrefix(r.URL.Path, "/api/"):
		h.handleAPI(w, r)
	default:
		h.handleStatic(w, r)
	}
}

func (h *httpHandler) handleHealthz(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 GET 请求")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
}

func (h *httpHandler) handleAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeJSONError(w, http.StatusMethodNotAllowed, "仅支持 POST 请求")
		return
	}
	if !validRequestOrigin(r) {
		writeJSONError(w, http.StatusForbidden, "请求来源校验失败")
		return
	}
	switch {
	case strings.HasPrefix(r.URL.Path, "/api/rpc/"):
		h.handleRPC(w, r)
	case r.URL.Path == "/api/config/export":
		h.handleConfigExport(w, r)
	case r.URL.Path == "/api/config/import":
		h.handleConfigImport(w, r)
	default:
		writeJSONError(w, http.StatusNotFound, "接口不存在")
	}
}

func normalizeHost(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	host := raw
	if parsed, _, err := net.SplitHostPort(raw); err == nil {
		host = parsed
	} else if strings.HasPrefix(raw, "[") && strings.HasSuffix(raw, "]") {
		host = strings.TrimSuffix(strings.TrimPrefix(raw, "["), "]")
	}
	return strings.TrimSuffix(strings.ToLower(host), ".")
}

func (h *httpHandler) hostAllowed(hostHeader string) bool {
	host := normalizeHost(hostHeader)
	if host == "" {
		return false
	}
	_, ok := h.allowedHosts[host]
	return ok
}

func validRequestOrigin(r *http.Request) bool {
	if r.Header.Get("X-AnyZone-Request") != "1" {
		return false
	}
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	parsed, err := url.Parse(origin)
	if err != nil || parsed.Host == "" {
		return false
	}
	return strings.EqualFold(parsed.Host, r.Host)
}

func (h *httpHandler) cookieToken(r *http.Request) string {
	cookie, err := r.Cookie(sessionCookieName)
	if err != nil {
		return ""
	}
	return cookie.Value
}

func (h *httpHandler) setSessionCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   h.opts.secureCookie,
	})
}

func (h *httpHandler) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   h.opts.secureCookie,
	})
}

// requireUnlocked 校验 Cookie 对应服务端唯一会话令牌且 App 当前已解锁。
// 无效或伪造的 Cookie 只拒绝当前请求，不清除其他客户端的有效令牌。
func (h *httpHandler) requireUnlocked(w http.ResponseWriter, r *http.Request) bool {
	token := h.cookieToken(r)
	if !h.tokens.valid(token) {
		writeJSONError(w, http.StatusUnauthorized, "会话无效或已锁定，请重新解锁")
		return false
	}
	if !h.app.IsUnlocked() {
		h.tokens.clear()
		h.clearSessionCookie(w)
		writeJSONError(w, http.StatusUnauthorized, "会话已锁定，请重新解锁")
		return false
	}
	return true
}

func decodeRPCRequest(w http.ResponseWriter, r *http.Request) ([]json.RawMessage, bool) {
	body := http.MaxBytesReader(w, r.Body, maxRPCBodyBytes)
	defer body.Close()
	var req struct {
		Args []json.RawMessage `json:"args"`
	}
	decoder := json.NewDecoder(body)
	if err := decoder.Decode(&req); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeJSONError(w, http.StatusRequestEntityTooLarge, "请求体过大")
			return nil, false
		}
		writeJSONError(w, http.StatusBadRequest, "请求格式错误")
		return nil, false
	}
	return req.Args, true
}

func (h *httpHandler) handleRPC(w http.ResponseWriter, r *http.Request) {
	methodName := strings.TrimPrefix(r.URL.Path, "/api/rpc/")
	if methodName == "" || strings.Contains(methodName, "/") {
		writeJSONError(w, http.StatusNotFound, "未知接口方法")
		return
	}
	handler, ok := h.rpc[methodName]
	if !ok {
		writeJSONError(w, http.StatusNotFound, "未知接口方法")
		return
	}
	args, ok := decodeRPCRequest(w, r)
	if !ok {
		return
	}

	switch methodName {
	case "IsPinConfigured", "GetSettings", "GetProviderMetas", "GetAppVersion":
		result, err := handler(h.app, args)
		if err == nil && methodName == "GetSettings" {
			hasValidSession := h.tokens.valid(h.cookieToken(r)) && h.app.IsUnlocked()
			result = redactSettingsForSession(result, hasValidSession)
		}
		writeRPCResult(w, result, err)
		return
	case "SetupPin", "VerifyPin":
		result, err := handler(h.app, args)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		token := h.tokens.issue()
		if token == "" {
			writeJSONError(w, http.StatusInternalServerError, "生成会话令牌失败")
			return
		}
		h.setSessionCookie(w, token)
		writeJSON(w, http.StatusOK, map[string]any{"result": result})
		return
	case "Lock":
		result, err := handler(h.app, args)
		h.tokens.clear()
		h.clearSessionCookie(w)
		writeRPCResult(w, result, err)
		return
	case "ResetApp":
		h.handleResetRPC(w, r, handler, args)
		return
	}

	if !h.requireUnlocked(w, r) {
		return
	}
	result, err := handler(h.app, args)
	if !h.app.IsUnlocked() {
		// 业务方法执行期间触发自动锁定（或方法本身清空会话）时统一按会话失效处理。
		h.tokens.clear()
		h.clearSessionCookie(w)
		writeJSONError(w, http.StatusUnauthorized, "会话已锁定，请重新解锁")
		return
	}
	writeRPCResult(w, result, err)
}

func (h *httpHandler) handleResetRPC(w http.ResponseWriter, r *http.Request, handler rpcHandler, args []json.RawMessage) {
	token := h.cookieToken(r)
	if h.tokens.valid(token) {
		if !h.app.IsUnlocked() {
			h.tokens.clear()
			h.clearSessionCookie(w)
			writeJSONError(w, http.StatusUnauthorized, "会话已锁定，请重新解锁")
			return
		}
	} else if !h.opts.allowRemotePinReset {
		writeJSONError(w, http.StatusForbidden, "未登录状态下已禁用远程重置 PIN；请先解锁，或设置 ANYZONE_ALLOW_PIN_RESET=1 后重试")
		return
	}
	result, err := handler(h.app, args)
	h.tokens.clear()
	h.clearSessionCookie(w)
	writeRPCResult(w, result, err)
}

func writeRPCResult(w http.ResponseWriter, result any, err error) {
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"result": result})
}

func (h *httpHandler) handleConfigExport(w http.ResponseWriter, r *http.Request) {
	if !h.requireUnlocked(w, r) {
		return
	}
	raw, err := h.app.ExportConfigJSON()
	if err != nil {
		if !h.app.IsUnlocked() {
			h.tokens.clear()
			h.clearSessionCookie(w)
			writeJSONError(w, http.StatusUnauthorized, "会话已锁定，请重新解锁")
			return
		}
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", `attachment; filename="anyzone-backup.json"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}

func (h *httpHandler) handleConfigImport(w http.ResponseWriter, r *http.Request) {
	if !h.requireUnlocked(w, r) {
		return
	}
	body := http.MaxBytesReader(w, r.Body, maxConfigImportBytes+1024)
	defer body.Close()
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeJSONError(w, http.StatusRequestEntityTooLarge, "导入文件过大")
			return
		}
		writeJSONError(w, http.StatusBadRequest, "导入请求格式错误")
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeJSONError(w, http.StatusRequestEntityTooLarge, "导入文件过大")
			return
		}
		writeJSONError(w, http.StatusBadRequest, "缺少导入文件字段 file")
		return
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, maxConfigImportBytes+1))
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeJSONError(w, http.StatusRequestEntityTooLarge, "导入文件过大")
			return
		}
		writeJSONError(w, http.StatusBadRequest, "读取导入文件失败")
		return
	}
	if len(raw) > maxConfigImportBytes {
		writeJSONError(w, http.StatusRequestEntityTooLarge, "导入文件过大")
		return
	}
	if err := h.app.ImportConfigJSON(raw); err != nil {
		if !h.app.IsUnlocked() {
			h.tokens.clear()
			h.clearSessionCookie(w)
			writeJSONError(w, http.StatusUnauthorized, "会话已锁定，请重新解锁")
			return
		}
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.tokens.clear()
	h.clearSessionCookie(w)
	filename := safeImportFilename(header.Filename)
	writeJSON(w, http.StatusOK, map[string]any{"filename": filename})
}

func safeImportFilename(name string) string {
	base := filepath.Base(strings.TrimSpace(name))
	if base == "" || base == "." || base == string(filepath.Separator) {
		return "anyzone.json"
	}
	return base
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeJSONError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]any{"error": message})
}

func (h *httpHandler) handleStatic(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	requestPath := r.URL.Path
	if requestPath == "" {
		requestPath = "/"
	}
	cleaned := path.Clean("/" + requestPath)
	if strings.HasPrefix(cleaned, "/assets/") || cleaned == "/assets" {
		assetsPath := strings.TrimPrefix(cleaned, "/")
		if assetsPath == "assets" || !fs.ValidPath(assetsPath) {
			http.NotFound(w, r)
			return
		}
		data, err := fs.ReadFile(h.staticFS, assetsPath)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		http.ServeContent(w, r, path.Base(assetsPath), time.Time{}, bytes.NewReader(data))
		return
	}

	if path.Ext(cleaned) != "" && cleaned != "/index.html" {
		cleanPath := strings.TrimPrefix(cleaned, "/")
		if cleanPath == "." || !fs.ValidPath(cleanPath) {
			http.NotFound(w, r)
			return
		}
		data, err := fs.ReadFile(h.staticFS, cleanPath)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		http.ServeContent(w, r, path.Base(cleanPath), time.Time{}, bytes.NewReader(data))
		return
	}

	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(h.indexHTML)
}
