#!/system/bin/sh
# 在设备上以 root 运行: 闭环旁路的自动检查 (不需要用户操作)
# 1) 连续两次热重载后只有一个 Seto_bypass
# 2) 只开闭环旁路时, 其它闭源充电程序不常驻
# 3) 异常恢复: kill -9 后放一个状态文件, 再启动应恢复权限并删除状态文件。
#    状态文件里的 FCC 用当前值 (不改变充电电流), 只用权限位来观察是否恢复
R=/data/adb/modules/SetoSkins
F=/sys/class/power_supply/battery/constant_charge_current
S=/data/adb/SetoSkins/bypass_state
rc=0
pass() { echo "PASS $1"; }
fail() { echo "FAIL $1: $2"; rc=1; }

sh $R/lib/seto_launch.sh restart $R
sh $R/lib/seto_launch.sh restart $R
sleep 4
n=$(pidof Seto_bypass | wc -w)
[ "$n" = 1 ] && pass single_instance || fail single_instance "n=$n"

sleep 3
others=""
for p in SetoCharge Seto_temp_threshold SetoStop SetoSpecificApp SetoSpecificCurrent; do
	pidof $p >/dev/null && others="$others $p"
done
[ -z "$others" ] && pass others_not_resident || fail others_not_resident "running:$others"

# 3) 异常恢复
if [ "$(cat /dev/seto_bypass 2>/dev/null)" = 1 ]; then
	echo "SKIP recover: 正在旁路中, 不打断"
else
	fcc=$(cat $F); mode=$(stat -c %a $F)
	kill -9 $(pidof Seto_bypass) 2>/dev/null
	chmod 644 $F
	printf '%s %s\n' "$fcc" "$mode" >$S
	nohup $R/system/Seto_bypass >/dev/null 2>&1 &
	sleep 3
	m2=$(stat -c %a $F)
	if [ "$m2" = "$mode" ] && [ ! -e $S ] && [ "$(cat $F)" = "$fcc" ]; then
		pass recover_state
	else
		fail recover_state "mode=$m2 (want $mode) state_exists=$([ -e $S ] && echo y || echo n) fcc=$(cat $F) (want $fcc)"
		chmod "$mode" $F; rm -f $S
	fi
	tail -2 $R/bypass.log
fi
n=$(pidof Seto_bypass | wc -w)
[ "$n" = 1 ] && pass still_single || fail still_single "n=$n"
exit $rc
