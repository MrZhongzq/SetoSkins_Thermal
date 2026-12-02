#!/system/bin/sh
# 在设备上以 root 后台运行: 每秒记录 Seto_desc 的行为, 默认 20 分钟
# 输出 /data/local/tmp/descmon/log.txt, 每行:
# 时间 mtime 亮度 前台管理器 usb pid 线程 cpu_ticks 子进程数 mi_thermald | 简介
R=/data/adb/modules/SetoSkins
C=/data/local/tmp/descmon; rm -rf $C; mkdir -p $C
DUR=${1:-1200}
HIDDEN=$(magisk --sqlite "SELECT value FROM strings WHERE key='requester'" 2>/dev/null | sed 's/.*value=//')
MGR="com.topjohnwu.magisk|me.weishu.kernelsu|com.sukisu.ultra|com.rifsxd.ksunext|me.bmax.apatch${HIDDEN:+|$HIDDEN}"
echo "# start $(date '+%F %T') managers=$MGR" >$C/log.txt
i=0
while [ $i -lt $DUR ]; do
	P=$(pidof Seto_desc)
	mt=$(stat -c %Y $R/module.prop)
	bl=$(cat /sys/class/backlight/*/brightness 2>/dev/null | head -n1)
	fg=0
	for p in $(cat /dev/cpuset/top-app/cgroup.procs 2>/dev/null); do
		tr '\0' '\n' </proc/$p/cmdline 2>/dev/null | head -n1 | grep -qE "^($MGR)(:|$)" && fg=1
	done
	if [ -n "$P" ]; then
		th=$(ls /proc/$P/task | wc -l)
		cpu=$(awk '{print $14+$15}' /proc/$P/stat)
		kids=$(ps -A -o PPID | grep -cx " *$P")
	else
		th=-; cpu=-; kids=-
	fi
	desc=$(grep -m1 '^description=' $R/module.prop | cut -d= -f2-)
	echo "$(date +%T) mt=$mt bl=$bl fg=$fg usb=$(cat /sys/class/power_supply/usb/online) pid=$P th=$th cpu=$cpu kids=$kids thermald=$(pidof mi_thermald | tr ' ' ,) | $desc" >>$C/log.txt
	i=$((i + 1))
	sleep 1
done
echo "# end $(date '+%F %T')" >>$C/log.txt
