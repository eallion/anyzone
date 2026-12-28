---
name: anyzone-debug
description: AnyZone 项目常见 bug 定位、根因分析与修复技巧。修复本项目前端、后端、厂商适配器、NS 状态、迁移或样式问题时加载。
---

# AnyZone Bug 修复技巧

适用于定位和修复 AnyZone 的界面、状态同步、NS 检测、厂商适配与迁移问题。

## 通用排查流程

1. 先复现并确认现象：记录输入、点击路径、期望结果与实际结果。
2. 先读相关代码的数据流：事件/API -> 状态更新 -> 派生数据（`zoneTree` / `filteredRecords` / counts）-> 渲染。
3. 找根因，不只修表象：优先检查样式覆盖、状态未重置、异步过期响应、派生计算与厂商 API 字段差异。
4. 最小改动修复，避免顺手扩大范围；但通用规则应落在元数据/派生层，不开厂商硬编码分支。
5. 验证：前端构建、Go 测试、`go vet`、无头 Chrome mock 1200×800 与 960×640、必要时本地 `wails build`。
6. 禁止用生产环境做写入测试；需要真实配置时只读查看副本，DNS 记录/NS 变更必须留给用户在注册商或厂商控制台操作。

## 前端状态类 bug

- 切换域名搜索未清空：在 `App.jsx` 用 `selectedZoneRefKey` 作为依赖执行 `setRecordQuery("")`；不要挂在 `recordsTick` 上，否则刷新记录也会清空搜索。`useDebounced` 对空字符串立即生效，避免 120ms 内仍按旧词过滤。
- 同名厂商多账号无法区分：后端 `ListAccounts` 解密后计算脱敏 `credential_hint`（不返回/不保存明文），侧栏账号行显示“厂商 · 掩码凭据”；无 hint 且同厂商同名时追加短账号 ID。
- 筛选/选择状态残留：切换域名记录加载完成后重置 `typeFilter`、`lineFilter`、`selectedKeys`；`selectedKeys` 使用 `recordKey`，全选只作用于当前筛选结果。`selectedDomain` 被筛选隐藏时清空。
- 异步竞态：域名/记录/reset 使用 `zonesReq` / `recordsReq` 序号，过期响应丢弃；effect 内使用 `alive` cleanup。
- 状态派生不一致：侧栏 Tabs 计数、状态排序、徽章必须统一使用 `zoneTree` 的有效状态，不要在多个组件各自根据原始 `ns_status` 重算。
- 防抖与清空：输入防抖只在非空时延迟；跨域清空由 zone key 变化触发；不要用组件 remount 当状态重置手段。

## 样式与 Kumo 组件 bug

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
- 是否显示“未生效”由 `ProviderMeta.supports_ns` / `supports_cname` 与 `zone.access_type` 共同决定：在 `zoneTree.js` 计算有效 `status`，`Sidebar.jsx` 的 `ZoneBadge` 接收 `row.status`；纯 NS 厂商 mismatch 才是“未生效”，支持 CNAME 的厂商或 CNAME 接入域名即使 NS 在 Cloudflare 也保持正常。
- 厂商 API 的 `access_type` 归一化要检查所有可能字段（EdgeOne：`Type`/`ZoneType`/`AccessType`，识别 partial/cname），不要只看一个字段；`access_type=CNAME` 本身即使元数据缺失也不应报 NS 不生效。
- 同一域名在多个厂商账号下必须独立成行、独立检测、独立操作；不要按 NS 或域名去重。
- 厂商适配器：优先查官方 API 文档/SDK/OpenAPI 规范确认 host、版本、签名、字段和分页；切换时同步 `meta.go`、`factory.go`、`config.Provider*`、前端 `cred_kind` 表单、官方图标、NS 后缀、`NS_PLATFORM_LABELS`、README 与测试。
- 签名类接口排错：核对 canonical query 排序、canonical headers 的字段集合与大小写、body 哈希与实际发送字节完全一致、日期/区域/服务 scope、错误响应 envelope（如火山引擎 `ResponseMetadata.Error`、宝塔 `code/status/msg`）。
- 分页类接口：域名和记录都必须循环翻页并设置页数上限，支持 `cursor`/`Link`/分页字段不同形式；列表接口不能只取第一页。
- 记录字段差异：MX/SRV 优先级有的厂商独立字段、有的放在记录值首段（`record_priority.go` 的 split/join）；线路按 `LineInfo` 树匹配，目标不支持时显式提示；Proxied/备注按厂商能力降级，不能静默错写。

## 记录迁移 bug

- `PreviewRecordMigration` 严格只读；`ExecuteRecordMigration` 只调用目标 `CreateRecord`，绝不修改 NS、绝不删除源记录。
- 迁移先按目标 `ProviderMeta.RecordTypes` 过滤；根 NS/SOA 跳过；CNAME 与同主机其他类型冲突阻断；相同记录跳过；默认允许追加，可选跳过目标已有同名同类型记录。
- 前端迁移对话框先加载预览，可勾选取部分或全选；执行时必须提交 `selected_ids`；结果逐条展示成功/跳过/失败及原因。
- 测试迁移逻辑优先写 `internal/provider/migration_test.go` 纯函数测试，再用无头 Chrome mock 验证对话框选择、预览状态和请求参数。

## 无头 Chrome 验证模板

- 临时 harness 放 `/tmp/opencode/`，复制 `frontend/dist`，在 `index.html` 中注入 mock `window.go.main.App`。
- mock 需覆盖启动链路：`IsPinConfigured`、`GetSettings`、`GetProviderMetas`、`GetAppVersion`、`ListAccounts`、`ListAllZones`、`CheckZonesNSBatch`、`ListRecords`、`GetZoneLines` 等。
- 用原生 `HTMLInputElement` value setter + `input` 事件填入 PIN，点击“解锁”；等待状态更新后再执行交互。
- 通过 `window.__errors` 收集 `error`/`unhandledrejection`，输出 `scrollWidth/clientWidth`、关键 DOM 文本与 mock 调用记录。
- 验证至少覆盖：1200×800 与 960×640 无横向滚动、无运行时报错、核心交互与状态变化；完成后删除 `frontend/package.json.md5`，确认仓库无临时测试文件。
