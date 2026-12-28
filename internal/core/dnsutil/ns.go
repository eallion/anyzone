package dnsutil

import (
	"context"
	"net"
	"strings"
	"sync"
	"time"
)

// NSCheckResult 域名权威 NS 检测结果
type NSCheckResult struct {
	AccountID        string   `json:"account_id,omitempty"`
	ExpectedProvider string   `json:"expected_provider,omitempty"`
	Domain           string   `json:"domain"`
	ActualNS         []string `json:"actual_ns"`
	IsMatched        bool     `json:"is_matched"`
	DetectedProvider string   `json:"detected_provider"`
	Status           string   `json:"status"` // matched, mismatched, query_failed, unknown
	ErrorMessage     string   `json:"error_message,omitempty"`
}

// providerNSSuffixes 常见云厂商权威 NS 后缀（按优先级有序匹配，避免 map 迭代造成结果不确定）。
var providerNSSuffixes = []struct {
	Provider string
	Suffixes []string
}{
	{"cloudflare", []string{"cloudflare.com"}},
	{"volcengine", []string{"volces.com"}},
	{"vultr", []string{"vultr.com"}},
	{"bunny", []string{"bunny.net"}},
	{"desec", []string{"desec.io", "desec.org"}},
	// 阿里云 ESA 的站点 NS 由 ESA 分配（如 male1-1.ialicdn.com），与云解析 DNS 的 alidns.com 区分。
	{"aliyun_esa", []string{"ialicdn.com"}},
	{"aliyun", []string{"alidns.com", "hichina.com", "alibabadns.com", "alicloud-dns.com"}},
	{"tencent_edgeone", []string{"teodns.com", "teodns.net", "teodns.cn", "qeodns.com", "edgeone.ai", "edgeone.com", "edgeone.cn"}},
	// 宝塔 DNS 暂无适配器，仅用于识别 NS 归属并在界面标注。
	{"baota", []string{"baotadns.com", "51dns.com"}},
	{"dnspod", []string{"dnspod.net", "dnspod.com", "dnspod.cn"}},
	{"tencent_cloud", []string{"dnspod.net", "dnspod.com", "dnspod.cn", "tencentcloud.com", "tencentcloud.net", "qcloud.com"}},
	{"huawei", []string{"hwclouds-dns.com", "huaweicloud-dns.com", "hwclouds-dns.cn", "huaweicloud-dns.net"}},
	{"porkbun", []string{"porkbun.com"}},
	{"hetzner", []string{"hetzner.com", "hetzner.de"}},
	{"digitalocean", []string{"digitalocean.com"}},
	{"godaddy", []string{"domaincontrol.com"}},
}

// detectProvider 按有序规则识别权威 NS 所属厂商。
func detectProvider(nsList []string) string {
	for _, item := range providerNSSuffixes {
		if matchesAny(nsList, item.Suffixes) {
			return item.Provider
		}
	}
	return "other"
}

func nsMatches(ns, suffix string) bool {
	return ns == suffix || strings.HasSuffix(ns, "."+suffix)
}

func matchesAny(nsList []string, suffixes []string) bool {
	for _, ns := range nsList {
		for _, s := range suffixes {
			if nsMatches(ns, s) {
				return true
			}
		}
	}
	return false
}

var (
	nsCacheMu sync.Mutex
	nsCache   = map[string]nsCacheEntry{}
)

type nsCacheEntry struct {
	hosts []string
	err   error
	at    time.Time
}

const nsCacheTTL = 10 * time.Minute

var publicResolvers = []string{"223.5.5.5:53", "1.1.1.1:53", "8.8.8.8:53"}

// lookupNS 直接向公共解析器查询权威 NS，避免受本机 hosts/VPN/本地 DNS 配置影响，并带 10 分钟缓存。
func lookupNS(ctx context.Context, domain string) ([]string, error) {
	nsCacheMu.Lock()
	if entry, ok := nsCache[domain]; ok {
		ttl := nsCacheTTL
		if entry.err != nil {
			ttl = 30 * time.Second
		}
		if time.Since(entry.at) < ttl {
			nsCacheMu.Unlock()
			return entry.hosts, entry.err
		}
	}
	nsCacheMu.Unlock()

	var lastErr error
	var hosts []string
	for _, server := range publicResolvers {
		addr := server
		resolver := &net.Resolver{
			PreferGo: true,
			Dial: func(dialCtx context.Context, network, _ string) (net.Conn, error) {
				d := net.Dialer{Timeout: 2 * time.Second}
				proto := "udp"
				if strings.HasPrefix(network, "tcp") {
					proto = "tcp"
				}
				return d.DialContext(dialCtx, proto, addr)
			},
		}
		queryCtx, cancel := context.WithTimeout(ctx, 2500*time.Millisecond)
		nss, err := resolver.LookupNS(queryCtx, domain)
		cancel()
		if err != nil {
			lastErr = err
			continue
		}
		for _, ns := range nss {
			host := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(ns.Host), "."))
			if host != "" {
				hosts = append(hosts, host)
			}
		}
		if len(hosts) > 0 {
			lastErr = nil
			break
		}
	}

	nsCacheMu.Lock()
	nsCache[domain] = nsCacheEntry{hosts: hosts, err: lastErr, at: time.Now()}
	nsCacheMu.Unlock()
	return hosts, lastErr
}

// CheckDomainNS 查询并核验域名的权威 Name Server。
func CheckDomainNS(ctx context.Context, domain string, expectedProvider string) NSCheckResult {
	res := NSCheckResult{
		Domain:           domain,
		ExpectedProvider: expectedProvider,
		Status:           "unknown",
	}

	cleanDomain := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(domain), "."))
	if cleanDomain == "" {
		res.Status = "query_failed"
		res.ErrorMessage = "域名为空"
		return res
	}

	// 私有/自建 DNS 无法通过公网 NS 归属判断。
	if expectedProvider == "powerdns" || expectedProvider == "bind9_rfc2136" || expectedProvider == "adguard_home" {
		res.IsMatched = true
		res.Status = "matched"
		res.DetectedProvider = expectedProvider
		return res
	}

	nsList, err := lookupNS(ctx, cleanDomain)
	if err != nil {
		res.Status = "query_failed"
		res.ErrorMessage = err.Error()
		res.IsMatched = false
		return res
	}
	if len(nsList) == 0 {
		res.Status = "query_failed"
		res.ErrorMessage = "未查到公网权威 NS 记录"
		return res
	}
	res.ActualNS = nsList

	// 1. 检测实际归属厂商（有序匹配，结果稳定）。
	detected := detectProvider(nsList)

	// 2. 判断是否匹配预期厂商。
	matched := false
	foundExpected := false
	for _, item := range providerNSSuffixes {
		if item.Provider == expectedProvider {
			foundExpected = true
			matched = matchesAny(nsList, item.Suffixes)
			break
		}
	}
	if !foundExpected {
		// 没有预设 NS 规则的厂商（自建/未知）默认信任。
		matched = true
	}

	res.IsMatched = matched
	res.DetectedProvider = detected
	if matched {
		res.Status = "matched"
		if expectedProvider != "" {
			res.DetectedProvider = expectedProvider
		}
	} else {
		res.Status = "mismatched"
	}
	return res
}
