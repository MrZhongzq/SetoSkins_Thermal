#!/system/bin/sh
# 在设备上以 root 后台运行: 每 2 秒记录闭环旁路的现场, 默认 40 分钟
# 输出 /data/local/tmp/bypassmon/log.txt
# 用法: nohup sh monitor_bypass.sh [秒数] >/dev/null 2>&1 &
C=/data/local/tmp/bypassmon; rm -rf $C; mkdir -p $C
DUR=${1:-2400}
B=/sys/class/power_supply/battery; U=/sys/class/power_supply/usb; Q=/sys/class/qcom-battery
F=$B/constant_charge_current
g() { head -c 24 "$1" 2>/dev/null | tr -d '\n'; }
others() { # 只开闭环旁路时, 这些闭源充电程序不应常驻
	for p in SetoCharge Seto_temp_threshold SetoStop SetoSpecificApp SetoSpecificCurrent; do
		pidof $p >/dev/null && printf '%s,' $p
	done
}
echo "# start $(date '+%F %T')" >$C/log.txt
end=$(( $(date +%s) + DUR ))
while [ "$(date +%s)" -lt "$end" ]; do
	echo "$(date +%T) pid=$(pidof Seto_bypass) fcc=$(g $F) mode=$(stat -c %a $F) ccl=$(g $B/charge_control_limit) i=$(g $B/current_now) cp=$(g $Q/bq2597x_bus_current)+$(g $Q/bq2597x_slave_bus_current) cpV=$(g $Q/bq2597x_bus_voltage) usbV=$(g $U/voltage_now) type=$(g $Q/real_type) bt=$(g $B/temp) soc=$(g $B/capacity) online=$(g $U/online) flag=$(g /dev/seto_bypass) scene=$(g /dev/bypass) others=$(others)" >>$C/log.txt
	sleep 2
done
echo "# end $(date '+%F %T')" >>$C/log.txt
