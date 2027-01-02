//go:build server

package main

import (
	"bytes"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"anyzone/internal/core/store"
)

func TestServerConfigFromEnv(t *testing.T) {
	t.Setenv("ANYZONE_ADDR", "")
	t.Setenv("ANYZONE_CONFIG_PATH", "")
	t.Setenv("ANYZONE_ALLOW_PIN_RESET", "")
	t.Setenv("ANYZONE_SECURE_COOKIE", "")
	t.Setenv("ANYZONE_ALLOWED_HOSTS", "")

	cfg := serverConfigFromEnv()
	if cfg.Addr != ":8080" || cfg.ConfigPath != "/data/anyzone.json" || cfg.AllowRemotePinReset || cfg.SecureCookie || len(cfg.AllowedHosts) != 0 {
		t.Fatalf("unexpected default server config: %#v", cfg)
	}

	t.Setenv("ANYZONE_ADDR", "127.0.0.1:19090")
	configPath := filepath.Join(t.TempDir(), "nested", "anyzone.json")
	t.Setenv("ANYZONE_CONFIG_PATH", configPath)
	t.Setenv("ANYZONE_ALLOW_PIN_RESET", "1")
	t.Setenv("ANYZONE_SECURE_COOKIE", "true")
	t.Setenv("ANYZONE_ALLOWED_HOSTS", " anyzone.example.com, lan.example:8443 , ")
	cfg = serverConfigFromEnv()
	if cfg.Addr != "127.0.0.1:19090" || cfg.ConfigPath != configPath {
		t.Fatalf("env overrides were not applied: %#v", cfg)
	}
	if len(cfg.AllowedHosts) != 2 || cfg.AllowedHosts[0] != "anyzone.example.com" || cfg.AllowedHosts[1] != "lan.example:8443" {
		t.Fatalf("unexpected allowed hosts: %#v", cfg.AllowedHosts)
	}
	if !cfg.AllowRemotePinReset {
		t.Fatal("expected ANYZONE_ALLOW_PIN_RESET=1 to enable remote reset")
	}
	if cfg.SecureCookie {
		t.Fatal("only string 1 may enable secure cookie; true must remain false")
	}

	t.Setenv("ANYZONE_ALLOW_PIN_RESET", "true")
	t.Setenv("ANYZONE_SECURE_COOKIE", "1")
	cfg = serverConfigFromEnv()
	if cfg.AllowRemotePinReset {
		t.Fatal("ANYZONE_ALLOW_PIN_RESET=true must not enable remote reset")
	}
	if !cfg.SecureCookie {
		t.Fatal("expected ANYZONE_SECURE_COOKIE=1 to enable secure cookie")
	}

	if _, err := store.NewStoreAt(cfg.ConfigPath); err != nil {
		t.Fatalf("NewStoreAt with configured path failed: %v", err)
	}
	dirInfo, err := os.Stat(filepath.Dir(cfg.ConfigPath))
	if err != nil {
		t.Fatalf("stat config dir failed: %v", err)
	}
	if dirInfo.Mode().Perm()&^os.FileMode(0700) != 0 {
		t.Fatalf("config directory permissions exceed 0700: %o", dirInfo.Mode().Perm())
	}
	fileInfo, err := os.Stat(cfg.ConfigPath)
	if err != nil {
		t.Fatalf("stat config file failed: %v", err)
	}
	perm := fileInfo.Mode().Perm()
	if perm == 0 || perm&^os.FileMode(0600) != 0 {
		t.Fatalf("config file permissions must be non-zero and not exceed 0600, got %o", perm)
	}
}

func TestServerProcessHelper(t *testing.T) {
	if os.Getenv("ANYZONE_TEST_SERVER_HELPER") != "1" {
		return
	}
	main()
}

func TestSIGTERMGracefulShutdown(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve test port failed: %v", err)
	}
	addr := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatalf("release test port failed: %v", err)
	}

	configPath := filepath.Join(t.TempDir(), "anyzone.json")
	cmd := exec.Command(os.Args[0], "-test.run=^TestServerProcessHelper$")
	cmd.Env = append(os.Environ(),
		"ANYZONE_TEST_SERVER_HELPER=1",
		"ANYZONE_ADDR="+addr,
		"ANYZONE_CONFIG_PATH="+configPath,
		"ANYZONE_ALLOWED_HOSTS=",
	)
	var output bytes.Buffer
	cmd.Stdout = &output
	cmd.Stderr = &output
	if err := cmd.Start(); err != nil {
		t.Fatalf("start server helper process failed: %v", err)
	}

	waitCh := make(chan error, 1)
	go func() {
		waitCh <- cmd.Wait()
	}()
	waited := false
	t.Cleanup(func() {
		if waited {
			return
		}
		_ = cmd.Process.Kill()
		<-waitCh
	})

	client := &http.Client{Timeout: 300 * time.Millisecond}
	ready := false
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case err := <-waitCh:
			waited = true
			t.Fatalf("server helper exited before health check: %v: %s", err, output.String())
		default:
		}
		resp, err := client.Get("http://" + addr + "/healthz")
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				ready = true
				break
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !ready {
		_ = cmd.Process.Kill()
		err := <-waitCh
		waited = true
		t.Fatalf("server helper did not become healthy: %v: %s", err, output.String())
	}

	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatalf("send SIGTERM failed: %v", err)
	}
	select {
	case err := <-waitCh:
		waited = true
		if err != nil {
			t.Fatalf("server helper did not exit cleanly after SIGTERM: %v: %s", err, output.String())
		}
	case <-time.After(5 * time.Second):
		_ = cmd.Process.Kill()
		<-waitCh
		waited = true
		t.Fatalf("server helper did not exit within 5s after SIGTERM: %s", output.String())
	}
	if !strings.Contains(output.String(), "开始优雅关闭") {
		t.Fatalf("expected graceful shutdown log after SIGTERM, got: %s", output.String())
	}
	if _, err := os.Stat(configPath); err != nil {
		t.Fatalf("expected config file to exist after graceful shutdown: %v", err)
	}
}

func TestNewHTTPServerTimeouts(t *testing.T) {
	handler := http.NewServeMux()
	cfg := serverConfig{Addr: "127.0.0.1:18080", ConfigPath: "/tmp/anyzone-test.json"}
	srv := newHTTPServer(cfg, handler)
	if srv.Addr != cfg.Addr {
		t.Fatalf("expected Addr %q, got %q", cfg.Addr, srv.Addr)
	}
	if srv.Handler != handler {
		t.Fatal("expected configured handler to be used")
	}
	if srv.WriteTimeout != 0 {
		t.Fatalf("expected WriteTimeout 0 for long operations, got %v", srv.WriteTimeout)
	}
	if srv.ReadHeaderTimeout != 5*time.Second {
		t.Fatalf("expected ReadHeaderTimeout 5s, got %v", srv.ReadHeaderTimeout)
	}
	if srv.IdleTimeout != 60*time.Second {
		t.Fatalf("expected IdleTimeout 60s, got %v", srv.IdleTimeout)
	}
	if srv.MaxHeaderBytes != 1<<20 {
		t.Fatalf("expected MaxHeaderBytes 1 MiB, got %d", srv.MaxHeaderBytes)
	}
}
