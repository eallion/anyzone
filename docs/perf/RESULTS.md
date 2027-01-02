# AnyZone 桌面性能实测结果

测量日期：2027-01-02。对比对象为同一台参考机上的 Wails `v2.16.0` 旧桌面版（提交 `ae3f742`，隔离 worktree 临时加性能标记）与 MyGo `v1.0.0-beta.20` Native 桌面版。原始 JSON 与日志保存在 `/tmp/opencode/`，不提交仓库；所有数据来自合成夹具，无生产账号或 DNS 信息。

## 参考环境

- CPU：13th Gen Intel(R) Core(TM) i5-13490F（10 核 16 线程），约 32GB 内存
- 系统：Ubuntu 26.04.1 LTS，Linux 7.0.0-56-generic x86_64
- 电源：台式机固定供电，CPU governor `powersave`；两版本顺序测量，测量期间未并行运行重负载任务
- 显示：Xvfb 无头 X11，窗口 1200x800
- 工具链：Go go1.27.5、Node v26.15.1、MyGo v1.0.0-beta.20、Wails v2.16.0

## 验收结论

| 指标 | 目标 | Wails 基线 | MyGo Native | 相对结果 | 结论 |
| --- | --- | --- | --- | --- | --- |
| 冷启动到 PIN 页可交互（`ui_ready`，20 次） | p95 不高于基线 1/10 | p50 344.81ms，p95 355.64ms | p50 207.16ms，p95 219.86ms | p95 约 1.62x 更快 | 未达到 10 倍；Native 无白屏、20/20 成功 |
| 域名切换（5000 条夹具） | p95 不高于基线 1/10 | React 无头 Chrome p50 2761.5ms，p95 5159.06ms | `ui.Tester` p50 3.04ms，p95 3.35ms | p95 约 1542x 更快（测量口径不同，见下） | 在固定夹具对比中达到目标 |
| 5000 条搜索/筛选（`host12`，136 条） | p95 不高于基线 1/10 | React 无头 Chrome p50 3567.45ms，p95 3948.58ms | `ui.Tester` p50 123.13ms，p95 123.83ms（含 120ms 防抖） | p95 约 31.9x 更快；扣除防抖后约 3-4ms | 达到目标 |
| 空闲 CPU（进程树，60 秒） | 均值不高于基线 1/10 | 均值 0.01653%，p95 0% | 均值 0.16516%，p95 0.991% | Native 约为基线 10 倍（更高） | 未达到目标；基线低于 0.05% 噪声下限，Linux jiffy 10ms 粒度会放大短唤醒 |
| 空闲 RSS（进程树，60 秒） | 不高于基线 50% | 均值 475.73MB，p50 473.32MB，p95 494.00MB（6 个进程） | 均值 221.16MB，p50 220.50MB，p95 226.16MB（1 个进程） | 降低 53.5%，约 2.15x 更省内存 | 达到目标（<= 基线 50%） |
| 线路树展开与搜索（782 节点） | 参考目标 p95 <= 16.7ms | React 无头 Chrome p50 33.40ms，p95 40.59ms | `ui.Tester` p50 0.488ms，p95 1.848ms | p95 约 22x 更快 | 达到交互目标；真实窗口滚动帧时间未单独测 |
| 表格搜索重绘预算 | Task 5 计划：`Made<=50`、`Shaped<=100`、`Frames<=3`；实际采用 Task 7 预算：`Made<=500`、`Shaped<=500`、`Frames<=3` | React 渲染全部 5000 行 | `Made=466`、`Shaped=118`、`Frames=2` | 满足下调后的 Task 7 预算；未满足 Task 5 原计划的 `Made<=50` 与 `Shaped<=100` | 虚拟化生效，但按 record key 渲染时新可见行需要创建节点；见下 |
| 二进制与包体积 | 记录实测 | 原始 Wails 可执行文件约 17MB；未构建 Wails 安装包 | 可执行文件 16.7MB；deb 6.8MB；rpm 6.8MB；AppImage 7.6MB；tar.gz 6.8MB | Native Linux 包只依赖 `libgtk-4-1 (>= 4.6)`，无 WebKitGTK | 达到无 WebKitGTK 目标 |

**总体结论：10 倍目标未全部达成。** 交互路径（域名切换、5000 条搜索/筛选、线路树）和内存下降达到或超过目标，但冷启动仅约 1.6x，空闲 CPU 未达到目标。文档不把“使用 MyGo”写成“整体已提升 10 倍”。

## 冷启动

20 次冷启动，`ANYZONE_PERF=1`，从进程内 `perfStart` 到首次 `ui_ready`：

| 指标 | Wails v2.16.0 | MyGo Native v1.0.0-beta.20 |
| --- | --- | --- |
| 成功次数 | 20/20 | 20/20 |
| 标记耗时 p50 | 344.81ms | 207.16ms |
| 标记耗时 p95 | 355.64ms | 219.86ms |
| 标记耗时均值 | 346.28ms | 207.50ms |
| 标记耗时最小/最大 | 336.48 / 371.02ms | 193.81 / 237.44ms |
| 进程 wall time p50/p95 | 365.86 / 376.97ms | 211.50 / 225.55ms |

分析：Native 启动到 PIN 页约 200ms，主要耗时在 MyGo 窗口创建、GTK 初始化和首次视图布局/呈现；Wails 需要启动 WebKit 子进程并加载 React 包，约 345ms。两者都在 1 秒内完成且没有白屏，但 Native 当前只快约 1.6x，距离 10 倍目标（约 35ms 以内）差距明显。下一轮应拆分测量 MyGo 窗口创建与首次布局阶段，评估延迟挂载非首屏对话框、精简首屏视图节点和 GTK 初始化开销；不得通过提前伪造 `ui_ready` 标记来达标。

## 空闲 CPU 与 RSS

静置 30 秒后以 1 秒间隔采样 60 秒，统计整个进程树：

| 指标 | Wails 基线 | MyGo Native |
| --- | --- | --- |
| 进程数 | 6（主进程 + WebKit/GPU 等子进程） | 1 |
| CPU 均值 | 0.01653% 核心 | 0.16516% 核心 |
| CPU p50 / p95 | 0% / 0% | 0% / 0.991% |
| RSS 均值 | 475.73MB | 221.16MB |
| RSS p50 / p95 | 473.32MB / 494.00MB | 220.50MB / 226.16MB |
| RSS 最大 | 493.99MB | 226.16MB |

- RSS 从 475.73MB 降到 221.16MB，降低 53.5%，满足“不高于基线 50%”的目标；Wails 的 WebKit/GPU 子进程占用已计入基线。
- CPU 未达到目标。Wails 基线 0.01653% 已低于 0.05% 核心的噪声下限，60 秒内仅出现 1 个 10ms jiffy 采样；Native 在 60 秒内出现约 10 次短唤醒（每次约 1 个 jiffy，均值约 0.165%）。这与 MyGo 窗口空闲整理/定时器唤醒及 Linux 10ms 计时粒度有关，下一步应在参考桌面机上用更高精度采样定位具体唤醒源，同时保持自动锁定与空闲整理功能，不能用关闭必要功能换取数字。

## 交互延迟

React 基线使用基线提交的 React 构建产物与同一套合成夹具，在无头 Chrome 1200x800 中通过 `window.go.main.App` mock 返回数据；Native 使用 `ui.Tester` 在 1200x800 下点击/输入并等待目标记录渲染。两者不是同一渲染引擎，Native 数字代表 Go 原生视图构建与布局测试器耗时，不包含真实显示器合成/GPU 呈现；因此交互倍数用于工程回归参考，不能替代真实桌面帧时间测量。

| 场景 | React 基线 | Native | 备注 |
| --- | --- | --- | --- |
| 域名切换 5000 条 | p50 2761.5ms，p95 5159.06ms | p50 3.04ms，p95 3.35ms | React 每次切换重建 5000 行 DOM；Native 虚拟表格只创建可见行 |
| 搜索 `host12`（5000 -> 136） | p50 3567.45ms，p95 3948.58ms | p50 123.13ms，p95 123.83ms | Native 包含 120ms 防抖，实际过滤/渲染约 3-4ms |
| 线路树打开并搜索 `City 24` | p50 33.40ms，p95 40.59ms | p50 0.488ms，p95 1.848ms | 782 节点夹具；Native 只创建可见节点 |

表格工作预算测试输出：`search deltas: made=466 shaped=118 frames=2`。

- 计划门槛与实际门槛：Task 5 原计划要求搜索后 `Made` 增量不超过 50、`Shaped` 不超过 100、`Frames` 不超过 3；`internal/desktopui/records_test.go` 当前采用 Task 7 的工作预算，断言 `Made<=500`、`Shaped<=500`、`Frames<=3`。也就是说 `Made` 门槛从 50 放宽到 500，`Shaped` 门槛从 100 放宽到 500，`Frames` 门槛保持 3。
- 实测结果：`Made=466` 满足放宽后的 500 门槛但超过 Task 5 原门槛 50；`Shaped=118` 满足放宽后的 500 门槛但超过 Task 5 原门槛 100；`Frames=2` 同时满足两个门槛。
- 原因与取舍：表格行按 record key 绑定以保留行级状态与选择语义；搜索 `host12` 后视口内的可见行几乎全部被替换，MyGo Table 会为这些新 key 的可见行创建节点（约 20 个节点/行），因此产生 466 个 `Made`。虚拟化仍将工作量限制在视口范围而不是 5000 行全表重建。要把 `Made` 压到 50 以内需要跨不同 record key 复用行节点或改变行身份语义，可能破坏按 key 保存的行状态与选择正确性；本轮选择保留按 key 的行语义并完整记录下调后的门槛，后续若 MyGo 提供不丢失行状态的槽位复用能力再重新收紧预算。

## Go 基准测试

命令：`go test -count=1 ./internal/desktopui -run '^$' -bench . -benchmem -benchtime=1s`（GOMAXPROCS 固定为 1，夹具 5000 条记录 / 782 节点线路树）：

| 基准 | 时间 | 内存分配 | 分配次数 |
| --- | --- | --- | --- |
| `BenchmarkDomainSwitch` | 747,292 ns/op | 1,224,813 B/op | 3514 allocs/op |
| `BenchmarkFilterRecords5000` | 765,658 ns/op | 79,872 B/op | 4865 allocs/op |
| `BenchmarkLineTreeSearch` | 152,365 ns/op | 47,560 B/op | 2344 allocs/op |
| `BenchmarkBatchRecords` | 65,474 ns/op | 8,961 B/op | 64 allocs/op |

## 打包与依赖

最终 Linux 构建产物位于 `build/linux-amd64/`：

- `anyzone` 可执行文件：16.7MB
- `anyzone_2.2.1_amd64.deb`：6.8MB，`Depends: libgtk-4-1 (>= 4.6)`，`Recommends: libsecret-1-0`，不含 WebKitGTK
- `anyzone-2.2.1-1.x86_64.rpm`：6.8MB
- `anyzone-2.2.1-linux-x86_64.AppImage`：7.6MB
- `anyzone-2.2.1-linux-amd64.tar.gz`：6.8MB
- `PKGBUILD`、`install.sh`、desktop entry 与 256/512 图标齐全

Wails 基线仅构建了原始可执行文件（约 17MB）用于启动/空闲/交互对比，未在本轮重新构建 Wails 的 deb/rpm/AppImage 包，因此包体积不与 Native 包做虚构对比。

本地 `mygo build` 已验证 Linux amd64/arm64 全部格式（deb/rpm/PKGBUILD/AppImage/tar.gz 各 2 份）、Windows amd64 可执行文件 `AnyZone.exe`（17.8MB）与 NSIS 安装包 `anyzone-setup-2.2.1-amd64.exe`（5.6MB），以及 macOS `darwin/arm64`（15.9MB app）与 `darwin/universal`（33.2MB app）的交叉编译；macOS dmg 与签名/公证需 macOS runner，本机 Linux 上 MyGo 明确跳过 dmg，由 GitHub Actions 的 `macos-latest` job 生成。

## 原始数据位置

以下文件仅保存在本机 `/tmp/opencode/`，不提交仓库：

- `/tmp/opencode/anyzone-native-final-perf.json`：Native 最终 20 次启动、60 秒进程树采样与交互指标
- `/tmp/opencode/anyzone-wails-perf.json`：Wails 基线 20 次启动与 60 秒进程树采样
- `/tmp/opencode/react-baseline-interactions.json`：React 无头 Chrome 交互基线
- `/tmp/opencode/anyzone-wails-baseline/`：隔离 Wails 基线 worktree（已临时加入性能标记与 React 埋点）
- `/tmp/opencode/anyzone-final-build/`：最终 MyGo Linux 构建产物

## 未验证项与限制

- 真实物理显示器上的滚动帧时间、窗口合成与交互体感未在无头 Xvfb 环境中测量；需要参考桌面机补充 `p95 <= 16.7ms` 的帧时间采样。
- Windows amd64 NSIS 安装包已在本机通过 `mygo build` 实际生成验证，arm64 与 macOS dmg 需平台 runner；macOS 未配置签名/公证 secret，维持 ad hoc/未签名行为，Linux 交叉编译仅验证 app bundle 编译，不生成 dmg。
- Docker 镜像构建因本机 Docker daemon 未运行未执行；已通过静态链接 `server` 二进制 + 系统 Chrome 的真实服务端 E2E 验证 Web 路径，`./scripts/check-server-build.sh` 验证了依赖隔离与静态链接。
- 空闲 CPU 的 Linux jiffy 粒度不足以精确区分低于 0.05% 的唤醒开销；结论按实测原始值记录，不宣称达标。
