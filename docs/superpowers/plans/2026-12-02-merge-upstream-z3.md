# 合并上游 Z3 + 保留 WebUI 实施计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 在分支 `merge-upstream-z3` 上合并 SetoSkins 上游（Z3.x，领先 114 个提交），保留并升级 WebUI，修复上游外围路径缺陷，安装时可用音量键选择保留配置。

**Architecture:** 冲突一律以上游为准，我们的增量以独立提交叠加。新增 `SetoSkins/lib/` 放可被 `customize.sh`、`service.sh`、WebUI 共用的 shell 函数库（注意：`system/*.sh` 会被 `service.sh` 开机全部执行，函数库绝不能放在 `system/` 顶层）。WebUI 的纯逻辑从 `index.html` 拆到 `webroot/js/*.js`，可在 node 下测试。

**Tech Stack:** Android shell（Magisk busybox ash / toybox mksh）、KernelSU WebUI（单页 HTML + `ksu.exec`）、node `--test`（WebUI 逻辑）、bash（主机侧 shell 测试）、Python（本地打包）、adb + Magisk CLI（真机验证）。

**Spec:** 无独立 spec 文档，需求来自 2026-12-02 会话，摘要见下方「需求」。

## 需求

1. 合并上游全部更新；上游删除 WebUI，我们保留它。
2. WebUI 适配上游新的配置项，最终要有附属配置文件（旁路充电、分应用调速等）的编辑页。
3. 安装时用音量键选择是否保留配置，**默认保留**。
4. 修复上游外围配置的瑕疵：路径错误、`mv` 吃掉源文件、枚举覆盖不加排除。

## Global Constraints

- 测试机：`10.0.1.104:5555`，型号 23116PN5BC（Xiaomi 14 Pro），Magisk `e8a58776-alpha`，当前装着 Z2.5。shell 脚本通过环境变量 `SETO_DEVICE` 指定设备，默认值就是这台。另一台 `R5GL12EJQQP` 是三星，模块会拒装，不要用。
- 运行时模块根固定为 `/data/adb/modules/SetoSkins`。`system/` 下的脚本里 `MODDIR=${0%/*}` 指向的是 `<模块根>/system`，这是上游的约定，**不改**；需要模块根时另用 `ROOTDIR=${MODDIR%/*}`。
- 持久化目录 `/data/adb/SetoSkins`（上游 `customize.sh` 和 WebUI 都在用）。
- 二进制（`SetoCharge` `SetoLog` `SetoSpecificApp` `SetoSpecificCurrent` `SetoStop` `Seto_temp_threshold`）没有源码，只能黑盒对待：它们读写 `/data/adb/modules/SetoSkins/*.prop` 以及 `system/cloud/*.prop`。
- 新增的 `.sh` 不能放在 `SetoSkins/system/` 顶层，否则会被 `service.sh` 的 `for scripts in $MODDIR/system/*.sh` 开机执行。
- 文案：中文为主，WebUI 文案四种语言（`en` / `zh-CN` / `zh-TW` / `ja`）同步；`zh-TW` 和 `ja` 缺键时由 `t()` 回落。
- 提交信息沿用仓库风格（`fix:` / `feat:` / `merge:` / `release:`，中文描述），结尾附 attribution：
  ```
  Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>
  Claude-Session: https://claude.ai/code/session_0195kFSXT96jXVCDfC9777qb
  ```
- 不 push、不发 release，除非用户明确要求。

## Review Focus

1. **从 Z2.5 升级的真实配置**：文件由 WebUI 生成、带旧键名（`开启修改电流数`、`开启充电调速`、`均衡式性能温控`、`快充模式`），最后一行没有换行。迁移后值要正确，且没有重复键。→ Task 4 `test_migrate_z25_fixture`
2. **值为空、含 `=`、含中文**（`一限温度阈值=`、`黑白名单=白名单`）：迁移和 WebUI 保存都要原样保留，不能截断、不能丢。→ Task 4 `test_migrate_edge_values`，Task 5 `applyConfigValues keeps empty and '=' values`
3. **安装时没有音量键输入，或者 `getevent` 不存在**：10 秒内默认选「保留」，安装不能卡住。→ Task 4 `test_choose_keep_no_getevent`，加上真机步骤
4. **WebUI 打开时某个附属文件还不存在**（首次安装后二进制还没把它从 `system/cloud/` 搬过来）：编辑页显示默认内容、不报错，保存时创建文件。→ Task 7 `loadSideFile falls back to template`
5. **热重载连点两次**：每个 Seto 进程都只能剩一个实例。→ Task 3 真机步骤 `pgrep` 计数

---

## 文件结构

| 文件 | 职责 | 任务 |
|---|---|---|
| `tests/lib/assert.sh` | 主机侧 shell 断言（`assert_eq`、`assert_contains`、`assert_file_missing`），供各测试脚本 source | 1 |
| `tests/lint.sh` | 对 `SetoSkins/` 下所有 `.sh` 跑 `bash -n`，对 `webroot/js/*.js` 跑 `node --check` | 1 |
| `tests/build_local.py` | 复刻 `build.yml` 的打包：注入版本号 → 输出 `out/SetoSkins_Thermal_<ver>.zip` | 1 |
| `tests/device/install.sh` | 推送 zip → `magisk --install-module` → 重启 → 等 `sys.boot_completed=1` | 1 |
| `tests/device/check_paths.sh` | 在设备上执行的断言脚本（Task 2 / 3 的真机验证） | 2 |
| `SetoSkins/lib/seto_launch.sh` | `seto_launch_all` / `seto_stop_all` / `seto_restart`，service.sh 和 WebUI 共用 | 3 |
| `tests/test_launch.sh` | 用桩二进制测启动和冲突跳过 | 3 |
| `SetoSkins/lib/config_migrate.sh` | `seto_migrate_config`、`seto_choose_keep` | 4 |
| `tests/test_migrate.sh` + `tests/fixtures/z25_配置.prop` | 迁移测试；fixture 从测试机原样拉取 | 4 |
| `SetoSkins/webroot/index.html` | UI 外壳：样式、i18n、渲染、`execCmd` | 5–7 |
| `SetoSkins/webroot/js/config.js` | 纯逻辑：`parseConfig`、`applyConfigValues`、`validateConfig` | 5–6 |
| `SetoSkins/webroot/js/schema.js` | `CONFIG_LAYOUT`、`SIDE_FILES` 定义 | 6–7 |
| `SetoSkins/webroot/js/sidefiles.js` | 附属文件的解析与序列化 | 7 |
| `tests/webui/*.test.js` | node 测试 | 5–7 |

`webroot/js/*.js` 用 classic script，结尾加 `if (typeof module !== "undefined") module.exports = {...}`，这样浏览器用 `<script src>` 加载、node 用 `require` 都可以。

---

### Task 1: 合并上游 + 测试基建 + 真机基线

**Files:**
- Merge: 全仓库
- Modify: `SetoSkins/module.prop`（`updateJson` 改指向 fork）
- Create: `tests/lib/assert.sh`、`tests/lint.sh`、`tests/build_local.py`、`tests/device/install.sh`、`docs/superpowers/notes/2026-12-02-device-baseline.md`

**Interfaces:**
- Produces: `python tests/build_local.py <version> <versionCode>` 打印 zip 路径；`bash tests/device/install.sh <zip>` 返回 0 表示已重启并开机完成；`bash tests/lint.sh` 返回 0 表示全部通过。

- [ ] **Step 1: 合并**

```bash
git merge --no-ff --no-commit upstream/master
git checkout --theirs .github/workflows/promote.yml SetoSkins.json SetoSkins/service.sh SetoSkins/system/Seto_fuckthermal.sh
git checkout --ours SetoSkins.md
git rm SetoSkins/system/Seto_temp_threshold.sh SetoSkins/webroot/index.html
```
`SetoSkins.md` 保留我们的版本（上游只是把标题 `A1.71` 改成了 `Z3.0`，Task 8 会写新条目）。WebUI 先随上游删掉，Task 5 再从 `8a2f7b8^` 恢复上游的最后一版。

- [ ] **Step 2: 确认没有遗留冲突标记**

Run: `git diff --cached --name-only --diff-filter=U; grep -rlE '^(<<<<<<<|>>>>>>>) ' SetoSkins .github`
Expected: 两条命令都无输出

- [ ] **Step 3: 提交合并**

提交信息：`merge: 合并上游 SetoSkins Z3.x (冲突全部取上游, WebUI 后续恢复)`，正文列出 7 个冲突文件分别怎么处理的。

- [ ] **Step 4: `module.prop` 的 `updateJson` 改成 `https://raw.githubusercontent.com/MrZhongzq/SetoSkins_Thermal/master/SetoSkins.json`**

不改的话，fork 的用户会被提示「更新」到上游的 Z3.0，把 WebUI 覆盖掉。这是合并前就存在的问题，单独提交：`fix: updateJson 指向 fork`。

- [ ] **Step 5: 写测试基建**

`tests/lint.sh`：遍历 `SetoSkins/**/*.sh` 执行 `bash -n`，遍历 `SetoSkins/webroot/js/*.js` 执行 `node --check`，有任何失败就 exit 1。
`tests/build_local.py`：把 `SetoSkins/` 拷进临时目录，把 `module.prop` 和 `customize.sh` 里的 `__VERSION__` / `__VERSIONCODE__` 替换掉，删除 `工口本/`，用 `zipfile` 打包，不加顶层目录（和 `build.yml` 里的 `zip -r *` 一致），输出到 `out/`。把 `out/` 加进 `.gitignore`。
`tests/device/install.sh`：`adb -s $SETO_DEVICE push` 到 `/data/local/tmp/` → `su -c "magisk --install-module <zip>"` → `adb reboot` → 轮询 `getprop sys.boot_completed` 直到为 1（超时 180 秒）→ 再等 20 秒给 `service.sh` 跑完。

- [ ] **Step 6: Lint**

Run: `bash tests/lint.sh`
Expected: exit 0。如果上游自带的脚本本来就过不了 `bash -n`，记进 baseline 文档，并在 lint.sh 里显式列为已知例外，不在这一步修。

- [ ] **Step 7: 真机基线**

先备份：`adb shell su -c 'cp -r /data/adb/modules/SetoSkins /sdcard/seto_z25_backup'`。
然后 `python tests/build_local.py Z3.0-merge 3000` 打包，`bash tests/device/install.sh out/*.zip` 安装。
开机后记录以下内容，写进 `docs/superpowers/notes/2026-12-02-device-baseline.md`：
- `ls -la /data/adb/modules/SetoSkins /data/adb/modules/SetoSkins/system/cloud /data/adb/SetoSkins`：确认 `分应用调速.prop`、`旁路充电名单.prop`、`无温控应用.prop`、`旁路充电配置.prop` 最终在哪里（Task 7 依赖这个结论）
- `ls /data/vendor/thermal/config | wc -l` 和完整列表（Task 2 依赖）
- `ls /odm/etc/thermal-*.conf /vendor/etc/thermal-*.conf | wc -l`
- `ps -A | grep -i seto`

- [ ] **Step 8: 提交**

`test: 本地打包/安装/lint 脚本与真机基线`

---

### Task 2: 修复上游外围路径缺陷

**Files:**
- Modify: `SetoSkins/system/Seto_fuckthermal.sh`、`SetoSkins/service.sh`
- Create: `tests/device/check_paths.sh`

**Interfaces:**
- Consumes: Task 1 的 `install.sh`、基线文档
- Produces: `Seto_fuckthermal.sh` 里的 `ROOTDIR` 变量；`seto_is_excluded_profile <文件名>` 函数（返回 0 表示跳过该档位）

- [ ] **Step 1: 写真机断言脚本 `tests/device/check_paths.sh`**

在设备上以 root 执行，逐项打印 `PASS|FAIL <名称>`，任何一项 FAIL 就 exit 1：
- `logd_prop`：`配置.prop` 里 `关闭logd=true` 时，`/data/adb/modules/SetoSkins/system.prop` 包含 `persist.logd.limit=OFF`，且 `/data/adb/modules/SetoSkins/system/system.prop` 不存在
- `millet_src_kept`：`关闭millet=true` 时，`/data/adb/post-fs-data.d/post-fs-data.sh` 存在，**并且** `/data/adb/modules/SetoSkins/system/cloud/post-fs-data.sh` 仍然存在
- `map_untouched`：`/data/vendor/thermal/config/` 下没有 `thermal-map*.conf`、`thermal-region-map.conf`、`thermal-odm-map.conf`、`*chg-only*.conf`
- `empty_mount_copied`：`温控空文件挂载=true` 时，`/data/adb/modules/SetoSkins/system/vendor/etc/` 非空

脚本接受一个参数 `logd|millet|map|empty`，只检查那一项。每一项需要的配置由主机侧先 `sed -i` 写进设备上的 `配置.prop`，再重启。

- [ ] **Step 2: 用当前合并版跑一遍，确认会失败**

Run: 对每一项：主机侧 `sed` 改配置 → `adb reboot` 并等待开机 → `adb shell su -c "sh /data/local/tmp/check_paths.sh <项>"`
Expected: `logd_prop`、`millet_src_kept`、`map_untouched`、`empty_mount_copied` 都 FAIL。哪一项意外 PASS 就记下来，说明上游已经修了，直接删掉对应的修复步骤。

- [ ] **Step 3: 修 `Seto_fuckthermal.sh`**

- 在 `MODDIR=${0%/*}` 下面加一行 `ROOTDIR=${MODDIR%/*}`
- `$MODDIR/system.prop`（6 处）、`$MODDIR/跳电请执行`、`$MODDIR/执行作者主页.sh`、`$MODDIR/乱七八糟`、`$MODDIR/Seto_logd.sh` 全部改成 `$ROOTDIR/...`
- 关闭 millet：`mv` 改为 `cp -f`
- `cp -f -r $MODDIR/cloud/system/vendor/etc/*` 改为 `$MODDIR/cloud/vendor/etc/*`；目标目录不存在时先 `mkdir -p "$MODDIR/vendor/etc"`
- 新增 `seto_is_excluded_profile()`，用 `case` 匹配下面这些名字，命中返回 0：`thermal-map*.conf`、`thermal-region-map.conf`、`thermal-odm-map.conf`、`thermal-engine*.conf`、`thermal-backup.conf`、`*camera*.conf`、`*-4k.conf`、`*-8k.conf`、`*chg-only*.conf`。上游的两个 `for file in $THERMAL_SRC/thermal-*` 循环里，命中就 `continue`。
- 扫描范围：如果基线显示 Z2.5（扫 5 个目录）覆盖的档位，有上游单目录扫描没覆盖到的，就把 `THERMAL_SRC` 改成依次遍历 `/odm/etc /vendor/odm/etc /vendor/etc`；否则保持上游的单目录不动。

- [ ] **Step 4: 修 `service.sh`**

删掉 `mv -f "$MODDIR/system/配置.prop" "$PERSISTENT_DIR/配置.prop"`。仓库里没有 `system/配置.prop`，这行每次开机都是空操作；而且 `PERSISTENT_DIR` 就是模块根本身，留着只会误导人。

- [ ] **Step 5: 真机重跑 Step 2**

Expected: 四项全部 PASS；`ls /data/vendor/thermal/config | wc -l` 不少于基线数减去被排除的文件数

- [ ] **Step 6: Lint 并提交**

Run: `bash tests/lint.sh` → exit 0
提交：`fix: 上游 system/ 脚本里模块根路径错位、millet 源文件被 mv、枚举覆盖了档位映射表`

---

### Task 3: 统一启动逻辑 `lib/seto_launch.sh`

**Files:**
- Create: `SetoSkins/lib/seto_launch.sh`、`tests/test_launch.sh`
- Modify: `SetoSkins/service.sh`（Seto 二进制启动段和 `system/*.sh` 启动循环）、`.github/workflows/build.yml`（确认 `lib/` 会被打包，`zip -r *` 默认就会）

**Interfaces:**
- Produces（通过 `. "$ROOT/lib/seto_launch.sh"` 引入）：
  - `seto_conflict_count <rootdir>`：stdout 输出整数
  - `seto_launch_all <rootdir>`：启动 `system/Seto*` 二进制（排除 `*.sh` 和 `SetoLog`；`seto_conflict_count >= 2` 时跳过 `SetoCharge Seto_temp_threshold SetoSpecificApp SetoSpecificCurrent SetoStop`），再启动 `system/*.sh`
  - `seto_stop_all <rootdir>`：`pkill -f` 掉上面这些进程，加上 `Seto_fuckthermal`、`Seto_description`；不动 `SetoLog`
  - `seto_restart <rootdir>`：stop，`sleep 1`，再 launch
  - 直接执行 `sh seto_launch.sh restart <rootdir>` 时调用 `seto_restart`（供 WebUI 使用）
- 冲突计数规则照抄上游 `service.sh`：`配置.prop` 里 `修改最大电流数 充电调速 自定义阶梯模式 亮息屏调速 当电流低于阈值执行停充 分应用调速 无温控应用`，加上 `旁路充电配置.prop` 里 `全局旁路 分应用旁路`，统计值为 `true` 的个数。

- [ ] **Step 1: 写测试 `tests/test_launch.sh`**

在临时目录里搭一个假模块根：`system/` 下放 6 个桩二进制，每个被执行时往 `$ROOT/launched` 追加自己的名字；再放一个 `system/a.sh` 桩脚本。用例：
- `test_launch_no_conflict`：只有 `充电调速=true` → `launched` 包含全部 5 个二进制和 `a.sh`，不包含 `SetoLog`
- `test_launch_conflict_skips`：`充电调速=true` 加 `全局旁路=true` → `launched` 不包含 `SetoCharge Seto_temp_threshold SetoSpecificApp SetoSpecificCurrent SetoStop`
- `test_conflict_count_missing_bypass_file`：没有 `旁路充电配置.prop` 时计数不报错，只统计 `配置.prop`

`pkill`、`nohup` 用 shell 函数桩掉，避免在主机上真的去杀进程。

- [ ] **Step 2: 运行，确认失败**

Run: `bash tests/test_launch.sh`
Expected: FAIL，报 `seto_launch.sh: No such file`

- [ ] **Step 3: 实现 `lib/seto_launch.sh`，`service.sh` 改为 source 它并调用 `seto_launch_all "$MODDIR"`**

`service.sh` 里的 `SetoLog` 条件启动保持原样，不并进 lib。

- [ ] **Step 4: 运行，确认通过**

Run: `bash tests/test_launch.sh && bash tests/lint.sh`
Expected: 全部 PASS

- [ ] **Step 5: 真机验证（Review Focus 5）**

打包安装并重启。然后连续执行两次 `su -c "sh /data/adb/modules/SetoSkins/lib/seto_launch.sh restart /data/adb/modules/SetoSkins"`，中间不等待。
Expected: `pgrep -f Seto_description | wc -l` 等于 1；每个已启动的二进制都满足 `pgrep -f <名字> | wc -l` 等于 1

- [ ] **Step 6: 提交**

`refactor: 启动/冲突跳过逻辑抽到 lib/seto_launch.sh, 供 service.sh 与 WebUI 共用`

---

### Task 4: 安装时音量键选择保留配置 + 旧键名迁移

**Files:**
- Create: `SetoSkins/lib/config_migrate.sh`、`tests/test_migrate.sh`、`tests/fixtures/z25_配置.prop`（从测试机的 `/sdcard/seto_z25_backup/配置.prop` 原样拉取，字节不能改）
- Modify: `SetoSkins/customize.sh`（「Config Restore」一段）

**Interfaces:**
- Produces:
  - `seto_migrate_config <旧文件> <新模板> <输出>`：以新模板为骨架（注释、顺序、空行原样保留），模板里每个 `key=` 行的值，换成旧文件里同名键或旧别名键的值（取第一个 `=` 之后的全部内容）。旧文件里没有的键保留模板默认值。旧文件里有、但新模板没有也没有别名的键，逐行输出到 stderr，格式为 `dropped: <键>`。
  - `seto_choose_keep [超时秒数=10]`：返回 0 表示保留，1 表示重置。用 `timeout <秒> getevent -lqc 1` 循环读按键：`KEY_VOLUMEUP` 返回 0，`KEY_VOLUMEDOWN` 返回 1；超时、或者 `getevent` / `timeout` 不存在时，返回 0。
- 别名表（旧键 → 新键），写成 lib 里的一个 `case`：

| 旧键 | 新键 |
|---|---|
| `开启修改电流数` | `修改最大电流数` |
| `开启充电调速` | `充电调速` |
| `锁屏限制电流` | `息屏限制电流` |
| `均衡式性能温控` | `游戏均衡式性能温控` |
| `指定应用无温控` | `无温控应用` |

`快充模式` 没有对应的新键（上游已经删掉 `SetoFastCharge`），会出现在 `dropped:` 列表里。

- [ ] **Step 1: 写测试 `tests/test_migrate.sh`**

- `test_migrate_z25_fixture`：输入 fixture 和上游模板 `SetoSkins/配置.prop`。期望输出里 `跳电修复模式=true`、`模块简介显示充电信息=true`、`最大电流数=5000000`、`修改最大电流数=false`、`游戏均衡式性能温控=false`；每个键恰好出现一次（`grep -c '^键='` 等于 1）；模板里的 `# 22A＝22000mA＝22000000` 注释还在；stderr 恰好是 `dropped: 快充模式`
- `test_migrate_edge_values`：旧文件里有 `一限温度阈值=`（空值）、`黑白名单=白名单`，以及一个值里含 `=` 的键，比如 `最大电流数=1=2`。期望输出里这三个值分别原样等于 `空`、`白名单`、`1=2`
- `test_migrate_new_key_wins_over_alias`：旧文件里新键和别名同时存在时，取新键的值
- `test_choose_keep_no_getevent`：把 `PATH` 设成空目录 → 返回 0，耗时小于 1 秒
- `test_choose_keep_timeout`：把 `getevent` 桩成 `sleep 5`，超时参数传 1 → 返回 0，耗时小于 3 秒
- `test_choose_keep_volume_down`：把 `getevent` 桩成输出 `EV_KEY KEY_VOLUMEDOWN DOWN` → 返回 1

- [ ] **Step 2: 运行，确认失败**

Run: `bash tests/test_migrate.sh`
Expected: FAIL，报 `config_migrate.sh: No such file`

- [ ] **Step 3: 实现 `lib/config_migrate.sh`**

迁移用一个 `awk` 两遍扫描。第一遍读旧文件，建 `old[key]=value`，同时把别名映射成新键名；新键名已经有值的不覆盖，这样「新键优先」。第二遍逐行读模板：非注释的 `^[^#=]+=` 行，键名在 `old` 里就替换值，否则原样输出。行尾的 `\r` 先剥掉。旧文件最后一行没有换行时必须照样能读到。

- [ ] **Step 4: 运行，确认通过**

Run: `bash tests/test_migrate.sh`
Expected: 全部 PASS

- [ ] **Step 5: 接入 `customize.sh`**

替换上游的「Config Restore」一段。逻辑：
1. 旧配置来源依次找 `/data/adb/modules/SetoSkins/配置.prop`、`/data/adb/SetoSkins/配置.prop`，都没有就跳过整个询问（全新安装）。
2. 找到了就打印下面的文案，然后调用 `seto_choose_keep 10`：
   ```
   - 检测到已有配置
   -   音量+ 保留配置（默认，10 秒后自动选择）
   -   音量- 恢复默认配置
   ```
   英文：`Existing config found` / `Vol+ keep config (default, auto in 10s)` / `Vol- reset to defaults`
3. **保留**：对 `配置.prop` 执行 `seto_migrate_config 旧 $MODPATH/配置.prop $MODPATH/配置.prop.new`，再 `mv` 覆盖，`dropped:` 行通过 `ui_print` 打出来。附属文件 `无温控应用.prop`、`旁路充电配置.prop`、`分应用调速.prop`、`旁路充电名单.prop`（以 Task 1 基线确认的位置为准）从旧模块目录原样复制。同时把迁移后的 `配置.prop` 写一份到 `/data/adb/SetoSkins/`。
4. **重置**：`rm -f /data/adb/SetoSkins/*.prop`，不复制任何旧文件，**也不生成** `/data/adb/service.d/seto_restore_config.sh`，否则开机后它会把旧的附属文件又拷回来。
5. 上游原来的 `rm -f "$PERSISTENT_DIR/配置.prop"` 删掉。

`customize.sh` 在 `$MODPATH` 解压完成后执行，所以用 `. "$MODPATH/lib/config_migrate.sh"` 引入即可。

- [ ] **Step 6: 真机验证**

- 默认路径：设备上先恢复 Z2.5 的备份配置（`cp /sdcard/seto_z25_backup/配置.prop /data/adb/modules/SetoSkins/`），然后安装、不碰按键。Expected：安装日志里有 `dropped: 快充模式`，重启后 `/data/adb/modules/SetoSkins/配置.prop` 里有 `跳电修复模式=true`。
- 重置路径：**需要用户在场按音量-**，执行时请用户配合。Expected：`跳电修复模式=false`（模板默认值），`/data/adb/SetoSkins/` 下没有 `.prop`，`/data/adb/service.d/seto_restore_config.sh` 不存在。

- [ ] **Step 7: 提交**

`feat: 安装时音量键选择保留配置(默认保留), 旧键名自动迁移`

---

### Task 5: 恢复 WebUI，拆出纯逻辑，热重载接入 lib

**Files:**
- Restore: `SetoSkins/webroot/index.html`、`SetoSkins/action.sh`（都取自 `git show 8a2f7b8^:<路径>`）
- Create: `SetoSkins/webroot/js/config.js`、`tests/webui/config.test.js`
- Modify: `SetoSkins/customize.sh`（加回 `8a2f7b8` 删掉的「KSU-specific Setup」权限段）、`.github/workflows/build.yml`（加回 `chmod 755 action.sh`）、`SetoSkins/system/Seto_description.sh`（简介文案改回带「使用WebUI配置」）

**Interfaces:**
- Consumes: Task 3 的 `sh $modDir/lib/seto_launch.sh restart $modDir`
- Produces（`webroot/js/config.js`）：
  - `parseConfig(text: string) -> Object<string,string>`：取第一个 `=` 之后的全部内容作为值；跳过 `#` 开头的行和空行
  - `applyConfigValues(originalText: string, values: Object<string,string>) -> string`：按原文逐行替换已有键的值，注释、顺序、空行保留；原文里没有的键追加到末尾；输出以 `\n` 结尾

- [ ] **Step 1: 写测试 `tests/webui/config.test.js`**

- `parseConfig takes everything after first '='`：`"a=1=2"` 解析为 `{a:"1=2"}`
- `parseConfig skips comments and blanks`
- `applyConfigValues keeps empty and '=' values`：`{一限温度阈值:"", 最大电流数:"1=2"}` 原样写回
- `applyConfigValues preserves comments and order`：用上游模板做输入，替换一个值，结果和原文只差那一行
- `applyConfigValues appends unknown keys`
- `applyConfigValues handles missing trailing newline`：输入用 Z2.5 的 fixture（`tests/fixtures/z25_配置.prop`）

- [ ] **Step 2: 运行，确认失败**

Run: `node --test tests/webui/`
Expected: FAIL，报 `Cannot find module`

- [ ] **Step 3: 实现 `config.js`，并改 `index.html`**

- `index.html` 里的 `parseConfig` 和 `serializeConfig` 删掉，改用 `<script src="js/config.js">`
- `loadConfig` 把原文保存到 `configText`；`saveAndApply` 改用 `applyConfigValues(configText, configData)`。不再用 `serializeConfig` 整体重写，这样上游写在配置文件里的说明注释不会丢
- 热重载那串 `pkill` / `nohup` 换成 `sh "<modDir>/lib/seto_launch.sh" restart "<modDir>"`。原来的 `2>&1 &;` 语法错误随这处替换一起消失
- 文件路径保持不变：仍然写 `<modDir>/配置.prop` 和 `/data/adb/SetoSkins/配置.prop`

- [ ] **Step 4: 运行，确认通过**

Run: `node --test tests/webui/ && bash tests/lint.sh`
Expected: 全部 PASS

- [ ] **Step 5: 真机冒烟**

安装后用 Magisk 的 action 按钮或 KSU WebUI Standalone 打开 WebUI，切一个开关，然后保存。
Expected：`配置.prop` 只有这一行变了（拉下来 `diff` 确认），注释都还在；`ps -A | grep Seto` 里进程都在，并且是刚重启过的（PID 变了）

- [ ] **Step 6: 提交**

`feat: 恢复 WebUI (取上游最后一版), 保存保留配置注释, 热重载复用 lib/seto_launch.sh`

---

### Task 6: WebUI 配置项对齐上游 + 冲突提示

**Files:**
- Create: `SetoSkins/webroot/js/schema.js`、`tests/webui/validate.test.js`
- Modify: `SetoSkins/webroot/js/config.js`（加 `validateConfig`）、`SetoSkins/webroot/index.html`（删内联的 `CONFIG_LAYOUT`，改从 schema.js 读；更新四语文案；保存前弹出冲突提示）

**Interfaces:**
- Produces:
  - `CONFIG_LAYOUT`（schema.js）：结构沿用原来的 `{section, items:[{key,type,children?,options?}]}`，新增 `type:"select"`，带 `options:["黑名单","白名单"]`
  - `validateConfig(config, bypass) -> Array<{level:"error"|"warn", code:string, keys:string[]}>`（config.js）
- 配置项改动（以上游 `SetoSkins/配置.prop` 为准）：
  - `sec.thermal`：`温控空文件挂载`、`还原性能模式温控`、`还原均衡模式温控`、`系统均衡式性能温控`、`游戏均衡式性能温控`、`默认温控强制高刷`、`跳电修复模式`
  - `开启充电调速` → `充电调速`；`锁屏限制电流` → `息屏限制电流`
  - 删掉 `均衡式性能温控`、`指定应用无温控`；新增 `无温控应用`（toggle），它的 children 是 `黑白名单`（select），外加原有的应用列表 textarea
- `validateConfig` 的 `code` 与触发条件（照抄上游 `Seto_fuckthermal.sh` 和 `service.sh` 的规则）：
  - `thermal_with_empty_mount`（error）：四个还原类选项（`还原性能模式温控 还原均衡模式温控 游戏均衡式性能温控 系统均衡式性能温控`）至少一个为 true，且 `温控空文件挂载=true`
  - `thermal_restore_multi`（error）：四个里有两个以上为 true，并且不满足「恰好两个，其中一个是 `游戏均衡式性能温控`，另一个是 `还原性能模式温控` 或 `还原均衡模式温控`」
  - `charge_conflict`（error）：Task 3 冲突计数 ≥ 2；`keys` 列出参与计数的键
  - `jump_fix_with_empty_mount`（warn）：`跳电修复模式=true` 且 `温控空文件挂载=true`

- [ ] **Step 1: 写测试 `tests/webui/validate.test.js`**

每个 code 至少一个触发用例、一个不触发用例。另外两个边界用例：
- `游戏均衡式性能温控=true` 加 `还原均衡模式温控=true` → 不报 `thermal_restore_multi`
- `bypass` 为 `{}` 时，只统计 config 里的键

- [ ] **Step 2: 运行，确认失败**

Run: `node --test tests/webui/validate.test.js`
Expected: FAIL，报 `validateConfig is not a function`

- [ ] **Step 3: 实现 `schema.js`、`validateConfig`，`index.html` 接入**

保存时，`validateConfig` 返回了 error，就用页内对话框列出「以下选项会被模块忽略」以及相关键名，提供「仍然保存」和「返回修改」两个按钮。**不能用** `window.confirm`。`validateConfig` 需要的 `bypass` 由 `loadConfig` 顺带读 `旁路充电配置.prop` 得到。新文案的四种语言写进 `LANGS`。

- [ ] **Step 4: 运行，确认通过**

Run: `node --test tests/webui/ && bash tests/lint.sh`
Expected: 全部 PASS

- [ ] **Step 5: 真机冒烟**

WebUI 里同时打开 `还原性能模式温控` 和 `温控空文件挂载` → 保存时出现提示；选「返回修改」，配置文件不变。再打开 `充电调速` 加 `亮息屏调速` → 出现 `charge_conflict` 提示。

- [ ] **Step 6: 提交**

`feat(webui): 配置项对齐上游 Z3, 保存前提示会被忽略的冲突选项`

---

### Task 7: WebUI 附属配置编辑页

**Files:**
- Create: `SetoSkins/webroot/js/sidefiles.js`、`tests/webui/sidefiles.test.js`
- Modify: `SetoSkins/webroot/js/schema.js`（加 `SIDE_FILES`）、`SetoSkins/webroot/index.html`（新增「附属配置」页签）

**Interfaces:**
- Consumes: Task 1 基线文档里确认的各文件实际路径；Task 5 的 `parseConfig` / `applyConfigValues`
- Produces:
  - `SIDE_FILES`：`[{id, path, template, kind}]`，`path` 相对模块根，`template` 相对模块根、指向 `system/cloud/` 下的默认文件；`kind` 取值 `"kv"` / `"pkglist"` / `"pkgcurrent"`
    - `旁路充电配置.prop`：`kv`，字段 `全局旁路`（toggle）、`全局到达温度`、`全局恢复温度`、`分应用旁路`（toggle）、`应用到达温度`、`应用恢复温度`、`最大电流数`、`电量达到以下时关闭旁路充电`
    - `分应用调速.prop`：`pkgcurrent`，每行 `<包名> <电流µA>`
    - `旁路充电名单.prop`：`pkglist`
    - `无温控应用.prop`：`pkglist`（Task 6 的 textarea 迁到这里统一管理）
  - `parsePkgCurrent(text) -> Array<{pkg:string, current:string}>` / `serializePkgCurrent(rows) -> string`
  - `parsePkgList(text) -> string[]` / `serializePkgList(list) -> string`（跳过 `#` 行和空行，去重，保留顺序）
  - `validatePkgCurrent(rows) -> Array<{row:number, code:"bad_pkg"|"bad_current"}>`：包名匹配 `^[A-Za-z][\w]*(\.[A-Za-z][\w]*)+$`，电流必须是正整数
  - `loadSideFile(execCmd, modDir, spec) -> Promise<string>`：先 `cat <path>`；读不到或为空就 `cat <template>`；两个都读不到返回 `""`，不抛异常

- [ ] **Step 1: 写测试 `tests/webui/sidefiles.test.js`**

- `parsePkgCurrent round trip`：输入 `"com.miui.home 50000000\n"`，解析后再序列化，结果和输入相等
- `parsePkgList skips comment`：`"#填包名\ncom.a.b\ncom.a.b\n"` 解析为 `["com.a.b"]`
- `validatePkgCurrent flags bad rows`：`{pkg:"abc", current:"x"}` 同时报 `bad_pkg` 和 `bad_current`
- `loadSideFile falls back to template`：execCmd 桩成「第一次 cat 返回 errno 1，第二次返回模板内容」→ 得到模板内容
- `loadSideFile returns empty when both missing`

- [ ] **Step 2: 运行，确认失败**

Run: `node --test tests/webui/sidefiles.test.js`
Expected: FAIL

- [ ] **Step 3: 实现 `sidefiles.js`，加 `SIDE_FILES`，`index.html` 加页签**

- `kv` 类型复用 Task 5 的 `applyConfigValues` 写回，保留原有注释
- `pkglist` 用 textarea，每行一个包名
- `pkgcurrent` 用两列表格，可以增删行
- 保存逻辑：每个附属文件都写进模块根和 `/data/adb/SetoSkins/`（和 `配置.prop` 一样做持久化），写完调用一次 `seto_launch.sh restart`。`validatePkgCurrent` 有问题时标红对应行，并禁止保存

- [ ] **Step 4: 运行，确认通过**

Run: `node --test tests/webui/ && bash tests/lint.sh`
Expected: 全部 PASS

- [ ] **Step 5: 真机冒烟**

- 在 WebUI 里给 `分应用调速.prop` 加一行 `com.android.settings 1000000` → 文件内容正确；打开设置 App 充电时，电流被限到约 1A（`cat /sys/class/power_supply/battery/current_now`）
- 删掉设备上的 `旁路充电名单.prop`，再打开 WebUI → 编辑页显示模板内容、没有报错；保存后文件被重新创建

- [ ] **Step 6: 提交**

`feat(webui): 新增附属配置编辑页 (旁路充电/分应用调速/名单)`

---

### Task 8: 发布准备

**Files:**
- Modify: `SetoSkins.json`、`SetoSkins.md`、`README.md`（如果里面提到 WebUI 或配置路径）

- [ ] **Step 1: 版本号**

`SetoSkins.json` 改为 `version: "Z3.1"`、`versionCode: 3100`，`zipUrl` 和 `changelog` 指向 MrZhongzq 的 fork。versionCode 必须大于上游的 3000，否则从上游 Z3.0 切过来会被当成降级。**执行前先和用户确认这个版本号。**

- [ ] **Step 2: `SetoSkins.md` 顶部新增 Z3.1 条目**

沿用 Z2.5 条目的写法，内容包括：合并上游 Z3（概述上游的主要变化：二进制化、旁路充电、无温控应用黑白名单、HyperOS 刷新守护）、保留并升级 WebUI、安装时选择保留配置、外围路径修复。

- [ ] **Step 3: 全量回归**

Run: `bash tests/lint.sh && bash tests/test_launch.sh && bash tests/test_migrate.sh && node --test tests/webui/`
Expected: 全部 PASS
然后在真机上用 `python tests/build_local.py Z3.1 3100` 打包，从 Z2.5 备份状态安装，走 Task 4 Step 6 的默认路径，最后跑 `check_paths.sh` 的四项。

- [ ] **Step 4: 提交**

`release: Z3.1`。不打 tag、不 push，等用户决定。
