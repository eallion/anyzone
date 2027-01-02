//go:build server

package main

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"anyzone/internal/core/store"
)

//go:embed all:frontend/dist
var serverFrontendAssets embed.FS

type serverConfig struct {
	Addr                string
	ConfigPath          string
	AllowRemotePinReset bool
	SecureCookie        bool
	AllowedHosts        []string
}

func parseAllowedHosts(raw string) []string {
	var hosts []string
	for _, part := range strings.Split(raw, ",") {
		host := strings.TrimSpace(part)
		if host != "" {
			hosts = append(hosts, host)
		}
	}
	return hosts
}

func serverConfigFromEnv() serverConfig {
	addr := os.Getenv("ANYZONE_ADDR")
	if addr == "" {
		addr = ":8080"
	}
	configPath := os.Getenv("ANYZONE_CONFIG_PATH")
	if configPath == "" {
		configPath = "/data/anyzone.json"
	}
	return serverConfig{
		Addr:                addr,
		ConfigPath:          configPath,
		AllowRemotePinReset: os.Getenv("ANYZONE_ALLOW_PIN_RESET") == "1",
		SecureCookie:        os.Getenv("ANYZONE_SECURE_COOKIE") == "1",
		AllowedHosts:        parseAllowedHosts(os.Getenv("ANYZONE_ALLOWED_HOSTS")),
	}
}

func newHTTPServer(cfg serverConfig, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              cfg.Addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20,
		WriteTimeout:      0,
	}
}

func main() {
	cfg := serverConfigFromEnv()
	st, err := store.NewStoreAt(cfg.ConfigPath)
	if err != nil {
		log.Fatalf("初始化数据仓库失败: %v", err)
	}
	app := newAppWithStore(st)
	distFS, err := fs.Sub(serverFrontendAssets, "frontend/dist")
	if err != nil {
		log.Fatalf("加载前端资源失败: %v", err)
	}
	handler, err := newHTTPHandler(app, distFS, httpServerOptions{
		allowRemotePinReset: cfg.AllowRemotePinReset,
		secureCookie:        cfg.SecureCookie,
		allowedHosts:        cfg.AllowedHosts,
	})
	if err != nil {
		log.Fatalf("初始化 Web 服务失败: %v", err)
	}
	srv := newHTTPServer(cfg, handler)
	listener, err := net.Listen("tcp", cfg.Addr)
	if err != nil {
		log.Fatalf("监听 %s 失败: %v", cfg.Addr, err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	serveErr := make(chan error, 1)
	go func() {
		serveErr <- srv.Serve(listener)
	}()

	log.Printf("AnyZone Web 已启动: 监听地址=%s 数据文件=%s 版本=%s", cfg.Addr, cfg.ConfigPath, AppVersion)

	select {
	case <-ctx.Done():
		log.Printf("收到退出信号，开始优雅关闭")
	case err := <-serveErr:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("HTTP 服务异常退出: %v", err)
		}
		return
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("优雅关闭失败: %v", err)
		_ = srv.Close()
	}
}
