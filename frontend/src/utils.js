export const zoneKey = (z) => `${z.account_id || ""}:${z.name || ""}`;

export const NS_PLATFORM_LABELS = {
  cloudflare: "Cloudflare",
  aliyun: "阿里云 DNS",
  aliyun_esa: "阿里云 ESA",
  tencent_cloud: "腾讯云 DNS",
  tencent_edgeone: "腾讯云 EdgeOne",
  dnspod: "DNSPod",
  huawei: "华为云 DNS",
  porkbun: "Porkbun",
  hetzner: "Hetzner DNS",
  digitalocean: "DigitalOcean",
  godaddy: "GoDaddy",
  powerdns: "PowerDNS",
  baota: "宝塔 DNS",
};

export function providerLabel(key, metaByKey) {
  if (!key) return "";
  return metaByKey?.[key]?.name || NS_PLATFORM_LABELS[key] || key;
}

export const recordKey = (r) =>
  String(r?.id || `${r?.type || ""}:${r?.name || ""}:${r?.content || ""}`);
