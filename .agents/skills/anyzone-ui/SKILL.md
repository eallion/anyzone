---
name: anyzone-ui
description: AnyZone Web/Docker React 前端界面布局、交互与视觉约束。修改 frontend/src 下任一界面文件前必须加载；桌面 Native UI 见 internal/desktopui。
---

# AnyZone UI/UX 规范

本 skill 只约束 Web/Docker 版 `frontend/`（React + Cloudflare Kumo）。桌面端使用 `internal/desktopui` 的 MyGo Native UI，功能、文案语义与验收清单与 Web 保持一致，但不共享 React 组件，也不加载 WebView。Native UI 的组件、样式与测试规则见 `.agents/skills/anyzone-dev/SKILL.md` 和 MyGo 官方 `docs/ui/`。

Web 前端基于 Cloudflare Kumo（Base UI）组件库：对话框使用 `LayerDialog`，下拉使用 `Select`，表格使用 `Table layout="fixed"`，提示使用 `Toasty`，状态使用 `Badge`，表单使用 `Input`、`SensitiveInput`、`Switch`、`Radio.Group`、`Checkbox`，菜单使用 `DropdownMenu` 与 Base UI `ContextMenu`，侧栏筛选使用 `Tabs variant="underline"`，记录值使用 `ClipboardText`。不要用原生 `confirm()` 或自绘 div 下拉替代这些组件。

## Web/Docker 前端边界

- 桌面 Native UI 与 Web/Docker React 界面分别维护：Web 版只服务浏览器/容器访问，不包含 Wails 桥接、`window.go` 调用、恒真 `waitForBackend` 占位等待或 `frontend/wailsjs/` 绑定；桌面端不得加载 React 构建产物。
- 浏览器端差异只允许出现在 `api.js` 传输层、文件选择/下载和会话失效回调：HTTP 模式通过服务端内存注入的 `window.__ANYZONE_TRANSPORT__ === "http"` 判定，所有 RPC 走 `/api/rpc/<Method>` 并带 `X-AnyZone-Request: 1`；配置导出走浏览器下载，导入走隐藏 `<input type="file">` 上传并在结束后移除节点；受保护请求 401 时回到解锁页。
- `GetSettings` 敏感字段由服务端按会话校验：只有请求携带有效 Cookie 且应用已解锁时才返回 `proxy_url`/`hidden_zones`，前端不要假设解锁后即可读取或回填。`ANYZONE_ALLOWED_HOSTS` 按主机名匹配、端口不限，文档与设置说明不得写成“可带端口”；Dockerfile 基础镜像或 Go 版本变化后需重新构建并更新镜像体积记录。
- 修改组件后执行 `npm --prefix frontend run build` 与 `node --test frontend/src/api.test.mjs`，再用 `BASE_URL=... DOWNLOAD_DIR=... node scripts/verify-server-ui.mjs` 对真实服务端验证 1200×800 与 960×640 无横向滚动、设置单列、配置导出导入、401 会话失效回跳与剪贴板 `execCommand` 回退；不要用 mock `window.go` 验证桌面原生 UI。

## 必须保持的用户体验

- 解析记录值使用 Kumo `ClipboardText` 呈现（内置复制按钮与复制反馈），文本外层加 `title` 展示完整值；不要再使用带 JS 全选逻辑的只读 `input`。
- 复制功能需保留 `main.jsx` 中的 `navigator.clipboard` 回退（`execCommand`），确保普通 HTTP 局域网浏览器下可用。
- 记录值列保持紧凑，默认窗口 1200×800 下不得出现横向滚动条。
- 搜索框位于当前域名标题下方（记录工具栏），不放在顶部 header。
- 搜索支持关键字过滤，并支持按解析类型筛选；类型选项匹配当前厂商支持值与当前记录实际类型，兼容 VIP/付费套餐额外类型。
- 仅 `meta.supports_lines` 为真的厂商显示线路列、线路筛选与线路表单字段；线路列表完全来自当前域名 API 返回的套餐可用线路树（`LineInfo.children`），Cloudflare 等不支持线路的厂商必须隐藏线路列与线路筛选（Web 与 Native 均遵循）。
- Web 线路选择与筛选使用 `src/components/LineTreeSelect.jsx`：基于 Kumo `Popover` 实现树形多级下拉，一级按运营商/地区分组，展开显示子线路，支持搜索框按关键字过滤全部层级，节点选中态与“全部线路 / 保持不变”空选项；不要使用扁平 `Select` 或单层 `Combobox` 展示上百条线路。新增线路来自 API，禁止在前端硬编码套餐线路表。`LineTreeSelect` 根容器不要写死 `width: 100%`，工具栏中使用固定宽度（约 184px）并保持 `shrink-0`，确保左侧搜索框可见。
- 记录表格支持批量操作：每行首列复选框 + 工具栏下方“全选当前筛选结果”，批量修改（`BatchEditDialog`，留空字段保持不变，支持记录值/TTL/优先级/备注/线路树/代理状态）与批量删除（应用内确认对话框）。记录键使用 `recordKey`，搜索/类型/线路筛选结果变化时全选仅作用于当前筛选结果；行点击不改变选择，批量选择只由首列复选框驱动。
- 解析记录迁移入口位于域名标题右侧“迁移”按钮，打开 `MigrateRecordsDialog`：仅列出同域名的其他账号/厂商域名作为目标；必须先加载只读预览，按行显示类型/主机/记录值/状态与说明，可勾选部分或全选可迁移记录；支持“追加同主机记录”与“跳过目标已有同名同类型记录”策略；执行后显示逐条结果。界面必须明确说明只复制记录、不修改 NS、不删除源记录；无同域名目标时禁用迁移按钮。
- 统一控制列宽与容器最小宽度，任何列表、工具栏、对话框在默认窗口下都不能产生横向滚动。

## 布局约束

- `html, body` 高度 100%，`overflow: hidden`；应用壳使用 `height: 100vh` 纵向 flex。
- 侧栏固定 304px（≤1000px 时 272px），与 `styles.css` 的 `@media (max-width: 1000px)` 严格对齐；主区域必须 `min-width: 0; min-height: 0`。Native 侧栏同步该断点，不要写成 1100px。
- 侧栏为单栏树形结构：顶部是操作栏与 underline 筛选 Tabs，下方直接是各账号节点，不显示“全部云厂商”行；筛选 Tabs 在标签内显示对应数量（全部/正常/未生效/已隐藏），账号节点显示各自当前域名数量。域名作为账号子节点默认收起，点击账号节点或箭头均可展开/收起；同一时间只允许展开一个云厂商账号（手风琴），展开新账号时自动收起其它账号，点击已展开账号则收起。
- 账号节点使用厂商官方图标（`src/components/ProviderLogo.jsx` + `src/assets/providers/`），不要用 `CF`、`阿里`、`EO` 等文字缩写代替 logo；新增厂商时补充对应图标映射，未知厂商回退到通用图标。账号行采用两行文字：主标题为账号名称，副标题为“厂商名称 · 脱敏凭据标识”（无标识且同厂商同名时追加短账号 ID），用于区分同一厂商不同 Access Key/Token 的多个账号。
- `src/zoneTree.js` 严格按厂商 API 返回结果分组，不做跨厂商去重：同一域名可同时出现在多个账号下，每个条目保留独立的 NS 检测结果与解析记录操作。域名状态徽章依据 `zone.status` 标注“已停用”“待生效”等，已停用/暂停域名同样展示。是否显示“未生效”由厂商元数据 `supports_ns` / `supports_cname` 与 `zone.access_type` 决定：纯 NS 厂商 NS 不一致时显示“未生效”并提示修改 NS；支持 CNAME 的厂商（EdgeOne、ESA 等）或 CNAME 接入域名即使权威 NS 在其他厂商也显示正常，不自动隐藏。新增 NS 平台时同步更新 `internal/core/dnsutil/ns.go` 与 `src/utils.js` 的展示名。
- 侧栏点击无域名的账号必须清空当前选中域名并显示“未选择域名”，不能继续展示其他账号的域名；点击账号节点展开/收起时，仅从收起变为展开的瞬间选中该账号。
- 云厂商展开的域名列表不使用左侧竖线与横向分隔线；每个域名条目使用独立圆角边框（`1px solid var(--color-kumo-line)`）区分，选中态改为品牌色边框 + 信息色背景，不靠叠加分隔线。展开列表顶部留出与域名间距一致的间距（账号节点下方与首个域名之间约 6px）。
- 表格使用 `table-layout: fixed` 与 `colgroup` 固定列宽；内容溢出用省略号或 `ClipboardText` 截断。
- 记录表列宽参考：选择 40px、类型 80px、主机记录 14%、记录值自适应、线路 84px（仅支持线路厂商）、TTL 58px、代理 72px、备注 104px、操作 88px；类型列必须容纳完整 CNAME 徽章，Native 同步 80px 与 44px 行高；备注列隐藏通过 `.col-comment-cell` 类控制，避免列数变化时 nth-child 错位。默认窗口 1200×800 与最小 960×640 均不得出现横向滚动。
- 表格容器仅允许纵向滚动，禁止横向滚动。
- 对话框使用 Kumo `LayerDialog`（Base UI），内容最大高度受视口限制，内部滚动。
- 设置面板所有分组上下单列顺序排列，不使用左右两栏；每个分组四周边距均衡（上下左右约 14~16px），`legend` 文字只留 0~2px 水平内边距，避免上边框缺口过大。`fieldset.settings-section` 必须保持块级布局，内部用 `.settings-section-body` 纵向排布，不能用 flex 布局 fieldset，否则 Chromium/WebKit 会把 `legend` 缺口算得过大。设置表单加 `settings-dialog` 类，并通过 `[role="dialog"]:has(.settings-dialog) .ring-kumo-fill { box-shadow: none !important; }` 移除 Kumo 内层 Primary 卡片 ring，避免设置弹窗左侧出现截断竖线。
- 设置中的“修改 PIN”“恢复全部已隐藏域名”使用默认（base）尺寸按钮，不使用 `size="sm"`；“导入配置 / 导出配置”按钮放在“配置备份”分组中，导入前弹出应用内确认，导入后应用锁定并回到解锁界面。
- 修改 PIN 表单放在独立的 `.settings-subcard` 内纵向排列字段（原 PIN、新 PIN、操作按钮），输入框设置 `w-full` 且允许收缩；不要把长标签密码输入框并排塞进双列窄网格。
- 网格内输入框统一 `width: 100%; min-width: 0`，避免原生 input 最小宽度撑破列宽。

## 组件与交互规范

- 图标按钮和关闭按钮必须提供 `title` 或 `aria-label`。
- 所有可点击元素（原生 button、`role="button"`、Tabs、菜单项、账号节点、域名节点、树形展开按钮）必须显示 `cursor: pointer`，禁用状态显示 `cursor: not-allowed`；文本选择使用 `cursor: text`。
- 搜索输入防抖 120ms；刷新域名列表使用请求序号（`zonesReq`），切换域名记录使用 `recordsReq`，过期响应直接丢弃。
- 所有保存、测试、删除、解锁操作必须有 busy/disabled 状态。
- 危险操作使用应用内 `confirmDialog`，不用原生 `confirm()`。
- 提示使用 toast（Kumo `Toasty` + `toast.js` 的 `notify`）；`styles.css` 中通过 `[data-kumo-part="surface"]` 为提示卡片提供不透明表面、边框与阴影，避免深色模式下 toast 与背景融为一体。Toast 视口固定在右上角（`top/inset-inline-end` 16px，sm 断点 32px，宽 340px），并反转堆叠位移方向以适配顶部锚点；`main.jsx` 的 `installToastHoverDismiss` 监听 `pointerover`，鼠标移入任意 toast 表面即点击其关闭按钮关闭该通知，避免遮挡面板操作。
- 错误提示停留更久，容器带 `aria-live="polite"`。
- 支持 `Ctrl+F` 聚焦记录搜索、`Ctrl+L` 立即锁定、`Esc` 关闭右键菜单。
- 自动锁定同时由 Web 前端空闲计时与后端会话校验执行；Native 端由 `lifecycle.go` 虚拟时钟计时与后端会话校验执行。

## 视觉规范

- 颜色、圆角、字体通过 `:root` CSS 变量定义；暗色与浅色主题必须同步维护。
- 保持根字号 16px（Kumo rem 基准），正文 14px、行高 1.6；不要缩小根字号，否则会把 Kumo 组件整体压扁。
- 侧栏宽度 304px（窄窗口 272px），顶栏 56px，主区域内边距 22px；表格单元格内边距 11×12px，避免拥挤。
- 表格在容器宽度不足 760px 时隐藏备注列，保证默认 1200px 与最小 960px 窗口均无横向滚动。
- 启动前通过 head 内联脚本读取 `localStorage.anyzone_theme`，避免主题闪烁。
- 字体栈包含中文系统字体；DNS 记录值与输入框使用等宽字体。
- 深色模式侧栏使用 Kumo token：背景 `--color-kumo-base`，选中项使用 `--color-kumo-info-tint` + `--color-kumo-brand` 边框，滚动条使用 8px 细圆角滑块与 `--color-kumo-line`，不要使用会形成粗重灰条的旧式滚动条样式。
- Toast 卡片表面使用 `--color-kumo-control`，深色/浅色下都必须与底层内容清晰分离。
- 禁止使用 emoji 作为图标或文案；使用文字或内联 SVG。
- 避免大面积 `backdrop-filter: blur`、全局 mousemove 动画等软件渲染下高开销效果。
- 必须提供 `:focus-visible` 焦点样式与 `prefers-reduced-motion` 降级。

## 常见 UI 问题根因速查

- 设置分组标题缺口异常：`fieldset` 不能用 flex；用 block fieldset + `.settings-section-body`。
- 设置弹窗左侧截断竖线：移除 Dialog 内层 Primary ring，使用 `:has(.settings-dialog)` 精确限定。
- 工具栏搜索框被挤掉：检查下拉根容器是否写死 `width: 100%`，工具栏控件必须 `shrink-0`，搜索容器 `flex-1 min-w-0`。
- 侧栏域名删除左侧竖线/横分隔：不要用父级 border-left 或相邻 `::before`，使用独立边框 + gap。
- 横向滚动：逐层补 `min-width: 0`、固定表格列宽、长文本省略；在 1200×800 和 960×640 同时验证。
- Toast 遮挡与位置：视口固定在右上角，顶部锚点要反转堆叠 transform；鼠标悬停通过 `pointerover` 点击关闭按钮关闭。
- 账号显示不清晰：使用“账号名 + 厂商 · 脱敏凭据标识”两行结构，不能展示完整凭据。
- 记录表行点击误改批量选择：行点击不应改变选择，只有首列复选框更新 `selectedKeys`；Native 端不要用 `ui.Table.SelectMany`，Web 端也不要在行 `onClick` 中切换选择集合。
- 解锁后仍看不到敏感设置或误以为配置丢失：服务端只对“有效会话 Cookie 且已解锁”的请求返回完整 `GetSettings`，无 Cookie/伪造 Cookie 会得到脱敏结果；同时 Host 白名单按主机名匹配、端口不限，不要按带端口的 Host 排查。

更完整的排查流程与项目结构见 `.agents/skills/anyzone-debug/SKILL.md` 与 `.agents/skills/anyzone-dev/SKILL.md`。桌面原生 UI 的样式与布局约束以同一套视觉规范为准，但实现位于 `internal/desktopui`，不要修改 React 组件来修复 Native UI 问题。

## 修改后检查清单

1. `npm --prefix frontend run build` 与 `node --test frontend/src/api.test.mjs` 通过，真实服务端 E2E 无未捕获运行时报错。
2. 1200×800 下 `document.documentElement.scrollWidth === clientWidth`。
3. 记录值使用 Kumo `ClipboardText`，复制按钮可用且复制后出现反馈。
4. 搜索栏位于域名标题下方，类型筛选使用 Kumo `Select`，选项包含厂商支持类型与记录实际类型；支持线路的厂商显示树形可搜索线路筛选，不支持的厂商隐藏线路列与线路筛选；批量选择/批量修改/批量删除在全部记录与搜索/筛选结果下可用。
5. 暗色/浅色主题、锁定流程、账号与记录弹窗可正常打开和关闭；侧栏筛选为 underline Tabs 且无外层分段容器；点击账号节点可展开/收起、点击空账号清空选中域名、同一域名可在多个账号下同时显示、停用域名有状态徽章；纯 NS 厂商未生效域名不被自动隐藏且有 NS 修改提示，支持 CNAME 的厂商/域名不误报未生效。
6. 不引入原生 `confirm()`、emoji 或未转义的 `innerHTML` 拼接；React 渲染默认转义，禁止 `dangerouslySetInnerHTML`。
7. 侧栏、表格、弹窗中所有可点击元素的光标为 `pointer`，禁用控件为 `not-allowed`。
8. 厂商 logo 使用官方图标而非文字缩写；toast 卡片在深色/浅色模式下均有清晰表面与边框；修改 PIN 面板在窄列中不溢出。
9. 记录表行点击不改变批量选择，选择仅由首列复选框驱动；`GetSettings` 在无 Cookie/伪造 Cookie 时保持脱敏，Host 白名单按主机名匹配且不受端口影响，相关文档描述与实现一致。
