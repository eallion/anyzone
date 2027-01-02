---
name: anyzone-dev
description: AnyZone 项目开发规范与核心实现约束。修改本项目任何 Go 后端、厂商适配器、前端逻辑、提交或发布流程前必须加载。
---

# AnyZone 开发规范

适用于本仓库的所有代码修改、评审、提交与发布，包括 Go 业务服务、MyGo Native 桌面端、React Web/Docker 前端与发布流程。

## 硬性规则

- 禁止使用 emoji：回复、提交信息、界面文案、代码注释中都不使用 emoji。
- 不保留向后兼容：过时实现直接删除，不写迁移层或回退逻辑。
- 只在当前仓库目录工作；不连接 SSH；禁止 `git push`、`git rebase`、`git reset`，除非用户明确要求（推送仅在用户明确要求时执行）。
- 选择成熟、可维护的方案，但改动前先检查现有依赖与代码。
- 任何能力变更同步更新 `README.md`，不保留与实际实现不符的宣传。
- 死代码与重复常量：删除无调用方函数、只写不读的字段/缓存与恒真占位等待；共享常量只保留单一来源（如 `service.MaxConfigImportBytes`）；不要保留只有注释的根目录占位文件。

## 提交与发布

- 遵循全局 `conventional-commit` skill 与 Conventional Commits 规范，格式为 `type(scope): description`。
- 允许的 type：`feat`、`fix`、`docs`、`style`、`refactor`、`perf`、`test`、`build`、`ci`、`chore`、`revert`。
- `description` 使用祈使语气、小写开头、不加句号，例如 `fix(ui): correct record value column overflow`。
- 提交标题必须与实际改动一致，例如 Web UI 仍为 React 时不得写“web UI to MyGo”。合并 `main` 时保留其安全加固与 `test` job，去掉其中 Wails/WebKit 依赖，适配新测试对导出字段的引用后重跑全量验证。
- 破坏性变更使用 `!` 或在 footer 中标注 `BREAKING CHANGE:`；正文与 footer 按需添加，用于说明原因与影响。
- 提交信息不加 emoji；首行不超过 80 字符。
- Go 工具链最低 1.27.3；MyGo 库与 CLI 固定为 `v1.0.0-beta.20`，通过 `go.mod` 的 `tool github.com/egoist/mygo/cmd/mygo` 使用 `go tool mygo`，禁止无锁升级到 latest；升级前必须重新执行全部功能与性能回归。
- 版本号同时维护 `version.go` 的 `AppVersion` 与 `mygo.json` 的 `version`；发布构建通过 `MYGO_LDFLAGS="-X main.AppVersion=<版本>"` 与 `go tool mygo build -version <版本>` 同步版本号。
- 推送 `v*` 标签会触发 `.github/workflows/build-and-release.yml` 构建 Linux/Windows/macOS 产物并创建/更新 GitHub Release；只推分支不会触发。工作流必须使用 `go tool mygo`，不得改回 Wails 或未锁定版本。
- 提交前至少执行：`npm --prefix frontend run build`、`node --test frontend/src/api.test.mjs`、`go test -count=1 ./...`、`go test -tags server -count=1 ./...`、`go vet ./...`、`go vet -tags server ./...`、`go tool mygo vet`、`go tool mygo doctor`、`./scripts/check-server-build.sh`；改动 Native UI 时再执行 `MYGO_LDFLAGS="-X main.AppVersion=2.2.1" go tool mygo build -platform linux/amd64 -o build -version 2.2.1`（或对应平台）；涉及 Web/Docker 时执行 `scripts/verify-server-ui.mjs` 与 `docker build`。
- 修改 NS 归属规则时同步更新 `internal/core/dnsutil/ns_test.go`、`frontend/src/utils.js` 的 `NS_PLATFORM_LABELS`、`internal/desktopui/zone_tree.go` 与界面说明。
- Linux 本地构建使用 `MYGO_LDFLAGS="-X main.AppVersion=<版本>" go tool mygo build -platform linux/amd64 -o build -version <版本>`，产物位于 `build/linux-amd64/`（可执行文件 `anyzone`、desktop entry、deb/rpm/PKGBUILD/AppImage/tar.gz）。Linux 运行环境最低 GTK 4.6+，`mygo.json` 的 `linux.webview=false` 保证包不依赖 WebKitGTK；桌面端不需要 Node/Bun 或前端构建。
- `mygo.json` 的 `linux.maintainer` 使用真实维护者 `eallion <dev@eallion.com>`；MyGo `v1.0.0-beta.20` 的 deb Description 第二行由工具硬编码，不要声称可配置。Dockerfile 基础镜像或 Go 版本变化后，必须重新构建镜像并更新 README/计划中的镜像体积，不能沿用旧测量值。
- 桌面入口 `main.go` 使用 `//go:build !server` 并加载 MyGo Native UI；Web 入口 `main_server.go` 使用 `//go:build server`。server 构建必须 `CGO_ENABLED=0` 且不得引入 MyGo、GTK、Wails、`internal/desktopui` 或 `internal/core/assets`；`./scripts/check-server-build.sh` 同时验证双测试集、依赖隔离、静态链接与桌面端 MyGo 依赖。
- Web/Docker 前端无 Wails 分支，只通过 HTTP `/api/rpc` 通信，不保留恒真 `waitForBackend` 或 Wails 桥接占位等待；`frontend/src/api.js` 不得再出现 `window.go`、`window.runtime` 或 Wails 错误提示。`frontend/dist/` 已被 `.gitignore` 忽略，不纳入提交；临时测试文件统一放 `/tmp/opencode/` 并在提交前清理。

## 项目结构

```text
anyzone/
├── main.go                         桌面端 MyGo Native UI 入口（!server）：窗口、图标、主题与视图
├── main_server.go                  Web 入口（server）：环境变量、HTTP 超时与优雅关闭
├── app.go                          根包 App 别名、构造辅助与共享服务入口
├── version.go                      AppVersion 版本号（与 mygo.json 的 version 同步）
├── mygo.json                       MyGo 应用元数据、标识、图标与 Linux 打包配置
├── perf_test.go                    性能标记脱敏测试（实现位于 internal/service/perf.go）
├── server_session.go               Web 会话令牌、Cookie 与 CSRF/Origin 校验
├── server_rpc.go                   Web RPC 方法白名单与参数分发
├── server_http.go                  HTTP 路由、静态资源、会话标记注入、配置导入导出
├── server_http_test.go             HTTP 网关、CSRF、导入导出与远程重置策略测试
├── main_server_test.go             Web 环境配置与 HTTP 服务器参数测试
├── app_test.go                     根包服务层测试（PIN 重加密、配置备份、凭据掩码、构造初始化等）
├── Dockerfile / .dockerignore      轻量 Web 镜像（Go 1.27.3 构建阶段，Alpine、非 root、仅 ca-certificates）
├── scripts/
│   ├── check-server-build.sh       桌面/服务端测试、依赖隔离与静态二进制检查
│   ├── verify-server-ui.mjs        真服务端 + 系统 Chrome CDP 浏览器 E2E
│   └── measure-desktop.mjs         桌面冷启动/空闲进程树 CPU/RSS 测量脚本
├── docs/perf/README.md             测量口径、参考机与基线说明
├── docs/perf/RESULTS.md            基线/Native 实测结果与 10 倍目标结论
├── go.mod / go.sum                 Go 依赖与固定版本 MyGo tool
├── .github/workflows/build-and-release.yml  CI 三平台构建与 v* tag Release
├── README.md                       功能、构建、Docker 与目录说明
├── .agents/skills/                本项目 skills（anyzone-dev / anyzone-ui / anyzone-debug）
├── internal/
│   ├── service/                    共享业务服务层
│   │   ├── app.go                  PIN/会话、账号、域名、记录、设置、NS 批量检测、迁移、配置导入导出
│   │   └── perf.go                 PerfMark/MarkUIReady 脱敏 JSON 行输出
│   ├── desktopui/                  MyGo Native UI（仅桌面端）
│   │   ├── model.go                Signal 模型、异步请求序号、选择与筛选状态
│   │   ├── view.go                 主视图、Toast、快捷键与对话框挂载
│   │   ├── theme.go                浅色/暗色主题与共享样式
│   │   ├── pin.go / lifecycle.go   PIN、锁定、自动锁定与重置
│   │   ├── sidebar.go / zone_tree.go / icons.go  账号域名树、NS 状态与图标
│   │   ├── records.go / widgets.go / line_tree_select.go  虚拟表格、复制组件与线路树
│   │   ├── account_dialog.go / record_dialog.go / batch_edit_dialog.go
│   │   ├── settings_dialog.go / migrate_dialog.go / confirm_dialog.go
│   │   ├── config_io.go            原生配置导入导出对话框
│   │   └── testdata/               合成 .test 夹具（zones/5000 records/782 lines）
│   ├── core/
│   │   ├── config/config.go        Provider 常量、Account/Credentials/Settings 结构
│   │   ├── security/security.go    PIN 派生（Argon2id）与 AES-256-GCM 凭据加解密
│   │   ├── store/store.go          JSON 原子写入、fsync、.bak 恢复、配置导入导出
│   │   ├── store/backup_test.go    存储备份与导入回滚测试
│   │   ├── dnsutil/ns.go           公共 DNS 直连查询、缓存、厂商 NS 后缀匹配
│   │   ├── dnsutil/ns_test.go      NS 后缀边界与厂商识别测试
│   │   ├── network/client.go       共享 HTTP Transport、代理与超时配置
│   │   └── assets/icon.go          内嵌图标与 Linux 桌面资源（仅桌面版）
│   └── provider/
│       ├── interface.go            Record / LineInfo / Zone / DNSProvider 统一接口
│       ├── meta.go                 ProviderMeta 唯一事实来源（凭据类型、记录类型、接入模式、能力）
│       ├── meta_test.go            元数据完整性与双模式能力测试
│       ├── factory.go              按厂商创建适配器，仅允许 meta 中厂商
│       ├── migration.go            解析记录迁移计划（类型/TTL/线路/代理/备注/冲突）
│       ├── migration_test.go       迁移计划测试
│       ├── record_priority.go      MX/SRV 优先级与内容拆分/合并辅助
│       ├── cloudflare.go aliyun.go tencent.go dnspod.go huawei.go
│       ├── porkbun.go hetzner.go digitalocean.go godaddy.go powerdns.go
│       ├── volcengine.go baota.go vultr.go bunny.go desec.go
│       └── id_test.go line_test.go 厂商 ID 与线路树辅助测试
└── frontend/                       React Web/Docker 界面（仅 Web 端，不含 Wails 绑定）
    ├── index.html                  主题预加载与挂载点
    ├── package.json / package-lock.json  React 19 + Vite + Tailwind v4 + Cloudflare Kumo
    ├── vite.config.js              Vite 构建配置
    └── src/
        ├── main.jsx                根挂载、Toasty、剪贴板回退、Toast 悬停关闭
        ├── App.jsx                 应用状态入口：账号/域名/记录/筛选/批量/迁移/设置/锁定
        ├── api.js                  HTTP transport、配置下载上传与 401 会话回调
        ├── api.test.mjs            Node 内置测试：RPC、下载上传、会话失效回调
        ├── toast.js                Kumo toastManager 与 notify
        ├── utils.js                zoneKey/recordKey/providerLabel/NS 展示名
        ├── zoneTree.js             账号-域名树与有效 NS 状态计算
        ├── lineTree.js             线路树规范化/查找
        ├── styles.css              全局布局、Kumo token、侧栏、表格、Toast、迁移列表样式
        └── components/             Sidebar、RecordsPanel、各对话框、PinScreen、LineTreeSelect 等
```

## 双 UI 边界与 Native UI 约束

- 桌面端只使用 `internal/desktopui` 的 MyGo Native UI；Web/Docker 只使用 `frontend/` 的 React 界面。两者共享 `internal/service` 业务逻辑与 `internal/provider` 适配器，不共享界面组件，不把 Native UI 状态同步到 React，也不得把 React Web 构建塞回桌面端。
- MyGo 视图只运行一次：动态内容必须用 `ui.Show`、`ui.For`、`ui.Dynamic`、`s.Dynamic` 或 Signal 绑定；禁止在视图构建体中直接写普通 `if`/`for` 或读写 Signal 试图驱动更新。
- 异步加载使用 `ui.Context.Post` 回到主线程写 Signal，并用请求序号/generation 丢弃过期响应；切换域名、账号、NS 重测时旧响应不得覆盖新选择。丢弃过期 NS 检测结果时，若 `nsReq` 仍为当前请求必须复位 `nsRunning`，否则强制重测按钮会永久禁用。
- 虚拟表格与线路树使用 `ui.Table`/`ui.Tree` 的虚拟化能力；表格列宽明确后才启用 `VirtualColumns`；行级编辑/选择状态按 record key 保留，不用组件重建当状态重置。
- 记录表行点击不改变选择：不要给 `ui.Table` 绑定 `SelectMany`（会把行点击变成单选/替换集合）；选择只由首列复选框更新 `selectedKeys`，并保留按 record key 的行身份。
- 记录表类型列宽至少 80px、行高 44px，确保 CNAME 徽章完整显示且行距舒适；Web `.col-type` 同步 80px。
- MyGo 内置 `Button`/`PrimaryButton`/`Select`/`Switch`/`Checkbox`/`Radio` 默认不设 pointer 光标；统一使用 `actionButton`/`primaryButton`/`actionSelect`/`actionSwitch`/`actionCheckbox` 与 `interactiveCursorStyle`，菜单项、Select 选项与线路树行也要 pointer，禁用态 `CursorNotAllowed`；用 `ui.Tester.Hover` + `Cursor()` 回归。
- 侧栏窄屏断点必须与 React `styles.css` 的 `max-width: 1000px` 对齐：窗口宽度 `<=1000px` 使用 272px，否则 304px。
- 对话框使用 `ui.Dialog`/`ui.DialogFor`/`ui.AlertDialog`；配置导入导出使用 `mygo.Dialog.Open/Save` 原生文件对话框（`internal/desktopui/config_io.go`），取消时 no-op，导出文件权限 0600，导入继续复用共享校验与原子替换逻辑。
- 主题使用 `ui.Context.SetThemes`/`SetTheme` 与共享 `s.Of` 样式；不得在视图或高频渲染路径反复创建样式 bundle。
- 性能标记只允许 `process_start`、`ui_ready`、`domain_click`、`records_loaded`、`filter_change`、`table_painted`、`line_tree_open`，仅在 `ANYZONE_PERF=1` 时向标准输出写脱敏 JSON 行，不记录 PIN、凭据、域名或记录内容；标记必须在真实事件发生后写出，`table_painted` 不得在 `finishRecords` 数据落地时提前伪造，没有真实绘制回调时删除该写入。
- 性能验收必须用同一台参考机、同一夹具对比 Wails 基线与 Native 版，并记录 p50/p95、进程树 CPU/RSS；未实测不得宣称“10 倍提升”，未达标项在 `docs/perf/RESULTS.md` 如实写明原因与下一步热点。测试使用 `ui.Tester.Stats()` 校验虚拟化与重绘预算，禁止用降低正确性换通过；不得静默放宽预算门槛，若采用 Task 7 预算（`Made<=500`、`Shaped<=500`、`Frames<=3`）而 Task 5 原门槛（`Made<=50`、`Shaped<=100`）未达成，必须同时记录原门槛、实际门槛、实测值与原因。

## 厂商适配规则

- 禁止把未实现厂商映射到其他厂商的适配器（例如把 Vultr 映射到 DigitalOcean）。不支持就在元数据中删除并从 UI 移除。
- 新增厂商必须同时完成：`meta.go` 元数据（含 `supports_ns` / `supports_cname` 接入能力）、真实 API 适配器、`factory.go` 分支、支持记录类型、必要的分页与测试。
- 所有列表接口必须实现分页循环（域名与解析记录都不能只取第一页）。
- 凭据字段以 `ProviderMeta.CredKind` 驱动动态表单（Native `account_dialog.go` 与 Web `AccountDialog.jsx` 各自渲染）：`token`、`aksk`、`dnspod`、`porkbun`、`baota`、`server`。
- 解析类型筛选项 = 当前厂商支持类型 ∪ 当前记录实际返回类型，以兼容不同套餐（含 VIP）返回的额外类型（Native 与 Web 均遵循）。
- 解析线路能力以 `ProviderMeta.SupportsLines` 为准；界面线路列、线路筛选与记录表单线路字段都必须受该标志控制，后端不支持的厂商 `GetSupportLines` 返回 `nil`；线路筛选与表单使用树形可搜索组件（Native `LineTreeSelect`，Web `LineTreeSelect.jsx`）。
- 线路列表必须反映 API 返回的当前套餐权限与层级：阿里云 `DescribeSupportLines` 按 `FatherCode` 建树（`LineCode` 为提交值、`LineName` 为节点名、`LineDisplayName` 为完整名）；腾讯云优先 `DescribeRecordLineCategoryList`，按 `Useful=true` 过滤并按 `SubGroup` 建树（`LineName` 为提交值），失败时回退 `DescribeRecordLineList`；DNSPod 优先 `Record.Line.Category`（`useful/subgroup`），失败回退 `Record.Line`。`LineInfo` 通过 `children` 承载子树，禁止静态硬编码线路。
- 不自动隐藏 NS 未生效域名：移除 `auto_hide_mismatched_ns` 设置后，域名列表仅依据手动 `hidden_zones` 与筛选 Tabs 过滤，未生效域名保留并提示修改 NS。`Store.load` 检测到旧配置 `auto_hide_mismatched_ns=true` 且存在 `hidden_zones` 时清空一次隐藏列表，避免历史自动隐藏残留。
- 域名列表必须按各厂商 API 原始返回展示，禁止按公网 NS 归属跨厂商去重或隐藏：同一域名可在多个云厂商下同时出现；NS 不指向当前厂商时仍允许修改该厂商内部记录。是否显示“未生效”按厂商接入能力与接入方式判断：纯 NS 厂商（`supports_ns=true && supports_cname=false`）才因 NS 不匹配标记未生效；`supports_cname=true` 的厂商或 `access_type=CNAME` 的域名不因权威 NS 在其他厂商而标记未生效（如 NS 在 Cloudflare、CNAME 接入 EdgeOne/ESA 等）。
- 停用域名必须返回：腾讯云 DNSPod / EdgeOne 的域名列表同时拉取 `PAUSE` 分组并按 ID 去重，EdgeOne 解析 `Paused` 标记映射为 `disabled`；DNSPod 经典 API 补充 `pause` 分组；各厂商非正常状态映射到 `status`，界面展示状态徽章。
- 华为云 DNS 使用 AK/SK（Access Key ID + Secret Access Key）与 SDK-HMAC-SHA256 签名，Region 可选默认 `cn-south-1`，接口域名为 `dns.<region>.myhuaweicloud.com/v2`；`X-Sdk-Date` 参与签名，`Content-Type` 不参与 SignedHeaders。
- 火山引擎 DNS 使用 OpenAPI `ListZones`/`ListRecords`/`CreateRecord`/`UpdateRecord`/`DeleteRecord`/`ListLines`，版本 `2018-08-01`，区域 `cn-beijing`，签名 HMAC-SHA256；MX/SRV 优先级与记录值拆分/合并处理。
- 宝塔 DNS 使用 `https://dmp.bt.cn` 的 `/api/v1/dns/*` 接口，HMAC-SHA256 签名（Account ID + Access Key + Secret Key），域名类型 1/2 与 local_id 组合编码 zone ID，每日限额 2000 次。
- 域名列表账号副标题显示厂商名称与脱敏凭据标识（`ListAccounts` 解密后仅返回掩码 hint），同一厂商不同 Access Key/Token 的账号可直接区分；不得向界面层透出完整凭据。

## 安全与会话

- `checkUnlockedKey` 必须校验自动锁定过期时间；过期时清零并清空 `sessionKey`。
- `Lock` 必须清零密钥字节并重置 `lastActive`。
- 锁定处理必须清空账号、域名、记录、NS 缓存、搜索状态、已打开的对话框与敏感表单内容（Native `Model.Lock` 与 Web `handleLock` 均需覆盖）。
- `SaveSettings`、`TestAccountConnection` 等敏感操作必须要求已解锁。
- 隐藏域名只能通过 `ToggleHideZone` / `RestoreAllHiddenZones` 修改；`SaveSettings` 不得覆盖 `HiddenZones`。
- 测试已保存账号使用 `TestAccountByID`，不要把明文凭据拉到界面层再传回。
- 账号 ID 使用随机值，不使用时间戳；写入前校验厂商、名称、凭据 JSON。
- Web 模式沿用单用户会话语义：`HttpOnly` Cookie `anyzone_session`、Origin 与 Host 白名单校验、`X-AnyZone-Request: 1` 防 CSRF/DNS Rebinding，不开放 CORS；默认仅允许 `localhost`、`127.0.0.1`、`::1`，额外主机通过 `ANYZONE_ALLOWED_HOSTS` 逗号分隔配置，按主机名匹配、端口不限（配置与请求端口都会归一化去掉），文档不要写“可带端口”；`ANYZONE_SECURE_COOKIE=1` 时 Cookie 加 `Secure`。未登录 `ResetApp` 默认关闭，仅 `ANYZONE_ALLOW_PIN_RESET=1` 可开启。
- `server_http.go` 仅在内存中向 `index.html`（包括 `/` 与 `/index.html` 请求）的 `<head>` 注入 `<script>window.__ANYZONE_TRANSPORT__="http";</script>` 并设置 `Cache-Control: no-cache`，不得修改磁盘文件，也不得让桌面 Native UI 出现该标记。
- 未解锁或请求无有效会话 Cookie 时 `GetSettings` 必须清空 `proxy_url` 与 `hidden_zones`，且不得改动磁盘/内存中的原始配置；只有有效 Cookie 且应用已解锁时才返回完整设置，并补无 Cookie/伪造 Cookie 回归测试。

## 网络与 NS

- HTTP 客户端必须复用共享 Transport，开启 HTTP/2、连接池、空闲超时与响应头超时。
- 代理地址或协议非法时直接返回错误，禁止静默降级直连。
- NS 查询直接使用公共解析器并带缓存；失败缓存时间应短于成功缓存。
- NS 后缀匹配必须按域名标签边界（`ns == suffix || strings.HasSuffix(ns, "."+suffix)`），禁止裸 `strings.Contains`。
- 厂商识别使用有序列表，禁止遍历 map 导致结果不确定；阿里云 ESA 使用 `ialicdn.com`，阿里云 DNS 使用 `alidns.com/hichina.com/alibabadns.com/alicloud-dns.com`，EdgeOne 使用 `teodns.*`/`edgeone.*`/`qeodns.com`，火山引擎使用 `volces.com`，Vultr 使用 `vultr.com`，Bunny 使用 `bunny.net`，deSEC 使用 `desec.io`/`desec.org`，宝塔 DNS 使用 `baotadns.com`/`51dns.com`。
- 界面 NS 归属必须来自 `CheckZonesNSBatch` 对每个账号域名条目的真实权威 NS 查询结果，禁止用列表接口返回的 `ns_status`/`detected_provider` 预填缓存或跳过检测；ESA/EdgeOne 的 CNAME 接入域名同样需要查询真实权威 NS，再按检测结果归属到实际 DNS 厂商。
- 查询失败时 `IsMatched=false`、状态 `query_failed`，前端单独显示“检测失败”。
- Web `zoneTree.js` 与 Native `zone_tree.go` 不按 NS 检测结果重新归属或去重；NS 检测结果与厂商能力、`zone.access_type` 共同计算有效状态，只有纯 NS 厂商的 NS 不匹配才显示“未生效”，支持 CNAME 的厂商/域名保留真实权威 NS 信息但不误报未生效。
- 批量记录接口：`BatchUpdateRecords` / `BatchDeleteRecords` 并发上限 5，返回与入参顺序一致的单条错误数组（空字符串表示成功）；单条失败不影响其他记录，界面按成功/失败数量提示。代理状态仅作用于 A/AAAA/CNAME，优先级仅作用于 MX/SRV。
- 解析记录迁移：`PreviewRecordMigration` 只读源与目标记录并生成迁移计划，`ExecuteRecordMigration` 仅调用目标厂商 `CreateRecord`，并发上限 5；不得修改 NS、不得删除源记录。仅支持同域名迁移；按目标 `ProviderMeta.RecordTypes` 判断类型支持，映射 TTL（Cloudflare 自动 TTL 与其他厂商 600 秒互转）、线路（按目标 `GetSupportLines` 匹配，失败回落默认线路并提示）、Proxied（目标不支持时关闭）、备注（目标不支持时忽略）；根域名 NS 与 SOA 不迁移；CNAME 与同主机其他类型冲突必须阻断；相同记录跳过，默认允许追加同主机记录，也可选择跳过目标已有同名同类型记录。
- 配置导入导出：核心逻辑为 `internal/service` 的 `ExportConfigJSON` / `ImportConfigJSON`；桌面 Native UI 经 `internal/desktopui/config_io.go` 使用 MyGo 原生文件对话框，Web 版经 `/api/config/export` 与 `/api/config/import` 浏览器下载/上传。导出内容包含设置与加密账号凭据（不包含明文）；导入前校验账号 ID 唯一、厂商受支持、加密凭据非空、PIN 字段完整，`Store.ReplaceData` 原子替换失败回滚，导入成功后锁定应用并清除会话，界面返回解锁/初始化界面。
- 侧栏账号节点点击与箭头按钮均切换展开/收起；点击节点时仅在其从收起变为展开的瞬间选中该账号，收起时不改变当前选中域名；点击无域名的账号必须将选中域名清空（Native `sidebar.go` 与 Web `Sidebar.jsx` 一致）。

## 存储

- 写入流程：写临时文件、`fsync`、关闭、重命名；覆盖前保留 `.bak` 备份。
- 读取失败时尝试从 `.bak` 恢复；加载时基于 `DefaultSettings()` 合并缺省字段。
- 写操作失败必须回滚内存状态；`GetSettings` 返回 `HiddenZones` 深拷贝；`ExportJSON` / `ParseStoreData` / `ReplaceData` 用于配置导入导出。

## 界面状态与错误处理

- 域名与记录加载使用请求序号（Web `zonesReq` / `recordsReq`，Native generation 计数），过期响应直接丢弃。
- 所有异步提交按钮使用 `withBusy` 防止重复提交。
- Web 端动态 HTML 必须经过 `esc()` 转义文本与属性，禁止未转义拼接；Native 端直接使用文本元素，禁止拼接不可信标记。
- 使用自定义确认对话框，不使用原生 `confirm()`。
- 批量修改与删除由 `BatchEditDialog.jsx` 和 `RecordsPanel.jsx` 驱动，全选仅作用于当前搜索/类型/线路筛选结果；配置备份的导入导出由 `SettingsDialog.jsx` 的“配置备份”分组触发。
- 搜索输入需要防抖；筛选项与记录渲染统一走状态函数。
- 修改 Web 前端后必须执行 `npm --prefix frontend run build` 与 `node --test frontend/src/api.test.mjs`，并用 `BASE_URL=... DOWNLOAD_DIR=... node scripts/verify-server-ui.mjs` 对真实服务端验证 1200×800 与 960×640 无横向滚动、无运行时报错、核心交互、配置导入导出与 401 会话失效回跳；Docker 重启后以 `INITIAL_MODE=unlock` 复跑验证 PIN 与配置持久化。
- 修改 Native UI 后执行 `go test -count=1 ./internal/desktopui`（含 `ui.Tester` 虚拟时钟与 `Stats` 工作预算）、`go test -race -count=1 ./...` 与 `go tool mygo vet`；需要真实窗口验证时用 `xvfb-run` 或参考桌面机，不得用无头 Chrome mock `window.go` 代替 Native UI 测试。
- Web 前端只保留 HTTP 传输；桌面 Native UI 与 Web 界面分别维护，但功能、文案语义与验收清单必须一致。
