---
name: anyzone-dev
description: AnyZone 项目开发规范与核心实现约束。修改本项目任何 Go 后端、厂商适配器、前端逻辑、提交或发布流程前必须加载。
---

# AnyZone 开发规范

适用于本仓库的所有代码修改、评审、提交与发布。

## 硬性规则

- 禁止使用 emoji：回复、提交信息、界面文案、代码注释中都不使用 emoji。
- 不保留向后兼容：过时实现直接删除，不写迁移层或回退逻辑。
- 只在当前仓库目录工作；不连接 SSH；禁止 `git push`、`git rebase`、`git reset`，除非用户明确要求（推送仅在用户明确要求时执行）。
- 选择成熟、可维护的方案，但改动前先检查现有依赖与代码。
- 任何能力变更同步更新 `README.md`，不保留与实际实现不符的宣传。

## 提交与发布

- 遵循全局 `conventional-commit` skill 与 Conventional Commits 规范，格式为 `type(scope): description`。
- 允许的 type：`feat`、`fix`、`docs`、`style`、`refactor`、`perf`、`test`、`build`、`ci`、`chore`、`revert`。
- `description` 使用祈使语气、小写开头、不加句号，例如 `fix(ui): correct record value column overflow`。
- 破坏性变更使用 `!` 或在 footer 中标注 `BREAKING CHANGE:`；正文与 footer 按需添加，用于说明原因与影响。
- 提交信息不加 emoji；首行不超过 80 字符。
- 版本号同时维护 `main.go` 的 `AppVersion` 与 `wails.json` 的 `productVersion`。
- 推送 `v*` 标签会触发 `.github/workflows/build-and-release.yml` 构建 Linux/Windows/macOS 产物并创建/更新 GitHub Release；只推分支不会触发。
- 提交前至少执行：`npm --prefix frontend run build`、`go test ./...`、`go vet ./...`。
- 修改 NS 归属规则时同步更新 `internal/core/dnsutil/ns_test.go`、`frontend/src/utils.js` 的 `NS_PLATFORM_LABELS` 与界面说明。
- Linux 本地构建使用 `wails build -skipbindings -s -tags webkit2_41 -ldflags "-X main.AppVersion=<版本>" -o anyzone`（Wails CLI v2.16.0），产物为 `build/bin/anyzone`；构建后删除 Wails 生成的 `frontend/package.json.md5`。GitHub Actions 已固定 Wails v2.16.0、Node 22 并显式执行 `npm ci` / `npm run build`。
- 无头 Chrome 验证用临时 mock 文件统一放在 `/tmp/opencode/`，提交前清理仓库内临时测试文件；`frontend/dist/` 已被 `.gitignore` 忽略，不纳入提交。

## 项目结构

```text
anyzone/
├── main.go                         Wails 入口、窗口配置与 App 绑定
├── app.go                          Wails 服务层：PIN/会话、账号、域名、记录、设置、NS 批量检测、迁移、配置导入导出
├── app_test.go                     服务层测试（PIN 重加密、配置备份、凭据掩码、自动锁定等）
├── wails.json                      应用元数据与 productVersion
├── go.mod / go.sum                 Go 依赖
├── nfpm.yaml                       Linux deb/rpm 打包配置
├── .github/workflows/build-and-release.yml  CI 构建与 v* tag Release
├── README.md                       功能、构建与目录说明
├── .agents/skills/               本项目 skills（anyzone-dev / anyzone-ui / anyzone-debug）
├── internal/
│   ├── core/
│   │   ├── config/config.go        Provider 常量、Account/Credentials/Settings 结构
│   │   ├── security/security.go    PIN 派生（Argon2id）与 AES-256-GCM 凭据加解密
│   │   ├── store/store.go          JSON 原子写入、fsync、.bak 恢复、配置导入导出
│   │   ├── store/backup_test.go    存储备份与导入回滚测试
│   │   ├── dnsutil/ns.go           公共 DNS 直连查询、缓存、厂商 NS 后缀匹配
│   │   ├── dnsutil/ns_test.go      NS 后缀边界与厂商识别测试
│   │   ├── network/client.go       共享 HTTP Transport、代理与超时配置
│   │   └── assets/icon.go          内嵌图标与桌面资源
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
└── frontend/
    ├── index.html                  主题预加载与挂载点
    ├── package.json / package-lock.json  React 19 + Vite + Tailwind v4 + Cloudflare Kumo
    ├── vite.config.js              Vite 构建配置（base ./ 适配 Wails）
    ├── src/
    │   ├── main.jsx                根挂载、Toasty、剪贴板回退、Toast 悬停关闭
    │   ├── App.jsx                 应用状态入口：账号/域名/记录/筛选/批量/迁移/设置/锁定
    │   ├── api.js                  Wails 后端调用适配层
    │   ├── toast.js                Kumo toastManager 与 notify
    │   ├── utils.js                zoneKey/recordKey/providerLabel/NS 展示名
    │   ├── zoneTree.js             账号-域名树与有效 NS 状态计算
    │   ├── lineTree.js             线路树规范化/查找
    │   ├── styles.css              全局布局、Kumo token、侧栏、表格、Toast、迁移列表样式
    │   ├── components/
    │   │   ├── Sidebar.jsx         账号树、筛选 Tabs 计数、域名列表、状态徽章
    │   │   ├── RecordsPanel.jsx    记录工具栏、表格、批量选择、迁移入口
    │   │   ├── RecordDialog.jsx    记录新增/编辑
    │   │   ├── BatchEditDialog.jsx 批量修改
    │   │   ├── MigrateRecordsDialog.jsx 记录迁移预览/执行/结果
    │   │   ├── AccountDialog.jsx   账号增改与按 cred_kind 动态凭据表单
    │   │   ├── SettingsDialog.jsx  设置、PIN 修改、配置备份、代理
    │   │   ├── PinScreen.jsx       解锁/初始化/重置
    │   │   ├── ConfirmDialog.jsx   应用内确认
    │   │   ├── LineTreeSelect.jsx  树形可搜索线路下拉
    │   │   └── ProviderLogo.jsx    官方厂商图标映射
    │   └── assets/providers/       各厂商官方图标
    └── wailsjs/                    生成的 Wails JS/TS 绑定与模型
```

## 厂商适配规则

- 禁止把未实现厂商映射到其他厂商的适配器（例如把 Vultr 映射到 DigitalOcean）。不支持就在元数据中删除并从 UI 移除。
- 新增厂商必须同时完成：`meta.go` 元数据（含 `supports_ns` / `supports_cname` 接入能力）、真实 API 适配器、`factory.go` 分支、支持记录类型、必要的分页与测试。
- 所有列表接口必须实现分页循环（域名与解析记录都不能只取第一页）。
- 凭据字段以 `ProviderMeta.CredKind` 驱动前端动态表单：`token`、`aksk`、`dnspod`、`porkbun`、`baota`、`server`。
- 解析类型筛选项 = 当前厂商支持类型 ∪ 当前记录实际返回类型，以兼容不同套餐（含 VIP）返回的额外类型。
- 解析线路能力以 `ProviderMeta.SupportsLines` 为准；前端线路列、线路筛选与记录表单线路字段都必须受该标志控制，后端不支持的厂商 `GetSupportLines` 返回 `nil`；线路筛选与表单使用树形可搜索 `LineTreeSelect`。
- 线路列表必须反映 API 返回的当前套餐权限与层级：阿里云 `DescribeSupportLines` 按 `FatherCode` 建树（`LineCode` 为提交值、`LineName` 为节点名、`LineDisplayName` 为完整名）；腾讯云优先 `DescribeRecordLineCategoryList`，按 `Useful=true` 过滤并按 `SubGroup` 建树（`LineName` 为提交值），失败时回退 `DescribeRecordLineList`；DNSPod 优先 `Record.Line.Category`（`useful/subgroup`），失败回退 `Record.Line`。`LineInfo` 通过 `children` 承载子树，禁止静态硬编码线路。
- 不自动隐藏 NS 未生效域名：移除 `auto_hide_mismatched_ns` 设置后，域名列表仅依据手动 `hidden_zones` 与筛选 Tabs 过滤，未生效域名保留并提示修改 NS。`Store.load` 检测到旧配置 `auto_hide_mismatched_ns=true` 且存在 `hidden_zones` 时清空一次隐藏列表，避免历史自动隐藏残留。
- 域名列表必须按各厂商 API 原始返回展示，禁止按公网 NS 归属跨厂商去重或隐藏：同一域名可在多个云厂商下同时出现；NS 不指向当前厂商时仍允许修改该厂商内部记录。是否显示“未生效”按厂商接入能力与接入方式判断：纯 NS 厂商（`supports_ns=true && supports_cname=false`）才因 NS 不匹配标记未生效；`supports_cname=true` 的厂商或 `access_type=CNAME` 的域名不因权威 NS 在其他厂商而标记未生效（如 NS 在 Cloudflare、CNAME 接入 EdgeOne/ESA 等）。
- 停用域名必须返回：腾讯云 DNSPod / EdgeOne 的域名列表同时拉取 `PAUSE` 分组并按 ID 去重，EdgeOne 解析 `Paused` 标记映射为 `disabled`；DNSPod 经典 API 补充 `pause` 分组；各厂商非正常状态映射到 `status`，前端展示状态徽章。
- 华为云 DNS 使用 AK/SK（Access Key ID + Secret Access Key）与 SDK-HMAC-SHA256 签名，Region 可选默认 `cn-south-1`，接口域名为 `dns.<region>.myhuaweicloud.com/v2`；`X-Sdk-Date` 参与签名，`Content-Type` 不参与 SignedHeaders。
- 火山引擎 DNS 使用 OpenAPI `ListZones`/`ListRecords`/`CreateRecord`/`UpdateRecord`/`DeleteRecord`/`ListLines`，版本 `2018-08-01`，区域 `cn-beijing`，签名 HMAC-SHA256；MX/SRV 优先级与记录值拆分/合并处理。
- 宝塔 DNS 使用 `https://dmp.bt.cn` 的 `/api/v1/dns/*` 接口，HMAC-SHA256 签名（Account ID + Access Key + Secret Key），域名类型 1/2 与 local_id 组合编码 zone ID，每日限额 2000 次。
- 域名列表账号副标题显示厂商名称与脱敏凭据标识（`ListAccounts` 解密后仅返回掩码 hint），同一厂商不同 Access Key/Token 的账号可直接区分；不得向前端透出完整凭据。

## 安全与会话

- `checkUnlockedKey` 必须校验自动锁定过期时间；过期时清零并清空 `sessionKey`。
- `Lock` 必须清零密钥字节并重置 `lastActive`。
- 前端 `handleLock` 必须清空账号、域名、记录、NS 缓存、搜索状态、已打开的对话框与敏感表单内容。
- `SaveSettings`、`TestAccountConnection` 等敏感操作必须要求已解锁。
- 隐藏域名只能通过 `ToggleHideZone` / `RestoreAllHiddenZones` 修改；`SaveSettings` 不得覆盖 `HiddenZones`。
- 测试已保存账号使用 `TestAccountByID`，不要把明文凭据拉到前端再传回。
- 账号 ID 使用随机值，不使用时间戳；写入前校验厂商、名称、凭据 JSON。

## 网络与 NS

- HTTP 客户端必须复用共享 Transport，开启 HTTP/2、连接池、空闲超时与响应头超时。
- 代理地址或协议非法时直接返回错误，禁止静默降级直连。
- NS 查询直接使用公共解析器并带缓存；失败缓存时间应短于成功缓存。
- NS 后缀匹配必须按域名标签边界（`ns == suffix || strings.HasSuffix(ns, "."+suffix)`），禁止裸 `strings.Contains`。
- 厂商识别使用有序列表，禁止遍历 map 导致结果不确定；阿里云 ESA 使用 `ialicdn.com`，阿里云 DNS 使用 `alidns.com/hichina.com/alibabadns.com/alicloud-dns.com`，EdgeOne 使用 `teodns.*`/`edgeone.*`/`qeodns.com`，火山引擎使用 `volces.com`，Vultr 使用 `vultr.com`，Bunny 使用 `bunny.net`，deSEC 使用 `desec.io`/`desec.org`，宝塔 DNS 使用 `baotadns.com`/`51dns.com`。
- 前端 NS 归属必须来自 `CheckZonesNSBatch` 对每个账号域名条目的真实权威 NS 查询结果，禁止用列表接口返回的 `ns_status`/`detected_provider` 预填缓存或跳过检测；ESA/EdgeOne 的 CNAME 接入域名同样需要查询真实权威 NS，再按检测结果归属到实际 DNS 厂商。
- 查询失败时 `IsMatched=false`、状态 `query_failed`，前端单独显示“检测失败”。
- 前端 `zoneTree.js` 不按 NS 检测结果重新归属或去重；NS 检测结果与厂商能力、`zone.access_type` 共同计算有效状态，只有纯 NS 厂商的 NS 不匹配才显示“未生效”，支持 CNAME 的厂商/域名保留真实权威 NS 信息但不误报未生效。
- 批量记录接口：`BatchUpdateRecords` / `BatchDeleteRecords` 并发上限 5，返回与入参顺序一致的单条错误数组（空字符串表示成功）；单条失败不影响其他记录，前端按成功/失败数量提示。代理状态仅作用于 A/AAAA/CNAME，优先级仅作用于 MX/SRV。
- 解析记录迁移：`PreviewRecordMigration` 只读源与目标记录并生成迁移计划，`ExecuteRecordMigration` 仅调用目标厂商 `CreateRecord`，并发上限 5；不得修改 NS、不得删除源记录。仅支持同域名迁移；按目标 `ProviderMeta.RecordTypes` 判断类型支持，映射 TTL（Cloudflare 自动 TTL 与其他厂商 600 秒互转）、线路（按目标 `GetSupportLines` 匹配，失败回落默认线路并提示）、Proxied（目标不支持时关闭）、备注（目标不支持时忽略）；根域名 NS 与 SOA 不迁移；CNAME 与同主机其他类型冲突必须阻断；相同记录跳过，默认允许追加同主机记录，也可选择跳过目标已有同名同类型记录。
- 配置导入导出：`ExportConfig` / `ImportConfig` 使用 Wails 原生文件对话框；导出内容包含设置与加密账号凭据（不包含明文）；导入前校验账号 ID 唯一、厂商受支持、加密凭据非空、PIN 字段完整，`Store.ReplaceData` 原子替换失败回滚，导入成功后调用 `Lock` 并返回解锁/初始化界面。
- 侧栏账号节点点击与箭头按钮均切换展开/收起；点击节点时仅在其从收起变为展开的瞬间选中该账号，收起时不改变当前选中域名；点击无域名的账号必须将选中域名清空。

## 存储

- 写入流程：写临时文件、`fsync`、关闭、重命名；覆盖前保留 `.bak` 备份。
- 读取失败时尝试从 `.bak` 恢复；加载时基于 `DefaultSettings()` 合并缺省字段。
- 写操作失败必须回滚内存状态；`GetSettings` 返回 `HiddenZones` 深拷贝；`ExportJSON` / `ParseStoreData` / `ReplaceData` 用于配置导入导出。

## 前端状态与错误处理

- 域名与记录加载使用请求序号（`zonesReq` / `recordsReq`），过期响应直接丢弃。
- 所有异步提交按钮使用 `withBusy` 防止重复提交。
- 动态 HTML 必须经过 `esc()` 转义文本与属性，禁止未转义拼接。
- 使用自定义确认对话框，不使用原生 `confirm()`。
- 批量修改与删除由 `BatchEditDialog.jsx` 和 `RecordsPanel.jsx` 驱动，全选仅作用于当前搜索/类型/线路筛选结果；配置备份的导入导出由 `SettingsDialog.jsx` 的“配置备份”分组触发。
- 搜索输入需要防抖；筛选项与记录渲染统一走状态函数。
- 修改前端后必须执行 `npm --prefix frontend run build`，并用无头 Chrome 注入 mock `window.go` 验证 1200×800 与 960×640 下无横向滚动、无运行时报错与核心交互。
