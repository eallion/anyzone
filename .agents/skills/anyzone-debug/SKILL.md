---
name: anyzone-debug
description: AnyZone 项目常见 bug 定位、根因分析与修复技巧。修复本项目 Native UI、Web 前端、后端、厂商适配器、NS 状态、迁移、样式或性能问题时加载。
---

# AnyZone Bug 修复技巧

适用于定位和修复 AnyZone 的 MyGo Native 桌面端、React Web/Docker 界面、状态同步、NS 检测、厂商适配、迁移与性能问题。

## 通用排查流程

1. 先复现并确认现象：记录输入、点击路径、期望结果与实际结果。
2. 先读相关代码的数据流：事件/API -> 状态更新 -> 派生数据（`zoneTree` / `filteredRecords` / counts）-> 渲染。
3. 找根因，不只修表象：优先检查样式覆盖、状态未重置、异步过期响应、派生计算与厂商 API 字段差异。
4. 最小改动修复，避免顺手扩大范围；但通用规则应落在元数据/派生层，不开厂商硬编码分支。
5. 验证：`go test -count=1 ./...`、`go test -tags server -count=1 ./...`、`go vet ./...`、`go vet -tags server ./...`、`go test -race -count=1 ./...`、`go test -tags server -race -count=1 ./...`、`go tool mygo vet`、`go tool mygo doctor`、`./scripts/check-server-build.sh`；Native UI 改动执行 `go test -count=1 ./internal/desktopui` 与 `MYGO_LDFLAGS="-X main.AppVersion=2.2.1" go tool mygo build -platform linux/amd64 -o build -version 2.2.1`；Web 改动执行 `npm --prefix frontend run build`、`node --test frontend/src/api.test.mjs`，再用 `scripts/verify-server-ui.mjs` 对真服务端验证。
6. 禁止用生产环境做写入测试；需要真实配置时只读查看副本，DNS 记录/NS 变更必须留给用户在注册商或厂商控制台操作；所有测试使用合成 `.test` 域名、临时目录或隔离容器。

## 已修复缺陷防复发清单

以下为 MyGo Native 重构审查中已修复的缺陷，修改相关模块时先对照：

- D1 表格行点击破坏多选：`ui.Table(...).SelectMany(set)` 会把行点击绑定为单选/替换选择，而 React 基线行点击不改变选择。记录表只由首列复选框更新 `selectedKeys`，不要绑定 `SelectMany`。回归测试用 `ui.Tester` 勾选 5 行后点击另一行主机文本，断言选中集合仍为 5 且目标未选中。
- D2 NS 重测按钮永久禁用：强制 NS 检测进行中刷新域名列表，旧批次 `reqID` 过期但 `nsReq` 仍当前；`finishNS` 丢弃过期结果时未复位 `nsRunning`。修复为仅在 `nsReq` 仍当前时复位 `nsRunning`。回归测试用阻塞的 NS 检测函数配合 `ui.Tester` 点击重测、刷新、放行，断言按钮从 disabled 恢复并可再次触发。
- C1 `GetSettings` 泄露敏感设置：只判断 `app.IsUnlocked()` 会让无 Cookie 或伪造 Cookie 的请求在解锁后拿到 `proxy_url`/`hidden_zones`。Web 端必须同时校验请求 Cookie 对应有效会话令牌且应用已解锁；否则返回脱敏值且不改存储。回归测试用无 jar 的独立 `http.Client` 覆盖无 Cookie 与伪造 Cookie。
- C2 Host 白名单端口语义：`ANYZONE_ALLOWED_HOSTS` 按主机名匹配、端口不限，配置与请求端口都会经 `normalizeHost` 去掉。文档不得写“可带端口”；测试用配置端口 8443 与请求端口 9999 验证。
- P1 表格预算被静默放宽：Task 5 原门槛是 `Made<=50`、`Shaped<=100`、`Frames<=3`，实际采用 Task 7 门槛 `Made<=500`、`Shaped<=500`、`Frames<=3`。不得只改测试；必须在 `docs/perf/RESULTS.md` 同时披露原门槛、实际门槛、实测值、原因与取舍。
- P6 侧栏断点不一致：Native `sidebarWidthFor` 必须与 React `styles.css` 的 `max-width: 1000px` 对齐，`<=1000px` 用 272px，否则 304px；不要写成 1100。
- P7 虚假 `table_painted` 标记：不得在 `finishRecords` 数据落地时提前写出；没有真实绘制回调时删除该写入，不要伪造性能数据。
- Q1-Q3 死代码与元数据：删除只写不读的 `rowsByKey`/`TableKey`/缓存、无调用方的异步配置方法和恒真 `waitForBackend`；导入大小常量复用 `service.MaxConfigImportBytes`；`mygo.json` maintainer 使用真实 `eallion <dev@eallion.com>`。MyGo `v1.0.0-beta.20` 的 deb Description 第二行硬编码，不要声称可配置。
- P2 合并与 CI 回归：合并 `main` 保留其安全加固与 `test` job，移除 Wails/WebKit 依赖，适配新测试对导出字段的引用，并重跑全量测试、race、MyGo 检查与 Web E2E。
- 记录表 CNAME 裁剪与行距过密：类型列 62px 时内容区放不下 CNAME 徽章；Native 类型列改为 80px、行高 44px，Web `.col-type` 同步 80px。回归测试检查列宽 >=80 与相邻行 Y 间距 >=40。
- 原生控件光标缺失：MyGo 内置 `Button`/`PrimaryButton`/`Select`/`Switch`/`Checkbox`/`Radio` 默认箭头光标，Select 选项、菜单项与线路树行也需显式 pointer；使用统一 wrapper 与 `interactiveCursorStyle`，禁用态 not-allowed，并用 `tt.Hover` + `tt.Cursor()` 覆盖。
- Docker 镜像体积：Dockerfile 基础镜像或 Go 版本变化后必须重新构建并测量，不能沿用旧 README/计划数值。

## Web HTTP 会话排查

- Web 前端只走 HTTP `/api/rpc/<Method>` 并带 `X-AnyZone-Request: 1`；`frontend/src/api.js` 不得再出现 `window.go`、`window.runtime`、等待 Wails 后端的提示或恒真 `waitForBackend` 占位。若浏览器仍等待桥接，检查 `frontend/dist` 是否为最新构建、服务端是否对 `/` 与 `/index.html` 注入 `window.__ANYZONE_TRANSPORT__`（仅 Web 诊断标记，带 `Cache-Control: no-cache`）以及 `api.js` 是否已无 Wails 分支。
- 桌面端使用 MyGo Native UI，不加载 React/WebView，不产生 `window.go` 调用，也不得出现 `window.__ANYZONE_TRANSPORT__`；排查桌面问题不要从浏览器 mock 入手，应检查 `internal/desktopui` 与 `internal/service`。
- 401 会话失效：受保护 RPC 与配置导出/导入返回 401 时，`api.js` 触发 `setSessionExpiredHandler` 回调，`App.jsx` 调用 `handleLock(true)` 回到解锁页；`VerifyPin`、`SetupPin`、`Lock` 不触发该回调，避免误清 PIN 页面状态或重复锁定。排查时确认页面没有只弹错误 toast 而继续停留在已登录面板。
- 配置导入后 Cookie 被清除并回到解锁页是预期行为：导入替换了配置与 PIN 校验材料，必须使用导入配置对应的 PIN 解锁；不要尝试复用旧会话。
- 忘记 PIN 重置在 Web 未登录状态下默认返回拒绝；只有服务端显式设置 `ANYZONE_ALLOW_PIN_RESET=1` 才允许远程重置。
- 所有请求（含 `/healthz` 与静态资源）都会校验 Host 白名单，默认仅 `localhost`、`127.0.0.1`、`::1`；`ANYZONE_ALLOWED_HOSTS`（逗号分隔）按主机名匹配、端口不限，配置与请求端口都会被归一化去掉。通过域名、局域网 IP 或反向代理访问返回 `403` 时，设置该变量并确保反向代理保留原始 Host。Origin 存在时其 Host 仍必须等于请求 Host。
- 未解锁或请求 Cookie 无有效会话令牌时 `GetSettings` 返回的 `proxy_url` 为空、`hidden_zones` 为空数组，且不修改存储；只有有效 Cookie 且应用已解锁时才返回完整设置，排查时不要误判为配置丢失。
- 浏览器端文件导入通过动态挂载的隐藏 `<input type="file">`，`change`/`cancel` 后必须移除节点；导出通过临时 `Blob` URL 与 `<a download>` 触发，`setTimeout` 后 revoke。排错时检查节点是否清理、上传是否带 `X-AnyZone-Request` 且没有手写 `Content-Type`。

## Docker 与轻量 Web 服务端排查

- 卷权限：容器以 `65532:65532` 运行，`/data` 目录权限 `0700`、配置 `0600`；宿主机绑定目录或旧卷属主不匹配会导致启动或写入失败，修正属主为 `65532:65532` 并保持目录 `700`、文件 `600`，不要改为 root 运行。
- 镜像体积或依赖异常：确认构建阶段为 `golang:1.27.3-alpine`，最终阶段是 `alpine:3.22` 且只安装 `ca-certificates`，不包含 Node、Go 工具链、MyGo、Wails 或 GTK；服务端二进制必须是静态链接（`readelf -l` 无 `INTERP`、`readelf -d` 无 `NEEDED`、`file` 显示 statically linked）。Dockerfile 基础镜像或 Go 版本变化后必须重新构建并测量镜像体积，更新 README/计划中的记录，不能沿用旧值。
- 镜像误链接 MyGo、Wails、桌面 UI 或 assets：用 `go list -tags server -deps -f '{{if not .Standard}}{{.ImportPath}}{{end}}' . | grep -E 'egoist/mygo|wails|internal/desktopui|internal/core/assets'` 检查应为空，并运行 `./scripts/check-server-build.sh` 验证双测试集、依赖隔离与桌面端 MyGo 依赖。
- 关闭与健康检查：`/healthz` 返回 `{"status":"ok"}`；`docker stop` 应触发 `SIGTERM` 并在 15 秒内优雅退出。健康检查使用 BusyBox `wget` 探测 `127.0.0.1:${ANYZONE_ADDR##*:}`，不需要额外安装 curl；自定义 `ANYZONE_ADDR` 端口时无需改 Dockerfile。
- 端口与数据卷：排查时使用明确的临时容器名、独立端口和数据卷，测试后删除该容器与卷；不要对正式数据卷执行 `docker compose down -v` 或通配符清理。

## MyGo Native UI 排查

- 视图只运行一次：Signal 更新必须通过 `ui.Show`、`ui.For`、`ui.Dynamic`、`s.Dynamic` 或绑定；在 `View()` 里写普通 `if`/`for` 读 Signal 不会随状态刷新。排查“点击后界面不变”先检查是否把动态分支写成了普通 Go 条件；用 `ui.Tester` 的 `Untracked()`/`OwnedWrites()` 检查视图构建期间是否误读/误写 Signal。
- 异步与过期响应：域名、记录、NS、迁移预览等异步结果必须用 generation/请求序号校验，并在 `ui.Context.Post` 回主线程写 Signal；切换域名或账号后旧响应不得覆盖新状态。丢弃过期 NS 检测结果时若 `nsReq` 仍为当前请求必须复位 `nsRunning`，否则强制重测按钮会永久禁用。测试用带延迟的 `fixtureProvider` 与虚拟时钟验证取消/过期丢弃，不用真实网络或 sleep 轮询。
- 虚拟表格行状态串行：表格行编辑/选择状态按 record key 绑定，切换域名/筛选后清理 `selectedKeys` 与行级状态；不要用整表重建当状态重置。行点击不改变选择，不要给 `ui.Table` 绑定 `SelectMany`；选择仅由首列复选框驱动。检查列宽是否全部明确（`VirtualColumns` 需要每列 Width）；`ui.Tester.Stats()` 的 `Made`、`Shaped`、`Frames` 应满足 `records_test.go`/`benchmark_test.go` 预算，主题切换 `Made` 增量应为 0。
- 线路树搜索与展开：`line_tree_select.go` 使用虚拟化 Tree 与搜索过滤，搜索子线路必须保留祖先路径、展开匹配分支、只创建可见行；782 节点夹具下 `Made` 不得超过总数一半。Escape 关闭并把焦点还给触发器，空选项区分“全部线路”和“保持不变”。
- 主题与重绘：主题使用 `ui.Context.SetThemes`/`SetTheme` 与包级共享样式 bundle；视图不得在每次渲染创建新样式或启动持续轮询。稳定窗口用 `tt.Advance(time.Second)` 后应 `Animating()==false` 且 `FrameRequested()==false`。
- 原生对话框与配置 IO：对话框用 `ui.Dialog`/`ui.DialogFor`/`ui.AlertDialog`，危险操作按钮不得作为默认焦点；`config_io.go` 使用 `mygo.Dialog.Open/Save`，取消时 no-op，导出文件权限 0600，导入复用 `ImportConfigJSON` 校验/原子替换，成功后锁定并回到 PIN 页。测试注入 `configSaveDialog`/`configOpenDialog`，禁止弹真实系统对话框或读写用户 `~/.config/anyzone/anyzone.json`。
- 锁屏与敏感状态：`Model.Lock` 必须清空账号、域名、记录、NS 缓存、搜索、选择、对话框与凭据表单 Signal，并取消在途 async；自动锁定测试推进 `ui.Tester` 虚拟时钟，不混用 `time.Now`。锁定后界面文本不得残留凭据或 PIN。
- MyGo 版本固定：`go.mod` 同时锁定库与 CLI 为 `v1.0.0-beta.20`，Go 最低 1.27.3；不要升级到未验证版本或改用 latest。本地构建用 `MYGO_LDFLAGS="-X main.AppVersion=<版本>" go tool mygo build -platform linux/amd64 -o build -version <版本>`；Linux 只依赖 GTK 4.6+（`mygo.json` 的 `linux.webview=false`），deb/rpm 不得出现 WebKitGTK 依赖；`go tool mygo doctor` 检查环境。
- 性能基线与标记：`ANYZONE_PERF=1` 只输出允许名称的脱敏 JSON 行（`process_start`、`ui_ready`、`domain_click`、`records_loaded`、`filter_change`、`table_painted`、`line_tree_open`），不写本地文件、不记录 PIN/凭据/域名/记录内容；标记必须在真实事件发生后写出，`table_painted` 不得在 `finishRecords` 数据落地时提前伪造，没有真实绘制回调时删除该写入。用 `scripts/measure-desktop.mjs` 测冷启动与静置后进程树 CPU/RSS；必须在同一台参考机对比 Wails 基线与 Native 版，结果写入 `docs/perf/README.md`/`RESULTS.md`，未实测不得声称达到 10 倍，未达标项如实写原因与热点。`ui.Tester.Stats()` 预算门槛不得静默放宽，若采用 Task 7 预算（`Made<=500`、`Shaped<=500`、`Frames<=3`）而 Task 5 原门槛（`Made<=50`、`Shaped<=100`）未达成，必须在 `docs/perf/RESULTS.md` 同时记录原门槛、实际门槛、实测值与原因。

## Web 前端状态类 bug

- 切换域名搜索未清空：在 `App.jsx` 用 `selectedZoneRefKey` 作为依赖执行 `setRecordQuery("")`；不要挂在 `recordsTick` 上，否则刷新记录也会清空搜索。`useDebounced` 对空字符串立即生效，避免 120ms 内仍按旧词过滤。
- 同名厂商多账号无法区分：后端 `ListAccounts` 解密后计算脱敏 `credential_hint`（不返回/不保存明文），侧栏账号行显示“厂商 · 掩码凭据”；无 hint 且同厂商同名时追加短账号 ID。
- 筛选/选择状态残留：切换域名记录加载完成后重置 `typeFilter`、`lineFilter`、`selectedKeys`；`selectedKeys` 使用 `recordKey`，全选只作用于当前筛选结果，行点击不改变选择，选择只由复选框驱动。`selectedDomain` 被筛选隐藏时清空。
- 异步竞态：域名/记录/reset 使用 `zonesReq` / `recordsReq` 序号，过期响应丢弃；effect 内使用 `alive` cleanup。
- 状态派生不一致：侧栏 Tabs 计数、状态排序、徽章必须统一使用 `zoneTree.js` 的有效状态（Native 对应 `zone_tree.go`），不要在多个组件各自根据原始 `ns_status` 重算。
- 防抖与清空：输入防抖只在非空时延迟；跨域清空由 zone key 变化触发；不要用组件 remount 当状态重置手段。

## Web 样式与 Kumo 组件 bug

- `fieldset` 上边框缺口过大：不要把 `fieldset.settings-section` 设成 flex；保持 block，用内部 `.settings-section-body` 做纵向布局，`legend` 仅保留 0~2px 左右 padding。
- 设置弹窗左侧多余竖线：Kumo `LayerDialog` 内层 Primary 卡片的 `ring` 会形成截断内边框；设置表单加 `settings-dialog`，用 `[role="dialog"]:has(.settings-dialog) .ring-kumo-fill { box-shadow: none !important; }` 只移除内层 ring。
- 线路下拉挤掉搜索框：`.line-tree-select` 不要写死 `width: 100%`；工具栏根容器 `min-width: 0`，使用固定宽度约 184px + `shrink-0`，搜索框容器 `flex-1 min-w-0`。
- 横向滚动：先检查 `min-width: 0`、长文本 ellipsis、表格 `table-layout: fixed` + `colgroup`、flex 子项 `flex-1` 是否缺 `min-w-0`；在 1200×800 与 960×640 验证 `scrollWidth === clientWidth`。
- 侧栏域名分隔线异常：不要使用 `.zone-children` 左边框和兄弟 `::before` 横线；改用纵向 gap + 每个域名的独立圆角边框，避免选中态蓝色边框被伪元素遮挡。
- 侧栏手风琴：使用单一 `expandedId` 状态；点击新账号自动收起其它账号；账号点击只在从收起变展开时触发选中，收起不改变当前域名。
- Toast 位置与遮挡：Kumo `Toasty` 默认视口在右下角；在 `styles.css` 覆盖 toast 视口到右上角，并反转根节点的 `translateY` 堆叠方向与进出场位移。Base UI 只展开/暂停计时不会悬停关闭，`main.jsx` 监听 `pointerover` 找到表面并点击其 `[data-kumo-part="close"]`；需加 dataset 防重复点击。
- 无头 Chrome 验证 Toast 关闭：虚拟时间下退出节点可能残留但带 `data-ending-style`；检查状态/样式，不要只数 DOM 节点。

## NS 状态与厂商接入 bug

- NS 检测源头是 `CheckZonesNSBatch` 的真实公共 DNS 查询；`internal/core/dnsutil/ns.go` 按有序后缀列表和标签边界匹配，禁止裸 `strings.Contains`。
- 是否显示“未生效”由 `ProviderMeta.supports_ns` / `supports_cname` 与 `zone.access_type` 共同决定：Web 在 `zoneTree.js` 计算有效 `status`（`Sidebar.jsx` 的 `ZoneBadge` 接收 `row.status`），Native 在 `zone_tree.go` 计算对应状态；纯 NS 厂商 mismatch 才是“未生效”，支持 CNAME 的厂商或 CNAME 接入域名即使 NS 在 Cloudflare 也保持正常。
- 厂商 API 的 `access_type` 归一化要检查所有可能字段（EdgeOne：`Type`/`ZoneType`/`AccessType`，识别 partial/cname），不要只看一个字段；`access_type=CNAME` 本身即使元数据缺失也不应报 NS 不生效。
- 同一域名在多个厂商账号下必须独立成行、独立检测、独立操作；不要按 NS 或域名去重。
- 厂商适配器：优先查官方 API 文档/SDK/OpenAPI 规范确认 host、版本、签名、字段和分页；切换时同步 `meta.go`、`factory.go`、`config.Provider*`、Native `account_dialog.go` 与 Web `cred_kind` 表单、官方图标、NS 后缀、`NS_PLATFORM_LABELS`、README 与测试。
- 签名类接口排错：核对 canonical query 排序、canonical headers 的字段集合与大小写、body 哈希与实际发送字节完全一致、日期/区域/服务 scope、错误响应 envelope（如火山引擎 `ResponseMetadata.Error`、宝塔 `code/status/msg`）。
- 分页类接口：域名和记录都必须循环翻页并设置页数上限，支持 `cursor`/`Link`/分页字段不同形式；列表接口不能只取第一页。
- 记录字段差异：MX/SRV 优先级有的厂商独立字段、有的放在记录值首段（`record_priority.go` 的 split/join）；线路按 `LineInfo` 树匹配，目标不支持时显式提示；Proxied/备注按厂商能力降级，不能静默错写。

## 记录迁移 bug

- `PreviewRecordMigration` 严格只读；`ExecuteRecordMigration` 只调用目标 `CreateRecord`，绝不修改 NS、绝不删除源记录。
- 迁移先按目标 `ProviderMeta.RecordTypes` 过滤；根 NS/SOA 跳过；CNAME 与同主机其他类型冲突阻断；相同记录跳过；默认允许追加，可选跳过目标已有同名同类型记录。
- 迁移对话框（Native `migrate_dialog.go`，Web `MigrateRecordsDialog.jsx`）先加载预览，可勾选取部分或全选；执行时必须提交 `selected_ids`；结果逐条展示成功/跳过/失败及原因。
- 测试迁移逻辑优先写 `internal/provider/migration_test.go` 纯函数测试，再在 `internal/desktopui` 测试 Native 对话框选择/预览/执行参数，Web 端用真实服务端 E2E 或组件测试验证；不要用 Wails mock 验证桌面原生 UI。

## 验证模板与边界

- Web 真服务端验证使用 `scripts/verify-server-ui.mjs`（Node 内置模块 + 系统 Chrome CDP）：设置 `BASE_URL`、`DOWNLOAD_DIR`、可选 `CHROME_BIN`，覆盖初始化/解锁、设置布局、导出导入、401 回跳、transport 标记与剪贴板 `execCommand` 回退；Docker 重启后用 `INITIAL_MODE=unlock` 复跑验证 PIN 与配置持久化。只连接全新的临时测试实例，结束后清理容器、卷和 `/tmp/opencode` 临时文件。
- Web 前端可临时在 `/tmp/opencode/` 放无头 Chrome harness 做局部交互/样式排查，但验证前端功能与发布前回归以 `scripts/verify-server-ui.mjs` 为准；桌面原生 UI 不使用 `window.go` mock。
- Native UI 验证使用 `go test -count=1 ./internal/desktopui -v`（`ui.Tester`、虚拟时钟、夹具与 `Stats` 预算），必要时用 `xvfb-run -a env ANYZONE_PERF=1 /path/to/anyzone` 做无头启动冒烟；真实窗口交互在参考桌面机或隔离配置目录验证，不读写生产 `~/.config/anyzone/anyzone.json`。
- 性能回归使用 `go test ./internal/desktopui -run '^$' -bench . -benchmem` 与 `node scripts/measure-desktop.mjs --binary <path> --out <json>`，结果写入 `docs/perf/RESULTS.md`；任何未复现或未实测的结论都不得写入文档。
- 提交前确认没有 `frontend/package.json.md5`、临时测试文件、生产配置、凭据或生产 DNS 改动混入提交；`frontend/dist/` 不纳入提交。
