# AnyZone

AnyZone 是一个本地运行的跨平台 DNS 解析管理客户端。桌面端使用 Go 与 egoist/mygo Native UI 构建，Web/Docker 版复用同一套 Go 业务服务并继续提供 React + Cloudflare Kumo（Base UI）界面。用于在一个工作台内聚合管理多个云厂商账号下的域名与解析记录。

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
- 解析记录列表：记录值支持只读选择、悬停查看完整值与一键复制完整内容；原生桌面端使用虚拟化表格与 `CopyValue` 组件，Web 端继续使用 Kumo `ClipboardText`。默认窗口尺寸下不出现横向滚动条。
- 记录搜索位于当前域名标题下方，支持关键字搜索、按解析类型筛选与按线路树筛选；搜索、类型与线路筛选共同作用于当前记录列表。
- 批量操作：记录表格支持复选框与“全选当前筛选结果”，可对全部记录或搜索/筛选结果批量修改（记录值、TTL、优先级、备注、线路、代理状态）或批量删除；留空字段保持不变。
- 解析记录迁移：支持把同一域名在旧厂商的解析记录复制到目标厂商（如旧解析在阿里云、新 NS 在腾讯云或 Cloudflare）。支持全量或勾选部分记录迁移，迁移前预览类型支持、TTL/线路/代理/备注转换与冲突；支持“追加同主机记录”和“跳过目标已有同名同类型记录”两种策略。迁移只写入目标域名记录，不修改 NS，不删除源记录；不支持的目标记录类型会明确标记并跳过，执行结果逐条返回。
- 解析线路：仅支持解析线路的厂商（阿里云 DNS、腾讯云 DNS、DNSPod 等）显示线路列、线路筛选与线路表单字段；Cloudflare 等不支持线路的厂商隐藏线路列与线路筛选。线路列表按各厂商 API 返回的当前套餐可用线路构建：阿里云按 `FatherCode` 构建多级树，腾讯云优先使用 `DescribeRecordLineCategoryList` 按 `Useful`/`SubGroup` 构建，DNSPod 使用 `Record.Line.Category` 按 `useful`/`subgroup` 构建。线路筛选与记录表单使用可展开、可搜索的树形下拉（`LineTreeSelect`），一级按运营商/地区分组，展开后显示省级/区域线路，并支持关键字过滤。
- 记录增删改：支持 A、AAAA、CNAME、TXT、MX、NS、SRV、CAA 及厂商扩展类型；TTL 支持任意正整数；保留厂商解析线路、Cloudflare 代理开关与备注。

### 安全与本地存储

- PIN 码经 Argon2id 派生密钥，账号凭据使用 AES-256-GCM 加密后落盘，目录与文件权限为 0700 / 0600。
- PIN 连续输错触发冷却锁定；闲置自动锁定同时由界面计时与后端会话校验执行。
- 锁定后清空内存密钥与界面敏感状态；配置文件写入采用临时文件 + fsync + 重命名，并保留 `.bak` 备份用于损坏恢复。
- 支持全局代理与单账号代理，HTTP/HTTPS/SOCKS5，按国内/海外厂商智能分流或全局代理；代理配置非法时直接报错，不会静默直连。
- 配置导入导出：设置中支持将完整配置（设置与 AES 加密后的账号凭据）导出为 JSON 文件，或从 JSON 文件导入替换；原生桌面端使用 MyGo 原生打开/保存对话框，Web 端使用浏览器下载/上传；导入成功后自动锁定应用，需要对应 PIN 解锁。

## 构建

桌面端为 MyGo Native UI，不需要 Node/Bun 或 WebView 构建；Web/Docker 界面继续使用 React 19、Vite、Tailwind CSS v4 与 Cloudflare Kumo（基于 Base UI）。

### 桌面端

要求 Go 1.27.3+。MyGo 固定为 `v1.0.0-beta.20`，通过 `go.mod` 的 Go tool 依赖调用 `go tool mygo`；Linux 运行需要 GTK 4.6+，Windows/macOS 不需要额外 WebView Runtime。可用 `go tool mygo doctor` 检查本机环境。

```bash
go mod download
go test -count=1 ./...
go vet ./...
go tool mygo vet
MYGO_LDFLAGS="-X main.AppVersion=3.0.2" go tool mygo build -platform linux/amd64 -o build -version 3.0.2
```

版本号同时维护 `version.go` 的 `AppVersion` 与 `mygo.json` 的 `version`；发布构建通过 `-version` 与 `MYGO_LDFLAGS` 同步应用内版本号。`mygo.json` 描述应用标识 `com.github.eallion.anyzone`、包名 `anyzone`、图标与 Linux 打包格式（`deb`、`rpm`、`pkgbuild`、`appimage`），`linux.webview=false` 使 Linux 包只依赖 GTK 4.6+，不依赖 WebKitGTK。

构建产物位于 `build/<os>-<arch>/`：

- Linux：可执行文件 `anyzone`、desktop entry、`anyzone_<version>_amd64.deb` / `anyzone_<version>_arm64.deb`、RPM、PKGBUILD、`anyzone-<version>-linux-<arch>.tar.gz` 与 `anyzone-<version>-linux-<arch>.AppImage`。
- Windows：`AnyZone.exe`、便携 zip 与 `anyzone-setup-<version>-<arch>.exe` NSIS 安装包。
- macOS：在 macOS 构建机上生成 `.app` 与 `darwin/arm64`、`darwin/universal` 的 `.dmg`。未配置签名/公证凭据时 MyGo 使用 ad hoc 签名，产物不会通过 Gatekeeper 分发校验。

旧 Wails 发布资产 `anyzone_<version>_linux_amd64.deb` 的命名已改为 MyGo 的 `anyzone_<version>_amd64.deb`；现有 deb-get 规则 `anyzone.*(amd64|x86_64)\.deb` 仍可匹配，硬编码旧文件名的外部下载脚本需要同步更新。`.github/workflows/build-and-release.yml` 在推送 `v*` tag 或手动触发时使用固定版本 `go tool mygo` 构建三平台产物并上传 Release 与 `checksums.txt`；Windows 安装包和 Linux AppImage 缺失会使构建失败。

也可直接用 Go 构建本地可执行文件（不生成安装包）：

```bash
go build -ldflags "-X main.AppVersion=3.0.2" -o build/bin/anyzone .
```

### Web 前端与轻量服务端

React 前端仅用于 Web/Docker 版，桌面原生端不加载 React 或 WebView。前端开发预览：

```bash
cd frontend
npm ci
npm run dev
```

轻量 Web 服务端使用 `server` 构建标签，静态链接且不引入 MyGo、GTK、Wails 或桌面资源包：

```bash
npm --prefix frontend run build
node --test frontend/src/api.test.mjs
CGO_ENABLED=0 go build -tags server -mod=readonly -trimpath -ldflags="-s -w -X main.AppVersion=3.0.2" -o anyzone-server .
./scripts/check-server-build.sh
```

`./scripts/check-server-build.sh` 同时执行默认与 `server` 两套 Go 测试，校验服务端依赖隔离、静态链接以及桌面端使用 MyGo Native UI。

## 性能测量

桌面端支持 `ANYZONE_PERF=1` 脱敏性能标记（JSON 行输出到标准输出，不记录账号、域名或记录内容）与进程树测量脚本：

```bash
node scripts/measure-desktop.mjs --binary ./build/linux-amd64/anyzone --out /tmp/opencode/anyzone-native-perf.json
```

脚本使用临时工作目录下的 `anyzone_data/` 隔离配置，统计冷启动到 `ui_ready` 的 p50/p95 以及静置后的进程树 CPU/RSS。测量口径、参考机信息与基线和 Native 结果见 `docs/perf/README.md` 与 `docs/perf/RESULTS.md`；未达到 10 倍目标的指标会在结果文档中如实说明，不将 MyGo 官方示例数据当作 AnyZone 成绩。

## Docker 运行（Web 版）

Docker 镜像复用与桌面版相同的 Go 业务核心和 React Web 界面，不依赖 MyGo、GTK、WebKitGTK 或桌面环境。最终镜像基于 Alpine，仅安装 `ca-certificates`，以非 root 用户 `65532:65532` 运行，默认监听 8080 端口，配置文件位于 `/data/anyzone.json`。镜像体积目标低于 50 MB；2.2.1 实测未压缩体积为 25,917,316 字节（约 24.72 MiB），3.0.2 镜像需重新构建后更新实测值。

### 本地构建

版本自动从 `mygo.json` 读取：

```bash
APP_VERSION="$(node -p 'require("./mygo.json").version')"
docker build --build-arg "APP_VERSION=${APP_VERSION}" -t anyzone:local .
```

### 运行

推荐绑定本机回环地址并使用命名卷持久化配置：

```bash
docker volume create anyzone-data
docker run -d --name anyzone \
  --restart unless-stopped \
  -p 127.0.0.1:8080:8080 \
  -v anyzone-data:/data \
  anyzone:local
```

打开 `http://127.0.0.1:8080`，首次进入请设置安全 PIN，之后使用与桌面版相同的界面与全部业务功能。容器健康检查端点为 `/healthz`，会跟随 `ANYZONE_ADDR` 的监听端口探测。

### 从桌面版迁移配置

- UI 导入：先在容器中设置任意初始 PIN 并解锁，在“设置 -> 配置备份”中使用“导入配置”选择桌面版导出的 `anyzone-backup.json`；导入成功后应用会锁定，请使用原配置文件对应的 PIN 解锁（账号凭据使用原 PIN 加密）。旧 Wails 版本导出的同格式配置与现有 `anyzone.json` 可继续使用，无需转换。
- 停机拷贝：停止容器后，将桌面配置备份到数据卷内路径 `/data/anyzone.json`，保持文件属主 `65532:65532`、权限 `0600`，再启动容器并用原 PIN 解锁。不要在容器运行期间直接覆盖 `/data/anyzone.json`。

### 升级镜像

本地重新 `docker build`（或未来从镜像仓库拉取新版本）后，停止并删除旧容器，再用同一个 `anyzone-data` 卷重新 `docker run`。删除容器不会删除命名卷；请勿对包含正式数据的数据卷执行 `docker compose down -v` 或 `docker volume rm`。

### 远程访问与 HTTPS

默认 `-p 127.0.0.1:8080:8080` 仅允许本机访问。需要局域网或公网访问时，请置于受信任的 HTTPS 反向代理之后，并添加 `-e ANYZONE_SECURE_COOKIE=1` 使会话 Cookie 仅通过 HTTPS 发送。普通 HTTP 局域网访问下浏览器可能禁用 `navigator.clipboard`，前端会使用 `execCommand` 回退，但 PIN 与解析记录内容仍建议只在 HTTPS 下传输。

为防 DNS Rebinding，服务端会校验请求 Host 与 Origin 白名单：默认只允许 `localhost`、`127.0.0.1`、`::1`；通过自定义域名、局域网 IP 或反向代理访问时，必须附加 `-e ANYZONE_ALLOWED_HOSTS=anyzone.example.com,192.168.1.10`（逗号分隔，按主机名匹配、端口不限；反向代理需保留原始 Host），否则请求返回 `403`。

### 网络与代理差异

容器内权威 NS 检测通过 `dnsutil` 直连公共 DNS 解析器（UDP/TCP），厂商 API 请求走容器网络；设置中的全局代理只影响应用内 API 客户端，与桌面版行为一致。宿主机需要通过代理访问海外厂商 API 时，可在设置中配置代理，或在容器层配置网络策略。

### 限制与清理

- 单容器同一时间只允许一个活动会话，同一数据卷同一时间只能由一个 AnyZone 进程读写。
- Web 模式不支持子路径挂载（如 `/anyzone` 前缀），请部署在域名根路径。
- 未登录状态下的远程 PIN 重置默认关闭；确需使用时显式设置 `-e ANYZONE_ALLOW_PIN_RESET=1`（会允许未登录访问者清空应用数据）。
- 仅清理明确命名的测试容器与卷，例如确认容器名称后执行 `docker stop anyzone && docker rm anyzone`，确认不再需要数据后再执行 `docker volume rm anyzone-data`；不要使用通配符或批量清理命令误删其他容器和数据卷。

## 目录结构

```
app.go                          main 包 App 别名、构造辅助与共享服务入口
version.go                     AppVersion 版本号（与 mygo.json 的 version 同步）
main.go                        桌面端 MyGo Native UI 入口（!server）
main_server.go                 Web 服务端入口（server）
server_session.go              Web 会话令牌与 Cookie
server_rpc.go                  Web RPC 路由与方法白名单
server_http.go                 HTTP 路由、静态资源与配置导入导出
mygo.json                      MyGo 应用元数据、图标与 Linux 打包配置
perf_test.go                    根包性能标记脱敏测试（实现位于 internal/service/perf.go）
Dockerfile / .dockerignore     轻量 Web 镜像（Go 1.27.3 构建阶段）
scripts/check-server-build.sh  桌面/服务端双构建检查与依赖隔离检查
scripts/verify-server-ui.mjs   真服务端浏览器 E2E 验证
scripts/measure-desktop.mjs    桌面冷启动与进程树 CPU/RSS 测量脚本
docs/perf/README.md            测量口径、参考机与基线说明
docs/perf/RESULTS.md           基线/Native 实测结果与 10 倍目标结论
internal/service               共享业务服务层（PIN、账号、域名、记录、NS、迁移、配置导入导出、性能标记）
internal/desktopui             MyGo Native UI（模型、主题、侧栏、记录表、线路树、对话框、配置 IO）
internal/core/config           配置结构
internal/core/dnsutil          权威 NS 检测与缓存
internal/core/network          共享连接池 HTTP 客户端与代理
internal/core/security         PIN 派生与 AES-GCM 加解密
internal/core/store            本地 JSON 存储与备份恢复
internal/core/assets           内嵌应用图标与 Linux 桌面集成（仅桌面版）
internal/provider              厂商元数据与各平台适配器
frontend/                      React + Vite + Kumo 界面（仅 Web/Docker）
```

## 数据与配置兼容

- 配置文件格式 `anyzone.json`（`StoreData`）与现有 Wails 版本一致，继续使用原 PIN 与账号加密凭据；旧版本导出的 `anyzone-backup.json` 可直接导入。
- 桌面端便携目录 `anyzone_data/anyzone.json` 与 Web 端 `ANYZONE_CONFIG_PATH` 行为保持不变；文件权限 0600，写入采用临时文件 + fsync + 重命名并保留 `.bak`。
- Web/Docker 与桌面端共享 `internal/service` 业务逻辑和 `internal/provider` 厂商适配器，但界面分别维护：桌面使用 `internal/desktopui`，Web 使用 `frontend/`，不要求两套 UI 组件代码同步。
