# AnyZone

AnyZone 是一个本地运行的跨平台 DNS 解析管理桌面客户端，基于 Go (Wails v2) 与原生 Web 前端构建。用于在一个工作台内聚合管理多个云厂商账号下的域名与解析记录。

## 功能

### 已支持厂商

仅列出已实现真实 API 适配的厂商：

- 国内：阿里云 DNS（Alidns）、阿里云 ESA、腾讯云 DNS、腾讯云 EdgeOne、DNSPod（Token 或腾讯云 API 密钥）、华为云 DNS
- 海外：Cloudflare、Porkbun、Hetzner DNS、DigitalOcean、GoDaddy
- 私有：PowerDNS（HTTP API）

厂商展示名、凭据字段、支持记录类型等元数据由后端 `internal/provider/meta.go` 统一下发，前端动态生成表单与筛选项。

### 域名与解析记录

- 多账号聚合或单账号域名列表，支持按名称、状态、厂商排序。
- 权威 NS 检测：直连公共 DNS 解析器查询，按后缀边界匹配厂商，支持 10 分钟缓存与批量检测。
- 域名筛选：全部 / 正常 / 未生效 / 已隐藏；支持手动隐藏与恢复，以及按设置自动隐藏未生效域名。
- 解析记录列表：记录值以只读输入框展示，点击即可全选复制；默认窗口尺寸下不出现横向滚动条。
- 记录搜索位于当前域名标题下方，支持关键字搜索与按解析类型筛选。筛选项来自当前厂商支持类型与当前记录实际类型（包含套餐实际返回的类型）。
- 记录增删改：支持 A、AAAA、CNAME、TXT、MX、NS、SRV、CAA 及厂商扩展类型；TTL 支持任意正整数；保留厂商解析线路、Cloudflare 代理开关与备注。

### 安全与本地存储

- PIN 码经 Argon2id 派生密钥，账号凭据使用 AES-256-GCM 加密后落盘，目录与文件权限为 0700 / 0600。
- PIN 连续输错触发冷却锁定；闲置自动锁定同时由前端计时与后端会话校验执行。
- 锁定后清空内存密钥与前端敏感状态；配置文件写入采用临时文件 + fsync + 重命名，并保留 `.bak` 备份用于损坏恢复。
- 支持全局代理与单账号代理，HTTP/HTTPS/SOCKS5，按国内/海外厂商智能分流或全局代理；代理配置非法时直接报错，不会静默直连。

## 构建

```bash
go test ./...
wails build
```

前端为无构建步骤的原生 HTML/CSS/JS，位于 `frontend/`。

## 目录结构

```
app.go                         Wails 绑定与应用服务层
main.go                        应用入口
internal/core/config           配置结构
internal/core/dnsutil          权威 NS 检测与缓存
internal/core/network          共享连接池 HTTP 客户端与代理
internal/core/security         PIN 派生与 AES-GCM 加解密
internal/core/store            本地 JSON 存储与备份恢复
internal/core/assets           内嵌应用图标与 Linux 桌面集成
internal/provider              厂商元数据与各平台适配器
frontend/                      原生前端界面
```
