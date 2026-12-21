package network

import (
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// ClientOptions 客户端构建参数
type ClientOptions struct {
	ProxyEnabled bool
	ProxyURL     string
	ProxyRouting string // smart 或 all
	IsDomestic   bool   // 是否为国内厂商
}

var (
	transportMu sync.Mutex
	transports  = map[string]*http.Transport{}
)

// sharedTransport 按代理配置复用 Transport，保持连接池与 HTTP/2 复用，避免每次请求重新握手。
func sharedTransport(proxyURL string) *http.Transport {
	transportMu.Lock()
	defer transportMu.Unlock()
	if tr, ok := transports[proxyURL]; ok {
		return tr
	}

	tr := &http.Transport{
		DialContext: (&net.Dialer{
			Timeout:   10 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          64,
		MaxIdleConnsPerHost:   8,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 20 * time.Second,
		ExpectContinueTimeout: time.Second,
	}
	if proxyURL != "" {
		if parsed, err := url.Parse(proxyURL); err == nil {
			tr.Proxy = http.ProxyURL(parsed)
		}
	}
	transports[proxyURL] = tr
	return tr
}

// BuildHttpClient 根据代理设置与厂商归属构建 http.Client。
// 代理配置非法时返回错误，不再静默降级为直连，避免泄露真实出口 IP。
func BuildHttpClient(opts ClientOptions) (*http.Client, error) {
	proxyURL := strings.TrimSpace(opts.ProxyURL)
	useProxy := opts.ProxyEnabled && proxyURL != ""
	if opts.ProxyRouting == "smart" && opts.IsDomestic {
		useProxy = false
	}

	key := ""
	if useProxy {
		parsed, err := url.Parse(proxyURL)
		if err != nil || parsed.Scheme == "" || parsed.Host == "" {
			return nil, errors.New("代理地址格式无效，请使用 socks5:// 或 http:// 开头的完整地址")
		}
		switch strings.ToLower(parsed.Scheme) {
		case "http", "https", "socks5", "socks5h":
		default:
			return nil, errors.New("不支持的代理协议，仅支持 http、https、socks5、socks5h")
		}
		key = parsed.String()
	}

	return &http.Client{
		Timeout:   25 * time.Second,
		Transport: sharedTransport(key),
	}, nil
}
