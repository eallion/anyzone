package network

import "testing"

func TestBuildHttpClientRejectsInvalidProxy(t *testing.T) {
	if _, err := BuildHttpClient(ClientOptions{ProxyEnabled: true, ProxyURL: "://bad"}); err == nil {
		t.Fatal("expected invalid proxy error")
	}
	if _, err := BuildHttpClient(ClientOptions{ProxyEnabled: true, ProxyURL: "ftp://127.0.0.1:21"}); err == nil {
		t.Fatal("expected unsupported scheme error")
	}
}

func TestBuildHttpClientReusesTransport(t *testing.T) {
	a, err := BuildHttpClient(ClientOptions{ProxyEnabled: true, ProxyURL: "socks5://127.0.0.1:7890", ProxyRouting: "all"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := BuildHttpClient(ClientOptions{ProxyEnabled: true, ProxyURL: "socks5://127.0.0.1:7890", ProxyRouting: "all"})
	if err != nil {
		t.Fatal(err)
	}
	if a.Transport != b.Transport {
		t.Fatal("expected shared transport for identical proxy config")
	}
	c, err := BuildHttpClient(ClientOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if a.Transport == c.Transport {
		t.Fatal("direct and proxy transports must differ")
	}
}
