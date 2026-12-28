# AnyZone

AnyZone 是一个本地运行的跨平台 DNS 解析管理桌面客户端，基于 Go (Wails v2) 与 React + Cloudflare Kumo（Base UI）前端构建。用于在一个工作台内聚合管理多个云厂商账号下的域名与解析记录。

## 功能

### 已支持厂商

仅列出已实现真实 API 适配的厂商：

- 国内：阿里云 DNS（Alidns）、阿里云 ESA、腾讯云 DNS、腾讯云 EdgeOne、DNSPod（Token 或腾讯云 API 密钥）、华为云 DNS（Access Key ID + Secret Access Key）、火山引擎 DNS、宝塔 DNS
- 海外：Cloudflare、Porkbun、Hetzner DNS、DigitalOcean、GoDaddy、Vultr、Bunny DNS、deSEC
- 私有：PowerDNS（HTTP API）

厂商展示名、凭据字段、支持记录类型等元数据由后端 `internal/provider/meta.go` 统一下发，前端动态生成表单与筛选项。

### 域名与解析记录

- 侧栏以树形结构展示云厂商账号与其域名，账号默认收起，点击账号节点或箭头均可展开/收起，可承载大量账号与域名；点击无域名的账号会选中该账号并清空当前域名，不会误展开或串到其他账号；厂商使用官方图标标识。账号行显示“账号名称”与副标题“厂商名称 · 脱敏凭据标识”，同一厂商多个不同 Access Key/Token 账号可直接区分；同名账号无凭据标识时追加短账号 ID。
- 权威 NS 检测：直连公共 DNS 解析器查询，按后缀边界匹配厂商（覆盖 Cloudflare、阿里云 DNS、阿里云 ESA、腾讯云 DNS、腾讯云 EdgeOne（teodns/edgeone/qeodns）、DNSPod、华为云、Porkbun、Hetzner、DigitalOcean、GoDaddy、火山引擎、Vultr、Bunny DNS、deSEC、宝塔 DNS 等），支持 10 分钟缓存与批量检测；归属以真实公共 DNS 查询结果为准，不以厂商接入状态代替。
- 接入模式与状态：厂商元数据声明 `supports_ns` / `supports_cname` 能力。纯 NS 托管厂商（Cloudflare DNS、阿里云 DNS、DNSPod 等）在权威 NS 与当前厂商不一致时标记“未生效”并提示修改 NS；同时支持 NS 与 CNAME 接入的厂商（如 EdgeOne、阿里云 ESA）或接入方式为 CNAME 的域名，即使权威 NS 在其他厂商（例如 NS 在 Cloudflare、通过 CNAME 接入 EdgeOne）也视为正常，不误报“未生效”，实际权威 NS 仍保留用于信息提示。纯 CNAME 接入平台可在元数据中只声明 `supports_cname`。
- 域名列表严格按各厂商 API 返回结果展示，不做跨厂商去重：同一域名可以同时出现在多个云厂商账号下，各条目独立保留并可分别管理解析记录；即使公网权威 NS 未指向该厂商，仍可修改该厂商内部的解析记录。已停用、暂停、待生效等状态的域名同样展示，并标注“已停用”“待生效”等状态徽章。
- 域名筛选：全部 / 正常 / 未生效 / 已隐藏；支持手动隐藏与恢复；账号与域名均支持按名称、状态、厂商排序。只有需要 NS 托管的域名在权威 NS 不匹配时才计入“未生效”；域名列表每页数量默认 10 个，可在设置中调整。
- 解析记录列表：记录值使用 Cloudflare Kumo `ClipboardText` 只读复制字段展示，支持单击选中文本、悬停查看完整值与一键复制；默认窗口尺寸下不出现横向滚动条。
- 记录搜索位于当前域名标题下方，支持关键字搜索、按解析类型筛选与按线路树筛选；搜索、类型与线路筛选共同作用于当前记录列表。
- 批量操作：记录表格支持复选框与“全选当前筛选结果”，可对全部记录或搜索/筛选结果批量修改（记录值、TTL、优先级、备注、线路、代理状态）或批量删除；留空字段保持不变。
- 解析记录迁移：支持把同一域名在旧厂商的解析记录复制到目标厂商（如旧解析在阿里云、新 NS 在腾讯云或 Cloudflare）。支持全量或勾选部分记录迁移，迁移前预览类型支持、TTL/线路/代理/备注转换与冲突；支持“追加同主机记录”和“跳过目标已有同名同类型记录”两种策略。迁移只写入目标域名记录，不修改 NS，不删除源记录；不支持的目标记录类型会明确标记并跳过，执行结果逐条返回。
- 解析线路：仅支持解析线路的厂商（阿里云 DNS、腾讯云 DNS、DNSPod 等）显示线路列、线路筛选与线路表单字段；Cloudflare 等不支持线路的厂商隐藏线路列与线路筛选。线路列表按各厂商 API 返回的当前套餐可用线路构建：阿里云按 `FatherCode` 构建多级树，腾讯云优先使用 `DescribeRecordLineCategoryList` 按 `Useful`/`SubGroup` 构建，DNSPod 使用 `Record.Line.Category` 按 `useful`/`subgroup` 构建。线路筛选与记录表单使用可展开、可搜索的树形下拉（`LineTreeSelect`），一级按运营商/地区分组，展开后显示省级/区域线路，并支持关键字过滤。
- 记录增删改：支持 A、AAAA、CNAME、TXT、MX、NS、SRV、CAA 及厂商扩展类型；TTL 支持任意正整数；保留厂商解析线路、Cloudflare 代理开关与备注。

### 安全与本地存储

- PIN 码经 Argon2id 派生密钥，账号凭据使用 AES-256-GCM 加密后落盘，目录与文件权限为 0700 / 0600。
- PIN 连续输错触发冷却锁定；闲置自动锁定同时由前端计时与后端会话校验执行。
- 锁定后清空内存密钥与前端敏感状态；配置文件写入采用临时文件 + fsync + 重命名，并保留 `.bak` 备份用于损坏恢复。
- 支持全局代理与单账号代理，HTTP/HTTPS/SOCKS5，按国内/海外厂商智能分流或全局代理；代理配置非法时直接报错，不会静默直连。
- 配置导入导出：设置中支持将完整配置（设置与 AES 加密后的账号凭据）导出为 JSON 文件，或从 JSON 文件导入替换；导入成功后自动锁定应用，需要对应 PIN 解锁。

## 构建

前端使用 React 19、Vite、Tailwind CSS v4 与 Cloudflare Kumo（基于 Base UI）。

```bash
go install github.com/wailsapp/wails/v2/cmd/wails@v2.16.0
cd frontend
npm ci
npm run build
cd ..
go test ./...
wails build -tags webkit2_41
```

Linux 使用 WebKitGTK 4.1 时需要 `-tags webkit2_41`（GitHub Actions 已按该参数构建）。`wails build` 会根据 `wails.json` 自动执行前端的 `npm ci` 与 `npm run build`，并将 `frontend/dist` 嵌入二进制。也可直接用 Go 构建：

```bash
go build -tags "desktop,production,webkit2_41" -ldflags "-X main.AppVersion=1.2.0" -o build/bin/anyzone .
```

前端开发预览：

```bash
cd frontend
npm run dev
```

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
frontend/                      React + Vite + Kumo 前端界面
```
