package provider

import "sync"

// ProviderMeta 描述一个受支持厂商的展示、凭据与能力信息，是前后端的唯一事实来源。
type ProviderMeta struct {
	Key              string   `json:"key"`
	Name             string   `json:"name"`
	Short            string   `json:"short"`
	Group            string   `json:"group"`     // domestic / global / private
	CredKind         string   `json:"cred_kind"` // token / aksk / dnspod / porkbun / server
	SupportsLines    bool     `json:"supports_lines"`
	SupportsProxied  bool     `json:"supports_proxied"`
	SupportsComments bool     `json:"supports_comments"`
	SupportsNS       bool     `json:"supports_ns"`
	SupportsCNAME    bool     `json:"supports_cname"`
	NeedsRegion      bool     `json:"needs_region,omitempty"`
	RecordTypes      []string `json:"record_types"`
	AKLabel          string   `json:"ak_label,omitempty"`
	SKLabel          string   `json:"sk_label,omitempty"`
	Help             string   `json:"help,omitempty"`
}

var commonRecordTypes = []string{"A", "AAAA", "CNAME", "TXT", "MX", "NS", "SRV", "CAA"}

var providerMetas = []ProviderMeta{
	{Key: "cloudflare", Name: "Cloudflare", Short: "CF", Group: "global", CredKind: "token", SupportsNS: true, SupportsProxied: true, SupportsComments: true,
		RecordTypes: []string{"A", "AAAA", "CNAME", "TXT", "MX", "NS", "SRV", "CAA", "HTTPS", "SVCB", "PTR"},
		Help:        "具备 Zone.DNS 读写权限的受限 API Token。"},
	{Key: "aliyun", Name: "阿里云 DNS", Short: "阿里", Group: "domestic", CredKind: "aksk", SupportsNS: true, SupportsLines: true, SupportsComments: true,
		RecordTypes: commonRecordTypes, AKLabel: "AccessKey ID", SKLabel: "AccessKey Secret", Help: "建议使用 RAM 子账号并授予 AliyunDNSFullAccess。"},
	{Key: "aliyun_esa", Name: "阿里云 ESA", Short: "ESA", Group: "domestic", CredKind: "aksk", SupportsNS: true, SupportsCNAME: true, SupportsComments: true, NeedsRegion: true,
		RecordTypes: commonRecordTypes, AKLabel: "AccessKey ID", SKLabel: "AccessKey Secret", Help: "用于管理阿里云 ESA 边缘安全加速站点与解析。"},
	{Key: "tencent_cloud", Name: "腾讯云 DNS", Short: "腾讯", Group: "domestic", CredKind: "aksk", SupportsNS: true, SupportsLines: true, SupportsComments: true,
		RecordTypes: commonRecordTypes, AKLabel: "SecretId", SKLabel: "SecretKey", Help: "腾讯云 CAM 访问密钥。"},
	{Key: "tencent_edgeone", Name: "腾讯云 EdgeOne", Short: "EO", Group: "domestic", CredKind: "aksk", SupportsNS: true, SupportsCNAME: true,
		RecordTypes: commonRecordTypes, AKLabel: "SecretId", SKLabel: "SecretKey", Help: "腾讯云 EdgeOne 边缘安全加速平台密钥。"},
	{Key: "volcengine", Name: "火山引擎 DNS", Short: "火山", Group: "domestic", CredKind: "aksk", SupportsNS: true, SupportsLines: true, SupportsComments: true,
		RecordTypes: commonRecordTypes, AKLabel: "AccessKey ID", SKLabel: "SecretAccessKey", Help: "火山引擎云解析 DNS 的 AccessKey ID 与 SecretAccessKey。"},
	{Key: "baota", Name: "宝塔 DNS", Short: "宝塔", Group: "domestic", CredKind: "baota", SupportsNS: true, SupportsComments: true,
		RecordTypes: commonRecordTypes, Help: "在宝塔域名管理后台的域名安全 / API 管理中创建 API 密钥（Account ID、Access Key、Secret Key），每日限额 2000 次。"},
	{Key: "dnspod", Name: "DNSPod", Short: "DP", Group: "domestic", CredKind: "dnspod", SupportsNS: true, SupportsLines: true, SupportsComments: true,
		RecordTypes: commonRecordTypes, Help: "支持 DNSPod Token 或腾讯云 API 密钥两种认证方式。"},
	{Key: "huawei", Name: "华为云 DNS", Short: "华为", Group: "domestic", CredKind: "aksk", SupportsNS: true, SupportsComments: true, NeedsRegion: true,
		RecordTypes: commonRecordTypes, AKLabel: "Access Key ID", SKLabel: "Secret Access Key", Help: "华为云 DNS 的 Access Key ID 与 Secret Access Key；Region 可选，默认 cn-south-1。"},
	{Key: "porkbun", Name: "Porkbun", Short: "Porkbun", Group: "global", CredKind: "porkbun", SupportsNS: true, SupportsComments: true,
		RecordTypes: []string{"A", "AAAA", "CNAME", "ALIAS", "TXT", "MX", "NS", "SRV", "CAA", "TLSA", "HTTPS", "SVCB"}},
	{Key: "hetzner", Name: "Hetzner DNS", Short: "Hetzner", Group: "global", CredKind: "token", SupportsNS: true,
		RecordTypes: []string{"A", "AAAA", "CNAME", "TXT", "MX", "NS", "SRV", "CAA", "TLSA", "PTR", "DS"},
		Help:        "Hetzner DNS 控制台生成的 Auth-API-Token。"},
	{Key: "digitalocean", Name: "DigitalOcean", Short: "DO", Group: "global", CredKind: "token", SupportsNS: true,
		RecordTypes: commonRecordTypes, Help: "具备读写权限的 Personal Access Token。"},
	{Key: "godaddy", Name: "GoDaddy", Short: "GoDaddy", Group: "global", CredKind: "aksk", SupportsNS: true,
		RecordTypes: commonRecordTypes, AKLabel: "API Key", SKLabel: "API Secret", Help: "developer.godaddy.com 生成的 Production 密钥。"},
	{Key: "vultr", Name: "Vultr", Short: "Vultr", Group: "global", CredKind: "token", SupportsNS: true,
		RecordTypes: []string{"A", "AAAA", "CNAME", "TXT", "MX", "NS", "SRV", "CAA", "SSHFP"}, Help: "Vultr API v2 Personal Access Token。"},
	{Key: "bunny", Name: "Bunny DNS", Short: "Bunny", Group: "global", CredKind: "token", SupportsNS: true,
		RecordTypes: []string{"A", "AAAA", "CNAME", "TXT", "MX", "NS", "SRV", "CAA", "PTR", "HTTPS", "SVCB"}, Help: "Bunny.net Account API Key（DNS 区域访问密钥）。"},
	{Key: "desec", Name: "deSEC", Short: "deSEC", Group: "global", CredKind: "token", SupportsNS: true,
		RecordTypes: []string{"A", "AAAA", "CNAME", "TXT", "MX", "NS", "SRV", "CAA", "PTR", "HTTPS", "SVCB", "TLSA", "SPF", "LOC", "NAPTR", "SSHFP"}, Help: "deSEC 账户设置中生成的 API Token。"},
	{Key: "powerdns", Name: "PowerDNS", Short: "PowerDNS", Group: "private", CredKind: "server", SupportsNS: true, SupportsComments: false,
		RecordTypes: []string{"A", "AAAA", "CNAME", "TXT", "MX", "NS", "SRV", "CAA", "PTR", "TLSA", "SSHFP", "SPF", "LOC", "NAPTR"},
		Help:        "PowerDNS Authoritative Server 的 HTTP API 地址与 X-API-Key。"},
}

var (
	metaOnce  sync.Once
	metaByKey map[string]ProviderMeta
)

func initMeta() {
	metaOnce.Do(func() {
		metaByKey = make(map[string]ProviderMeta, len(providerMetas))
		for _, m := range providerMetas {
			metaByKey[m.Key] = m
		}
	})
}

// GetProviderMetas 返回所有受支持厂商的元数据。
func GetProviderMetas() []ProviderMeta {
	out := make([]ProviderMeta, len(providerMetas))
	copy(out, providerMetas)
	return out
}

// GetProviderMeta 返回指定厂商元数据。
func GetProviderMeta(key string) (ProviderMeta, bool) {
	initMeta()
	m, ok := metaByKey[key]
	return m, ok
}

// IsDomesticProvider 判断是否为国内厂商。
func IsDomesticProvider(key string) bool {
	m, ok := GetProviderMeta(key)
	return ok && m.Group == "domestic"
}
