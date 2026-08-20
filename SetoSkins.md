### Z2.5

**修复去温控完全失效**

自 Z2.0 起 `Seto_fuckthermal.sh` 的 `MODDIR` 解析到了 `<模块根>/system`
而不是模块根，`配置.prop` 读不到，所有开关判断静默失败，整个去温控代码块被跳过。
而脚本开头无条件执行的 `rm -rf /data/vendor/thermal/config/*` 照常运行——
等于每次开机主动把原厂温控还原回来。

- `MODDIR` 回退一级指向模块根
- 开关判断改用 `[ "$(...)" = "..." ]`，配置项留空不再中断整个脚本
- 补齐 `$MODDIR/{cloud,bin,lib64,etc,vendor}/` 等约 40 处遗留路径
- 顺带修掉引号错位、`tcp -fdump`、`mv` 误搬源文件等连带问题

**档位覆盖 19 → 52，性能模式不再遗漏**

改为按设备上真实存在的档位枚举覆盖，不再依赖硬编码清单。
HyperOS 3.0 新增的 `thermal-hp-*`（性能模式）、`thermal-n2t-*`、
`thermal-global-*` 老清单一个都没有；`huanji` / `phone` / `arvr` /
`navigation` / `videochat` 也全在漏网名单里——系统一切过去就是满血原厂温控。

以后系统更新再加新档位会自动覆盖，不用手动追清单。

保持原厂不动的三类：档位映射表（`thermal-map*` / `region-map` / `odm-map`）、
由「关闭相机温控」「关闭录制温控」单独管的 `camera` / `4k` / `8k`、
以及保留充电过热保护的 `chg-only`。

**跳电修复模式改为全档位生效**

原本只替换 `thermal-normal.conf` 一个文件，一切到游戏 / 导航 / 通话 / 换机档
就是原厂温控。现在所有档位统一生效，同样去掉限频、GPU 降频、亮度压制和
高温警报上报，同时保留 `MONITOR-BAT` / `MONITOR-BCL` /
`PARALLEL-TO-SERIAL` 这几条电池保护回路。

**其它**

- 恢复充电调速 / 阶梯充电 / 亮息屏调速 / 分应用调速——`Seto_temp_threshold.sh`
  是同一个 `MODDIR` bug，这些功能一直静默失效
- 修复 WebUI 热重载：命令里的 `&;` 是 shell 语法错误，整条命令执行不了
- 修复发布流程的版本注入吃掉闭合引号，导致 Z2.2 / Z2.3 / Z2.4 正式版产物
  刷入失败（Z2.1 与所有 pre-release 构建不受影响）

> Z2.4 与本版功能相同，但产物 `customize.sh` 损坏无法刷入，请直接用 Z2.5。

---

### Z2.3
- 修复 `Seto_description.sh` 的路径解析

### Z2.2
- 配置跨模块更新持久化（保存到 `/data/adb/SetoSkins/`）
- 模块简介充电信息支持热重载

### Z2.1
- zip 文件名带版本号
- 构建时注入版本号

### Z2.0
- 支持 KernelSU / SukiSU
- 新增 WebUI 配置界面
- 支持热重载，改配置不用重启
- 多语言支持
