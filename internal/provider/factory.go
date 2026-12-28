package provider

import (
	"fmt"
	"net/http"

	"anyzone/internal/core/config"
	"anyzone/internal/core/network"
)

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

// CreateProvider 根据账号、解密凭据及代理配置生成对应的 DNSProvider 实例。
func CreateProvider(account config.Account, creds config.Credentials, settings config.Settings) (DNSProvider, error) {
	proxyURL := settings.ProxyURL
	if account.CustomProxy != "" {
		proxyURL = account.CustomProxy
	}

	client, err := network.BuildHttpClient(network.ClientOptions{
		ProxyEnabled: settings.ProxyEnabled,
		ProxyURL:     proxyURL,
		ProxyRouting: settings.ProxyRouting,
		IsDomestic:   IsDomesticProvider(account.Provider),
	})
	if err != nil {
		return nil, err
	}
	return CreateProviderWithClient(account, creds, client)
}

// CreateProviderWithClient 根据厂商类型创建对应适配器；仅支持 metas 中声明的厂商。
func CreateProviderWithClient(account config.Account, creds config.Credentials, client *http.Client) (DNSProvider, error) {
	if _, ok := GetProviderMeta(account.Provider); !ok {
		return nil, fmt.Errorf("暂不支持该 DNS 厂商: %s", account.Provider)
	}

	ak := firstNonEmpty(creds.AccessKeyId, creds.ApiKey)
	sk := firstNonEmpty(creds.AccessKeySecret, creds.ApiSecret)
	token := firstNonEmpty(creds.ApiToken, creds.Token)

	switch account.Provider {
	case config.ProviderCloudflare:
		if token == "" {
			return nil, fmt.Errorf("Cloudflare 缺少 API Token")
		}
		return NewCloudflareProvider(client, token, account.ID), nil

	case config.ProviderAliyun:
		if ak == "" || sk == "" {
			return nil, fmt.Errorf("阿里云 (Alidns) 缺少 AccessKey ID 或 AccessKey Secret")
		}
		return NewAliyunProvider(client, ak, sk, account.ID, config.ProviderAliyun), nil

	case config.ProviderAliyunESA:
		if ak == "" || sk == "" {
			return nil, fmt.Errorf("阿里云 ESA 缺少 AccessKey ID 或 AccessKey Secret")
		}
		p := NewAliyunProvider(client, ak, sk, account.ID, config.ProviderAliyunESA)
		if creds.Region != "" {
			p.SetRegion(creds.Region)
		}
		return p, nil

	case config.ProviderTencentCloud:
		if ak != "" && sk != "" {
			return NewTencentCloudProviderWithCustomName(client, ak, sk, account.ID, config.ProviderTencentCloud, false), nil
		}
		if creds.TokenId != "" && creds.Token != "" {
			return NewDNSPodProvider(client, creds.TokenId, creds.Token, account.ID, false), nil
		}
		return nil, fmt.Errorf("腾讯云缺少 SecretId 或 SecretKey (CAM 访问密钥)")

	case config.ProviderTencentEdgeOne:
		if ak == "" || sk == "" {
			return nil, fmt.Errorf("腾讯云 EdgeOne 缺少 SecretId 或 SecretKey")
		}
		return NewTencentCloudProviderWithCustomName(client, ak, sk, account.ID, config.ProviderTencentEdgeOne, true), nil

	case config.ProviderDNSPod:
		if creds.TokenId != "" && creds.Token != "" {
			return NewDNSPodProvider(client, creds.TokenId, creds.Token, account.ID, false), nil
		}
		if ak != "" && sk != "" {
			return NewTencentCloudProviderWithCustomName(client, ak, sk, account.ID, config.ProviderDNSPod, false), nil
		}
		return nil, fmt.Errorf("DNSPod 缺少有效认证信息：请填写 DNSPod Token 或腾讯云 API 密钥")

	case config.ProviderHuawei:
		if ak == "" || sk == "" {
			return nil, fmt.Errorf("华为云 DNS 缺少 Access Key ID 或 Secret Access Key")
		}
		return NewHuaweiProvider(client, ak, sk, creds.Region, account.ID), nil

	case config.ProviderVolcengine:
		if ak == "" || sk == "" {
			return nil, fmt.Errorf("火山引擎 DNS 缺少 AccessKey ID 或 SecretAccessKey")
		}
		return NewVolcengineProvider(client, ak, sk, creds.Region, account.ID), nil

	case config.ProviderBaota:
		if creds.AccountID == "" || ak == "" || sk == "" {
			return nil, fmt.Errorf("宝塔 DNS 缺少 Account ID、Access Key 或 Secret Key")
		}
		return NewBaotaProvider(client, creds.AccountID, ak, sk, account.ID), nil

	case config.ProviderPorkbun:
		key := firstNonEmpty(creds.ApiKey, creds.AccessKeyId)
		secret := firstNonEmpty(creds.SecretApiKey, creds.ApiSecret)
		if key == "" || secret == "" {
			return nil, fmt.Errorf("Porkbun 缺少 API Key 或 Secret API Key")
		}
		return NewPorkbunProvider(client, key, secret, account.ID), nil

	case config.ProviderHetzner:
		if token == "" {
			return nil, fmt.Errorf("Hetzner 缺少 Auth-API-Token")
		}
		return NewHetznerProvider(client, token, account.ID), nil

	case config.ProviderDigitalOcean:
		if token == "" {
			return nil, fmt.Errorf("DigitalOcean 缺少 Personal Access Token")
		}
		return NewDigitalOceanProvider(client, token, account.ID), nil

	case config.ProviderGoDaddy:
		if ak == "" || sk == "" {
			return nil, fmt.Errorf("GoDaddy 缺少 API Key 或 API Secret")
		}
		return NewGoDaddyProvider(client, ak, sk, account.ID), nil

	case config.ProviderVultr:
		if token == "" {
			return nil, fmt.Errorf("Vultr 缺少 API Token")
		}
		return NewVultrProvider(client, token, account.ID), nil

	case config.ProviderBunny:
		if token == "" {
			return nil, fmt.Errorf("Bunny DNS 缺少 API Key")
		}
		return NewBunnyProvider(client, token, account.ID), nil

	case config.ProviderDeSEC:
		if token == "" {
			return nil, fmt.Errorf("deSEC 缺少 API Token")
		}
		return NewDESECProvider(client, token, account.ID), nil

	case config.ProviderPowerDNS:
		if creds.ServerUrl == "" || token == "" {
			return nil, fmt.Errorf("PowerDNS 缺少服务器地址或 API Key")
		}
		return NewPowerDNSProvider(client, creds.ServerUrl, token, account.ID), nil

	default:
		return nil, fmt.Errorf("暂不支持该 DNS 厂商: %s", account.Provider)
	}
}
