#!/system/bin/sh
# 在设备上以 root 运行: sh check_paths.sh <logd|game|millet|map|camera|empty|all>
# 每项: 备份配置 -> 改开关 -> 直接执行 Seto_fuckthermal.sh -> 断言 -> 还原配置并再跑一次清理。
# 不重启: 这些断言都是脚本执行的直接结果; 温控空文件挂载会挂载 vendor 覆盖,
# 必须在下次重启前清掉, 所以绝不能让它带着 true 重启。
ROOT=/data/adb/modules/SetoSkins
CFG=$ROOT/配置.prop
FT=$ROOT/system/Seto_fuckthermal.sh
TC=/data/vendor/thermal/config
rc=0

pass() { echo "PASS $1"; }
fail() { echo "FAIL $1: $2"; rc=1; }
set_key() { sed -i "s|^$1=.*|$1=$2|" "$CFG"; grep -q "^$1=$2\$" "$CFG" || echo "WARN cannot set $1"; }
run_ft() { sh "$FT" >/dev/null 2>&1; }

backup() {
	cp -f "$CFG" /data/local/tmp/seto_cfg.bak
	cp -f "$ROOT/system.prop" /data/local/tmp/seto_rootprop.bak 2>/dev/null || rm -f /data/local/tmp/seto_rootprop.bak
	[ -e /data/adb/post-fs-data.d/post-fs-data.sh ] && had_pfd=1 || had_pfd=0
}
restore() {
	cp -f /data/local/tmp/seto_cfg.bak "$CFG"
	# 关闭类开关显式置 false 再跑一次, 让脚本自己清理产物
	set_key 关闭logd false; set_key 温控空文件挂载 false
	run_ft
	cp -f /data/local/tmp/seto_cfg.bak "$CFG"
	if [ -f /data/local/tmp/seto_rootprop.bak ]; then cp -f /data/local/tmp/seto_rootprop.bak "$ROOT/system.prop"; else rm -f "$ROOT/system.prop"; fi
	[ "$had_pfd" = 0 ] && rm -f /data/adb/post-fs-data.d/post-fs-data.sh
}

check_logd() {
	set_key 关闭logd true; run_ft
	grep -q '^persist.logd.limit=OFF' "$ROOT/system.prop" 2>/dev/null || fail logd_prop "root system.prop lacks persist.logd.limit=OFF"
	grep -q 'persist.logd.limit' "$ROOT/system/system.prop" 2>/dev/null && fail logd_prop "logd props written to system/system.prop"
	set_key 关闭logd false; run_ft
	grep -q 'persist.logd' "$ROOT/system.prop" 2>/dev/null && fail logd_off "logd props remain after 关闭logd=false"
	[ -e "$ROOT/system/Seto_log.sh" ] && fail logd_off "system/Seto_log.sh remains after 关闭logd=false"
	[ -e "$ROOT/system/vendor/bin/tcpdump" ] && fail logd_off "system/vendor/bin/tcpdump remains"
	# 关闭时要停掉正在跑的 Seto_log.sh (每 5 分钟杀一次 logd)。用同名的 sleep 占位, 不在手机上真跑它
	mkdir -p /data/local/tmp/seto_stub
	printf 'while :; do sleep 1; done\n' >/data/local/tmp/seto_stub/Seto_log.sh
	sh /data/local/tmp/seto_stub/Seto_log.sh >/dev/null 2>&1 &
	sleep 1
	set_key 关闭logd false; run_ft
	pgrep -f Seto_log.sh >/dev/null && { fail logd_off "Seto_log.sh still running after 关闭logd=false"; pkill -f Seto_log.sh; }
	rm -rf /data/local/tmp/seto_stub
	[ "$rc" = 0 ] && pass logd
}

check_game() {
	set_key 加快部分游戏启动速度 true; run_ft
	grep -q '^debug.game.video.speed=true' "$ROOT/system.prop" 2>/dev/null && pass game || fail game "root system.prop lacks debug.game.video.speed=true"
}

check_millet() {
	set_key 关闭millet true; run_ft
	if [ -f /data/adb/post-fs-data.d/post-fs-data.sh ] && [ -f "$ROOT/system/cloud/post-fs-data.sh" ]; then pass millet
	else fail millet "pfd=$( [ -f /data/adb/post-fs-data.d/post-fs-data.sh ] && echo y || echo n) src=$( [ -f "$ROOT/system/cloud/post-fs-data.sh" ] && echo y || echo n)"; fi
}

check_map() {
	run_ft
	bad=$(ls "$TC" | grep -E '^thermal-(map.*|region-map|odm-map)\.conf$|chg-only')
	[ -z "$bad" ] && pass map || fail map "overwritten: $(echo $bad)"
}

check_camera() {
	set_key 关闭相机温控 false; set_key 关闭录制温控 false; run_ft
	bad=$(ls "$TC" | grep -E 'camera|-4k\.conf$|-8k\.conf$')
	[ -z "$bad" ] && pass camera || fail camera "present with toggles off: $(echo $bad)"
}

check_empty() {
	# 上游设计: 跳电修复会清空 vendor/etc, 两者不能同开 (WebUI 有提示)
	set_key 跳电修复模式 false; set_key 温控空文件挂载 true; run_ft
	[ -f "$ROOT/system/vendor/etc/mi_thermal_break.cfg" ] && pass empty_copy || fail empty_copy "cloud/vendor/etc not copied"
}

# 跳电修复模式: 除排除的档位外, 每个档位都应是跳电修复配置 (Z2.5 的行为; 上游只换 normal)
check_jump() {
	set_key 跳电修复模式 true; run_ft
	if [ -f /system/vendor/odm/etc/thermal-normal.conf ]; then src=/odm/etc; else src=/vendor/etc; fi
	want=$ROOT/system/cloud/thermal/thermal-normal.conf
	miss=""; n=0
	for f in $src/thermal-*.conf; do
		name=${f##*/}
		case "$name" in
		thermal-map*.conf | thermal-region-map.conf | thermal-odm-map.conf | thermal-engine*.conf | thermal-backup.conf | *camera*.conf | *-4k.conf | *-8k.conf | *chg-only*.conf) continue ;;
		esac
		n=$((n + 1))
		cmp -s "$want" "$TC/$name" || miss="$miss $name"
	done
	[ -z "$miss" ] && pass "jump ($n profiles)" || fail jump "not jump-fix config:$(echo $miss | wc -w)/$n e.g.$(echo $miss | cut -d' ' -f1-3)"
}

# 开机/热重载时只重启一次 mi_thermald, 起来后写一次 sconfig=1, 之后不再碰
check_thermald() {
	run_ft
	sc=$(cat /sys/class/thermal/thermal_message/sconfig 2>/dev/null)
	p1=$(pidof mi_thermald | tr ' ' '\n' | sort | tr '\n' ' ')
	sleep 30
	p2=$(pidof mi_thermald | tr ' ' '\n' | sort | tr '\n' ' ')
	[ "$sc" = 1 ] || fail thermald "sconfig=$sc after run (want 1)"
	[ "$p1" = "$p2" ] || fail thermald "mi_thermald restarted within 30s: [$p1] -> [$p2]"
	[ "$sc" = 1 ] && [ "$p1" = "$p2" ] && pass thermald
}

items=$1; [ "$items" = all ] && items="logd game millet map camera empty jump thermald"
[ -n "$items" ] || { echo "usage: $0 <logd|game|millet|map|camera|empty|jump|thermald|all>"; exit 2; }
for it in $items; do
	backup; "check_$it"; restore
done
exit $rc
