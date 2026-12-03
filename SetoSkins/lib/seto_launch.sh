#!/system/bin/sh
# Seto 后台程序的启动/停止逻辑, 由 service.sh (开机) 和 WebUI (热重载) 共用。
#
# 作为函数库:  . <模块根>/lib/seto_launch.sh; seto_launch_all <模块根>
# 直接执行:    sh <模块根>/lib/seto_launch.sh restart <模块根>
#
# 注意: 本文件不能放在 system/ 顶层, service.sh 会把 system/*.sh 全部当后台脚本执行。

SETO_SH=${SETO_SH:-/system/bin/sh}
# 调速类开关同开两个及以上时会互相冲突的二进制
SETO_CONFLICT_BINS="SetoCharge Seto_temp_threshold SetoSpecificApp SetoSpecificCurrent SetoStop Seto_bypass"

# <键> <文件>: 打印第一个匹配行 = 之后的值
seto_prop_value() {
	grep -E "^$1=" "$2" 2>/dev/null | head -n 1 | sed 's/^[^=]*=//'
}

# <模块根>: 打印值恰好为 true 的调速类/旁路开关个数
seto_conflict_count() {
	local root=$1 n=0 key
	for key in 修改最大电流数 充电调速 自定义阶梯模式 亮息屏调速 当电流低于阈值执行停充 分应用调速 无温控应用; do
		[ "$(seto_prop_value "$key" "$root/配置.prop")" = "true" ] && n=$((n + 1))
	done
	for key in 全局旁路 分应用旁路 闭环旁路; do
		[ "$(seto_prop_value "$key" "$root/旁路充电配置.prop")" = "true" ] && n=$((n + 1))
	done
	echo "$n"
}

# <模块根>: 启动 system/Seto* 二进制。排除 *.sh 和 SetoLog (由 service.sh 按「开启充电Log」单独启动);
# 冲突计数 >= 2 时跳过 SETO_CONFLICT_BINS
seto_launch_bins() {
	local root=$1 skip="" bin
	[ "$(seto_conflict_count "$root")" -ge 2 ] && skip=$SETO_CONFLICT_BINS
	for bin in "$root"/system/Seto*; do
		[ -f "$bin" ] || continue
		case "$bin" in *.sh | */SetoLog) continue ;; esac
		case " $skip " in *" ${bin##*/} "*) continue ;; esac
		nohup "$bin" >/dev/null 2>&1 &
	done
}

# <模块根>: 启动 system/*.sh
seto_launch_scripts() {
	local root=$1 script
	for script in "$root"/system/*.sh; do
		[ -f "$script" ] || continue
		nohup "$SETO_SH" "$script" >/dev/null 2>&1 &
	done
}

seto_launch_all() {
	seto_launch_bins "$1"
	seto_launch_scripts "$1"
}

# <模块根>: 停掉 seto_launch_all 启动的所有进程; SetoLog 不动 (充电日志跨热重载保持)
seto_stop_all() {
	local p
	for p in Seto_fuckthermal Seto_desc $SETO_CONFLICT_BINS; do
		pkill -f "$p" 2>/dev/null
	done
	# system/ 下其它 .sh 后台脚本也一并停掉
	for p in "$1"/system/*.sh; do
		[ -f "$p" ] && pkill -f "${p##*/}" 2>/dev/null
	done
	return 0
}

seto_restart() {
	seto_stop_all "$1"
	sleep 1
	seto_launch_all "$1"
}

case "${0##*/}" in
seto_launch.sh)
	if [ "$1" = restart ] && [ -n "$2" ]; then
		seto_restart "$2"
	else
		echo "usage: sh seto_launch.sh restart <模块根>" >&2
		exit 2
	fi
	;;
esac
