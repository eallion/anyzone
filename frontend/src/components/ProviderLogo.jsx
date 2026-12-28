import React from "react";
import { GlobeSimpleIcon } from "@phosphor-icons/react";
import cloudflareLogo from "../assets/providers/cloudflare.svg";
import aliyunLogo from "../assets/providers/alibabacloud.svg";
import tencentCloudLogo from "../assets/providers/tencentcloud.svg";
import edgeOneLogo from "../assets/providers/edgeone.svg";
import dnspodLogo from "../assets/providers/dnspod.png";
import huaweiCloudLogo from "../assets/providers/huaweicloud.svg";
import porkbunLogo from "../assets/providers/porkbun.svg";
import hetznerLogo from "../assets/providers/hetzner.svg";
import digitalOceanLogo from "../assets/providers/digitalocean.svg";
import godaddyLogo from "../assets/providers/godaddy.svg";
import powerDnsLogo from "../assets/providers/powerdns.svg";
import volcengineLogo from "../assets/providers/volcengine.png";
import baotaLogo from "../assets/providers/baota.png";
import vultrLogo from "../assets/providers/vultr.png";
import bunnyLogo from "../assets/providers/bunny.png";
import desecLogo from "../assets/providers/desec.png";

const PROVIDER_LOGOS = {
  cloudflare: cloudflareLogo,
  aliyun: aliyunLogo,
  aliyun_esa: aliyunLogo,
  tencent_cloud: tencentCloudLogo,
  tencent_edgeone: edgeOneLogo,
  dnspod: dnspodLogo,
  huawei: huaweiCloudLogo,
  porkbun: porkbunLogo,
  hetzner: hetznerLogo,
  digitalocean: digitalOceanLogo,
  godaddy: godaddyLogo,
  volcengine: volcengineLogo,
  baota: baotaLogo,
  vultr: vultrLogo,
  bunny: bunnyLogo,
  desec: desecLogo,
  powerdns: powerDnsLogo,
};

export default function ProviderLogo({ provider, size = 18, className = "" }) {
  const src = PROVIDER_LOGOS[provider];
  if (!src) {
    return (
      <GlobeSimpleIcon
        size={size}
        className={`provider-logo-fallback ${className}`.trim()}
        aria-hidden="true"
      />
    );
  }
  return (
    <img
      src={src}
      alt=""
      width={size}
      height={size}
      draggable={false}
      className={`provider-logo ${className}`.trim()}
    />
  );
}
