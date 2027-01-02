# AnyZone 桌面性能测量说明

本文记录 AnyZone 桌面端性能基线、测量口径、参考机信息与复现方式。最终实测结果与 10 倍目标逐项结论见 [RESULTS.md](RESULTS.md)。

## 测量口径

性能目标只对比同一台参考机、同一电源状态、同一夹具下的 Wails 旧桌面版与 MyGo Native 桌面版；厂商公网 API、DNS 传播和注册商 NS 生效时间不计入桌面性能。所有测试使用合成 `.test` 域名与合成记录，不连接生产账号或生产 DNS。

| 指标 | 测量方法 |
| --- | --- |
| 冷启动到 PIN 页可交互 | `ANYZONE_PERF=1` 下从进程启动到第一次 `ui_ready` 脱敏 JSON 标记的耗时，连续 20 次冷启动取 p50/p95；同时记录进程 wall time |
| 空闲 CPU | 进程进入稳定界面后静置 30 秒，再以 1 秒间隔采样 60 秒整个进程树（含 WebKit/GPU 等子进程）的累计 CPU 时间，换算为占一个核心的百分比 |
| 空闲 RSS | 同上采样窗口内整个进程树的 `VmRSS` 总和，记录均值、p50、p95 与最大值 |
| 域名切换 | 固定 4 个合成域名、5000 条记录夹具，点击账号/域名切换到记录表首帧可交互的耗时；React 基线用无头 Chrome mock harness，Native 用 `ui.Tester` 真实渲染测量 |
| 5000 条记录搜索/筛选 | 固定夹具搜索 `host12`（5000 条中筛出 136 条），包含 120ms 防抖到结果列表首帧完成；同时检查表格 `Made`/`Shaped`/`Frames` 工作预算 |
| 线路树展开与搜索 | 782 节点阿里云线路树夹具，打开线路树并搜索 `City 24` 的耗时；检查虚拟化节点创建预算 |
| 表格/树空闲与滚动 | `ui.Tester` 检查 `Animating()==false`、`FrameRequested()==false` 与重绘预算；真实窗口滚动帧时间未在无头环境中伪造 |

### 进程树与时钟说明

- Linux 从 `/proc/<pid>/stat` 读取 utime/stime、从 `/proc/<pid>/status` 读取 `VmRSS`，按父进程关系递归汇总全部子进程；macOS 使用 `ps -o pid=,ppid=,time=,rss=`，Windows 使用 PowerShell `Get-CimInstance Win32_Process`。
- Linux CPU 统计粒度为 10ms（jiffy），空闲进程偶发一次短唤醒就可能被计为 1 个 jiffy；基线低于 0.05% 核心时已接近噪声下限，不能把 0.01% 与 0.16% 的比值当作稳定的 10 倍结论。
- `scripts/measure-desktop.mjs` 使用临时工作目录下的 `anyzone_data/` 便携配置隔离，绝不读写用户 `~/.config/anyzone/anyzone.json`；性能标记只输出允许名称的 JSON 行（`process_start`、`ui_ready`、`domain_click`、`records_loaded`、`filter_change`、`table_painted`、`line_tree_open`），不记录 PIN、凭据、域名或记录内容。

## 参考机与工具链

| 项目 | 值 |
| --- | --- |
| 机器 | 13th Gen Intel(R) Core(TM) i5-13490F，10 核 16 线程，约 32 GB 内存 |
| 系统 | Ubuntu 26.04.1 LTS，Linux 7.0.0-56-generic x86_64 |
| 电源 | 台式机无电池供电，测量期间接入固定电源；CPU governor 为 `powersave`，两台版本测量时保持一致 |
| 显示环境 | Xvfb 虚拟 X11 显示（无头，`xvfb-run -a`）；默认窗口 1200x800 |
| Go | go1.27.5 linux/amd64 |
| Node.js | v26.15.1（仅测量脚本与 Web 构建使用） |
| MyGo | 固定 `v1.0.0-beta.20`（库与 Go tool 同版本） |
| Wails 基线 | `v2.16.0`，基线提交 `ae3f742` 的 `!server` 桌面入口 + 临时性能标记补丁，仅在 `/tmp/opencode` 隔离 worktree 构建，不进入当前分支 |

## 夹具

位于 `internal/desktopui/testdata/`：

- `zones.json`：4 个合成 `.test` 域名，覆盖阿里云、Cloudflare、腾讯云 EdgeOne（CNAME 接入）与 DNSPod（暂停状态）。
- `records-5000.json`：5000 条合成记录，循环覆盖 8 种记录类型与 4 条线路。
- `lines-aliyun-782.json`：782 个线路节点（30 个分组 x 25 个子线路 + 2 个顶层节点）。

## 复现方式

```bash
# 1. 构建 Native 生产二进制与 Linux 包
MYGO_LDFLAGS="-X main.AppVersion=2.2.1" \
  go tool mygo build -platform linux/amd64 -o build -version 2.2.1

# 2. 冷启动 20 次 + 静置 30 秒后采样进程树 60 秒 + Native 交互指标
xvfb-run -a node scripts/measure-desktop.mjs \
  --binary build/linux-amd64/anyzone \
  --runs 20 --idle-seconds 60 --settle-seconds 30 \
  --native-interactions \
  --out /tmp/opencode/anyzone-native-perf.json

# 3. Native 基准测试与工作预算
go test -count=1 ./internal/desktopui -run 'TestTableUsesVirtualizedRowsAndBoundedWork|TestPerfInteractionMeasure' -v
go test -count=1 ./internal/desktopui -run '^$' -bench . -benchmem -benchtime=1s
```

React 基线交互使用临时无头 Chrome harness（`/tmp/opencode/react-baseline-measure.mjs`）：加载基线提交构建的 React 产物，通过 `window.go.main.App` mock 返回同一套合成夹具，在 1200x800 无头 Chrome 中点击账号切换域名、输入搜索关键字并打开线路树，等待目标 DOM 计数与双 `requestAnimationFrame` 后记录耗时。该 harness 与 Wails 基线的原始输出均放在 `/tmp/opencode/`，不提交到仓库。

## 基线与初始结论

- Wails 基线冷启动 20 次成功，`ui_ready` p50 约 345ms、p95 约 356ms；静置后进程树 RSS 均值约 476MB，CPU 均值约 0.017%（低于 0.05% 噪声下限）。
- Native 初始原型/实现验证了 PIN、侧栏、虚拟表格、782 节点线路树、对话框与 Toast 均可工作；最终 Native 生产二进制冷启动 p95 约 220ms，RSS 均值约 221MB，交互路径显著快于 React 基线，但冷启动与空闲 CPU 未达到 10 倍目标。
- 具体最终数字、各指标是否达标与下一步热点见 [RESULTS.md](RESULTS.md)；未实测前不得写入“整体达到 10 倍”。
