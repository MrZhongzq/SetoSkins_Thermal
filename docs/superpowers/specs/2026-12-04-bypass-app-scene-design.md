# 闭环旁路按名单触发 + WebUI 应用勾选列表 — 设计

日期：2026-12-04　分支：`merge-upstream-z3`（PR #1）　前置：[闭环旁路设计](2026-12-04-seto-bypass-design.md)

## 意图

闭环旁路（`Seto_bypass`）目前只看电池温度，属于全局触发。用户实际遇到的问题是：熄屏充电时，充电本身把电池烘到阈值，随即进入旁路。结果是该专心充电的时候反而停止给电池充电。

旁路真正该管的是「负载发热」的场景：
- 打游戏；
- 车机投屏导航。车机场景下手机通常是熄屏的，但 GPS、5G、热点和投屏编码都在手机上跑，一样会烫手。

所以触发条件改成：**名单里勾选的应用正在工作**，且原有的温度、电荷泵直充、电量条件都满足。

名单原来要在文本框里手填包名。现在改成可勾选的应用列表，顺便把同类的「无温控应用」名单也换成这个列表。

本文推翻前置设计「非目标」里的「不做按应用旁路，触发条件只看温度」那一条。

## 目标

- 闭环旁路只在「名单应用在场景里」时进入。名单为空时永不进入。
- 「在场景里」的判断覆盖两种情况：手机前台（游戏），以及车机投屏（Android Auto、CarWith）。
- 熄屏充电（没有名单应用在前台、也没有投屏）时不进入。
- 离开场景后，宽限 30 秒再退出。
- WebUI 提供应用勾选列表，用于 `旁路充电名单.prop` 和 `无温控应用.prop`。

## 非目标

- 不改名单文件的格式：仍是每行一个包名，`#` 开头为注释。闭源的 `SetoCharge`（分应用旁路）和 `Seto_fuckthermal.sh`（无温控应用）照旧读取。
- 不判断「导航是否真的在进行」。AA 里导航应用只要连着车机，进程状态就不随导航开始或结束而变化（见实测），没有可靠信号。
- 不做负载功率阈值之类的自动判断（用户已选名单制）。
- 不改 `分应用调速.prop` 的编辑方式（它每行带电流值，不是纯名单）。

## 反目标

- 在家熄屏充电时进入旁路（本次要修的问题）。
- 车机投屏时手机熄屏，旁路却因为「不在前台」而进不去或被踢出。
- 保存列表时，悄悄丢掉名单里那些列表没显示的包（已卸载的、手填的、被隐藏的）。
- 进入旁路的理由在日志里看不出来，用户无法核对为什么进或没进。

## 实测依据（2026-12-04，Xiaomi 14 Pro / HyperOS，Android Auto 用 DHU 模拟）

- **熄屏时 `/dev/cpuset/top-app/cgroup.procs` 里只剩 `system_server` 和输入法**，原来的前台应用会被移出。所以「进程在 top-app」天然排除熄屏场景。
- **（2026-12-05 补）调度优化模块会改 cpuset**：装了 `asoul_affinity_opt` 时，原神在前台（`topResumedActivity` 是它），cpuset 却是 `/asopt/7c`，不在 `cpuset/top-app`；cpu 控制器仍是 `cpu:/top-app`。因此前台判断同时读 `/dev/cpuset/top-app` 和 `/dev/cpuctl/top-app`。熄屏后原神也会移出 `cpuctl/top-app`，而它的 `oom_score_adj` 熄屏后仍为 0，所以不能拿 oom 值当前台信号。
- **（2026-12-05 真机端到端）**：原神在前台、45.2℃、PPS 时进入，日志 `hit=top:com.miHoYo.Yuanshen`；熄屏后 41 秒以 `left_scene` 退出，FCC 恢复为进入前的 3A。
- **AA 的导航应用不在 top-app**。Navi（Car App Library 应用）在 AA 里导航时，进程一直处于 `/foreground` cpuset，`oom_score_adj=50`。亮屏或熄屏、全屏或小窗、开始或退出导航，这些值都不变。所以「前台」判断不了车机。
- **投屏时有属于各应用的虚拟屏**。`dumpsys display` 里有若干 `uniqueId="virtual:<包名>,<uid>,<名称>,<id>"`、`type VIRTUAL` 的条目，每条带 `state ON|OFF`。AA 连接时：
  - `com.google.android.projection.gearhead` 有多块 ON 的屏（`CarVirtualDeviceActivityVD`、`Dashboard`、`GhFacetBar` 等）；
  - Navi 有一块 `navi-car`，状态为 ON；
  - 同一包名下也会残留 OFF 的历史条目，必须只认 ON。
- **AA 断开后**，gearhead 和 Navi 名下不再有 ON 的虚拟屏，只残留几条 OFF 的历史条目。
- **`dumpsys display` 一次约 0.2 秒**（含 adb 往返），只在其他条件都满足时才调用，开销可以接受。
- **CarWith 没有实测，但有代码依据**。小米 CarWith 基于百度 CarLife（手机上装有 `com.baidu.carlife.xiaomi`）。百度地图反编译代码显示，连上车机后，由百度地图进程自己调用 `DisplayManager.createVirtualDisplay(name, w, h, dpi, carSurface, VIRTUAL_DISPLAY_FLAG_PRESENTATION)`，在车机端提供的 Surface 上建虚拟屏，导航界面以 `Presentation` 画在上面（`F:\BaiduMapModule\decompiled\sources\com\baidu\carlifelink\CarLifeLink.java:280`）。所以虚拟屏的 owner 是 `com.baidu.BaiduMap`，与 AA 下 `navi-car` 属于 Navi 是同一机制。
- **KSU WebUI Standalone 1.0**（`io.github.a13e300.ksuwebui`，用户实际使用的宿主）的 JS 接口只有 `exec`、`spawn`、`toast`、`fullScreen`、`moduleInfo`。没有列包、取应用名或图标的接口。

## 方案选择

**触发方式**（与用户讨论后确定）：

| 方案 | 取舍 |
|---|---|
| **名单制（已选）** | 判断准确、行为可预期，名单文件和 WebUI 都是现成的；新游戏要手动勾选 |
| 亮屏 + 负载功率阈值 | 不用维护名单；但看视频、导航等也会误触发，阈值要实测调；而且车机场景是熄屏的，这条直接不成立 |
| 名单 + 负载兜底 | 最灵活，但规则复杂，进或没进都难以解释 |

**「在场景里」的检测**：

| 方案 | 取舍 |
|---|---|
| **top-app cgroup + 虚拟屏 owner（已选）** | 前者读两个文件，开销很小，覆盖游戏；后者覆盖 AA 和 CarWith 的投屏。两者都有实测或代码依据 |
| 只用 top-app | 车机场景完全抓不到（实测） |
| `dumpsys activity` 取 topResumedActivity（原作者 `SetoCharge` 的做法） | 开销大；只反映默认屏，投屏场景同样抓不到 |
| 按「AA 或 CarWith 在投屏」整体判断，不看具体应用 | 粒度太粗，用户想区分「投屏导航」和「投屏放音乐」时做不到。勾选 AA 或 CarWith 本身就能达到这个效果，所以不需要单做 |

**应用名和图标的来源**：

| 方案 | 取舍 |
|---|---|
| **扩展现有 `seto_toast.dex`，加一个列应用的入口（已选）** | dex 已有构建链和 systemless 挂载，能用 PackageManager 拿到应用名、系统标记、图标 |
| 宿主 JS 接口 | 用户的宿主不提供 |
| shell `pm list packages` | 只能拿到包名，没有应用名和图标；保留为没有 dex 时的退路 |

## 设计

### 1. 名单的语义

`旁路充电名单.prop` 中每个包名的含义是：这个应用「在场景里」时允许闭环旁路。一个包满足下列任一条件即命中：

1. **前台命中**：它的某个进程（进程名等于包名，或以 `包名:` 开头）在 `/dev/cpuset/top-app/cgroup.procs` 里。复用 `sysfs.ManagerForeground` 的逻辑，泛化成「返回命中的包名」。
2. **投屏命中**：`dumpsys display` 中存在 owner 为该包、类型为 VIRTUAL、`state ON` 的显示设备。owner 取 `uniqueId="virtual:<包名>,` 里的包名；`state` 取同一条 `DisplayDeviceInfo{...}` 里的 `state ON/OFF`。

由此带来的用法（WebUI 的说明文字里要写清楚，只写验证过或有代码依据的部分）：
- **Android Auto**：勾 `com.google.android.projection.gearhead`，只要 AA 在投屏就命中（已实测：连接时有多块 ON 的虚拟屏，断开后全部消失）。勾 AA 里的导航应用（如 Navi）也能命中，但没测过车机切到音乐等其他界面后，它的虚拟屏会不会变成 OFF。说明文字只写「勾 Android Auto 或导航应用」，不承诺能区分「导航」和「放音乐」。
- **CarWith**：勾地图应用（百度地图 `com.baidu.BaiduMap`，有代码依据）。CarWith 本体（`com.miui.carlink` 或 `com.baidu.carlife.xiaomi`）是否也有自己的 ON 虚拟屏，没有证据，说明文字里不推荐勾它（**作者决定**）。等用户上车后看日志里的 `hit=` 再补。
- **游戏**：勾游戏本身，前台命中。

**已知副作用**：被勾选的应用自己录屏或投屏时（会创建虚拟屏），也算命中。只有勾选过的应用会这样，可以接受。

### 2. 闭环旁路的进入与退出

- **进入**：在原有条件（`PD_PPS`、电荷泵电流、温度达到阈值、电量达到下限、Scene 旁路未开）之外，加上「至少一个名单包命中」，连续 `enterSamples` 次满足才进入。检测顺序：先查 top-app（便宜），没命中再查 dumpsys。只有其余条件都满足时才做名单检测。
- **旁路中**：每轮先查 top-app；没命中时查虚拟屏，节流为最多每 10 秒一次 dumpsys，两次之间沿用上次的结果。
- **离开场景**：连续 30 秒没有任何名单包命中，就退出，原因记为 `left_scene`，并弹 Toast：「已退出闭环旁路：已离开名单应用」。
  - 30 秒内重新命中，计时清零。
  - 和其他退出一样，恢复 FCC 和权限。
  - 不设置「本次插电不再进入」：再次命中并满足条件时，可以重新进入。
- **名单为空**：永不进入。`Seto_bypass` 启动时和每次重读配置时，若发现闭环旁路已开启但名单为空，往日志写一条 `list_empty`，同一状态不重复写。
- **重读**：名单文件与 `旁路充电配置.prop` 一起，每 30 秒（`cfgRecheck`）重读一次。路径为 `<模块根>/旁路充电名单.prop`。
- **控制器保持无 I/O**：场景检测的结果作为 `Sample` 的一个字段（如 `AppHit string`，空字符串表示未命中，非空为命中的「来源:包名」）传入。宽限计时按轮数计算，与现有风格一致；也可以改为在 Sample 里带时间戳，由实现者定。字段名不要用 `Scene`，避免和现有的 `SceneBypass`（Scene App 的旁路）混淆。
- **日志**：`enter` 一行追加命中来源，如 `hit=top:com.miHoYo.Yuanshen` 或 `hit=vd:com.baidu.BaiduMap`。`left_scene` 一行记最后一次命中的来源。

### 3. 应用列表数据（dex）

在 `src/toast/seto/` 增加一个入口类（如 `seto.Apps`），与 Toast 打进同一个 `seto_toast.dex`。这样文件名、构建步骤和挂载路径都不用改。

- **调用**：WebUI 通过 `ksu.exec` 以 root 运行：
  ```
  CLASSPATH=<dex> app_process /system/bin seto.Apps list
  ```
  `<dex>` 依次尝试 `/system/etc/seto/seto_toast.dex` 和 `<模块根>/system/etc/seto/seto_toast.dex`（root 可以直接读模块目录）。
- **`list` 的输出**：一行一个 JSON 对象（或一个 JSON 数组，由实现者定），每个应用包含：
  - `pkg`：包名；
  - `label`：应用名；
  - `system`：是否为系统应用，即 `FLAG_SYSTEM` 或 `FLAG_UPDATED_SYSTEM_APP`；
  - `updated`：`lastUpdateTime`，用作图标缓存的键。

  **不输出 `FLAG_HAS_CODE` 为假的包**，即主题、资源覆盖类的 overlay。这是「框架应用」的唯一过滤条件。CarWith、AA 这类没有桌面图标的系统应用照常输出。
- **图标**：
  - 由 dex 的另一个子命令（如 `icons <pkg>...`）把指定应用的图标缩放到约 96px 的 PNG，写入 `/data/adb/SetoSkins/icons/<pkg>.png`。
  - 已存在且 `updated` 没变的不重写。缓存可以随时删除，删后会重建。
  - WebUI 只为可见的行按批读取 base64，具体批量与懒加载方式由实现者定。
  - 原因：700 多个应用的图标若一次通过 stdout 传给 WebUI，数据量太大。
- **身份**：以 root 运行即可（只读 PackageManager，不涉及通知服务的身份检查）。
  - 如果实测 root 下 `ActivityThread.systemMain()` 不可用，改为与 Toast 一样，切到 uid 1000（由 shell 层 `su 1000` 或其他方式实现，由实现者定）。
  - 这时 dex 读不到 `/data/adb`，图标需要写到 uid 1000 可写的位置，再由 root 搬运；具体做法由实现者定。
- **退路**：dex 不存在或运行失败时，用以下命令取包名，列表只显示包名：
  - `pm list packages -3`：用户应用；
  - `pm list packages -s`：系统应用。

  这种情况下无法过滤 overlay，系统列表会较长，可以接受。

### 4. WebUI 勾选列表

在「附属配置」页，把 `旁路充电名单` 和 `无温控应用` 两节原有的文本框，换成摘要加入口：「已选 N 个应用」，旁边放「编辑」按钮。点击后打开全屏的选择页：

```
┌────────────────────────────────────────┐
│ ←  旁路充电名单               [保存]   │  ← 顶栏, 保存在右上角
│ 🔍 搜索应用名或包名                    │
│ 显示系统应用  [  ]                     │
├────────────────────────────────────────┤
│ ☑ [图] 原神           com.miHoYo...    │  ← 已勾的排在前面
│ ☑ [图] 百度地图       com.baidu.Bai... │
│ ☐ [图] 微信           com.tencent.mm   │
│ …                                      │
├──── 名单中但未在列表显示 ──────────────┤
│ ☑ com.example.uninstalled              │  ← 默认保持勾选
└────────────────────────────────────────┘
```

- **排序**：打开时，已勾选的排最前，其余按应用名排序。勾选、取消时不重排，免得行在手指下面跳走。
- **「显示系统应用」**：默认关闭。开关状态不持久化，由实现者定。
- **搜索**：同时匹配应用名和包名，不区分大小写。
- **已勾选的系统应用**：不受「显示系统应用」开关影响，始终显示在列表顶部（真机反馈：无温控名单里的系统桌面原先被放到了底部，不直观）。
- **未显示的包**：名单里有、但应用清单里找不到的包（已卸载、被 overlay 过滤），统一放在底部单独一栏，每行只显示包名，默认勾选。取消勾选即从名单移除。
- **保存（右上角）**：
  - 把勾选结果按现有的 `serializePkgList` 写回对应文件，保持原文件开头的 `#` 注释行；
  - 然后执行与全局「保存并生效」相同的生效步骤（`seto_launch.sh restart`），因为 `无温控应用` 需要重启才生效；
  - 最后关闭选择页，回到「附属配置」页并刷新摘要。
  - 写入失败时，留在选择页并提示错误。
- **返回（左上角 ←）**：有未保存的改动时，先确认是否放弃。
- **与全局保存的关系**：选择页自己负责落盘。全局「保存并生效」不再负责这两个名单，避免两处写同一个文件。
- **闭环旁路的提示**：「闭环旁路」开关打开但名单为空时，在闭环旁路配置项下方显示一行提示：「名单为空，闭环旁路不会进入，请到 附属配置 → 旁路充电名单 勾选应用」。
- **文案**：沿用现有 i18n 机制。中文必须有，其他语言至少提供英文回落。

### 5. 文档与说明

- `旁路充电配置.prop` 中闭环旁路的注释，补一句「只在 旁路充电名单 里的应用前台运行或投屏时进入」。
- 更新 `SetoSkins.md` 的更新日志。
- 前置设计里「非目标：不做按应用旁路」改为指向本文。

## 测试

- **Go 单元测试**：
  - 解析 `dumpsys display` 样本，覆盖 ON/OFF、多块屏、残留 OFF 条目、非 virtual 条目、`uniqueId` 中包名含数字和下划线等情况。样本取自本次实测输出，脱敏后放进 testdata。
  - top-app 命中：用假的 `/proc` 和 cgroup 目录树。
  - 控制器：
    - 名单为空不进入；
    - 未命中不进入；
    - 命中后进入；
    - 旁路中丢失命中，满 30 秒退出，少于 30 秒恢复命中则不退出；
    - `left_scene` 之后可以再次进入。
  - Runner：日志里有 `hit=`；Toast 文案正确。
- **WebUI**：
  - 现有 node 测试中的 `sidefiles` 测试保持通过；
  - 新增「勾选结果 ↔ 名单文本」的纯函数测试，覆盖保持注释、未显示包保留、去重保序。
- **dex**：本机没有 Android 运行时，靠真机手测 `seto.Apps list` 的输出，以及图标缓存是否生成。
- **真机**：
  1. 名单勾原神，熄屏插电烘到阈值，不进入；
  2. 亮屏进原神，满足条件后进入，日志有 `hit=top:`；
  3. 切到微信超过 30 秒，退出，原因为 `left_scene`；
  4. DHU 连 AA、勾 Navi、熄屏，满足条件时进入，日志有 `hit=vd:`。顺带把车机切到音乐，看 Navi 的虚拟屏是否变成 OFF。结果只用来修订说明文字，不改代码。

  CarWith 等用户实际上车使用时，看日志核对。

## 作者决定的事项（用户未明确表态，可推翻）

- 离开场景的宽限时间为 30 秒；`left_scene` 不阻止本次插电再次进入。
- 选择页的「保存」直接写文件并执行 `seto_launch.sh restart`；全局「保存并生效」不再负责这两个名单。
- 「框架应用」的唯一过滤条件是 `FLAG_HAS_CODE` 为假；有没有桌面图标不作为过滤条件。
- CarWith 场景推荐勾地图应用，不推荐勾 CarWith 本体（见第 1 节）。
- 名单为空时只写日志并在 WebUI 提示，不弹 Toast。

## 留给实现者的

- `seto.Apps` 的输出格式（JSONL 还是数组）、子命令命名、图标尺寸，以及 WebUI 读取图标的批量方式。
- dumpsys 在旁路中节流的具体实现（时间戳或轮数）。
- 宽限计时用轮数还是时间戳。
- 选择页的样式细节，沿用现有 WebUI 的配色和组件。
- 「显示系统应用」开关是否记住上次的状态。
