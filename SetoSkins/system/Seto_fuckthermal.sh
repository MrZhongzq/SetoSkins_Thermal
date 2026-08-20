#!/system/bin/sh
# 本脚本位于 <模块根>/system/ 下。MODDIR 必须回退一级指向模块根,
# 否则 $MODDIR/配置.prop 不存在, show_value 全部返回空, 所有开关判断失效。
SCRIPT_DIR=${0%/*}
MODDIR=${SCRIPT_DIR%/*}

alias sh='/system/bin/sh'

# 后续多处 cp 直接写入这两个 overlay 目录, 先确保存在
mkdir -p "$MODDIR/system/vendor/etc" "$MODDIR/system/vendor/odm/etc"
var_device=$(getprop ro.product.device)
status=$(cat /sys/class/power_supply/battery/status)
capacity=$(cat /sys/class/power_supply/battery/capacity)
temp=$(expr $(cat /sys/class/power_supply/battery/temp) / 10)
ChargemA=$(expr $(cat /sys/class/power_supply/battery/current_now) / -1000)
a=$(getprop ro.system.build.version.release)
mv $MODDIR/执行作者主页.sh $MODDIR/乱七八糟/执行作者主页.sh 2>/dev/null
file1=$MODDIR/配置.prop
file2=$(ls /sys/class/power_supply/battery/*charge_current /sys/class/power_supply/battery/current_max /sys/class/power_supply/battery/thermal_input_current 2>>/dev/null | tr -d '\n')
file3=$(ls /sys/class/power_supply/*/constant_charge_current_max /sys/class/power_supply/*/fast_charge_current /sys/class/power_supply/*/thermal_input_current 2>/dev/null |tr -d ' ')
show_value() {
	value=$1
	file=$MODDIR/配置.prop
	cat "${file}" | grep -E "(^$value=)" | sed '/^#/d;/^[[:space:]]*$/d;s/.*=//g' | sed 's/，/,/g;s/——/-/g;s/：/:/g' | head -n 1
}

##########################
# 按设备上真实存在的档位枚举覆盖, 而不是硬编码清单。
#
# mi_thermald 会按 sconfig 切换档位, 优先读 /data/vendor/thermal/config/<档位>.conf,
# 缺失才回落到 /odm/etc 或 /vendor/etc 的原厂文件。硬编码清单一旦漏掉某个档位,
# 系统切过去就是满血原厂温控 —— 实测 23116PN5BC / HyperOS 3.0 上:
#   sconfig=1  huanji     sconfig=5  phone      sconfig=9  arvr
#   sconfig=10 navigation sconfig=14 videochat
# 这几个老清单里都没有; 新增的 thermal-hp-*(性能模式) / thermal-n2t-* 同理。
##########################
cover_thermal_profiles() {
	# $1 = normal 系档位用的配置; $2 = 其余档位用的配置
	local normal_conf="$1" other_conf="$2" dir f name payload
	for dir in /odm/etc /vendor/odm/etc /system/vendor/odm/etc /vendor/etc /system/vendor/etc; do
		[ -d "$dir" ] || continue
		for f in "$dir"/thermal-*.conf; do
			[ -f "$f" ] || continue
			name=${f##*/}
			case "$name" in
			# 档位映射表和非 MIUI 格式的文件, 覆盖了会让 mi_thermald 找不到档位
			thermal-map*.conf | thermal-region-map.conf | thermal-odm-map.conf | thermal-engine*.conf | thermal-backup.conf)
				continue ;;
			# 由「关闭相机温控」「关闭录制温控」两个开关单独管
			*camera*.conf | *-4k.conf | *-8k.conf)
				continue ;;
			# 充电专用档位, 保持原厂, 否则边充边玩会失去充电过热保护
			*chg-only*.conf)
				continue ;;
			esac
			case "$name" in
			*normal*.conf) payload="$normal_conf" ;;
			*) payload="$other_conf" ;;
			esac
			[ -f "$payload" ] && cp -f "$payload" "/data/vendor/thermal/config/$name"
		done
	done
}
	rm -rf /data/vendor/thermal/config/*
chattr -R -i -a /data/vendor/thermal/
#云端
if [ "$(show_value '均衡式性能温控')" = "false" ]; then
	if [ "$(show_value '跳电修复模式')" = "false" ]; then
		if [ "$(show_value '还原性能模式温控')" = "false" ]; then
		if [ -f "/system/vendor/odm/etc/thermal-normal.conf" ];then
		if [ -d /data/adb/ksu ] || [ -f /data/adb/magisk/Delta.prop ]; then
					mkdir -p $MODDIR/system/vendor/odm/etc/
						cp -f "$MODDIR/system/cloud/thermal/thermal-cnormal.conf" "$MODDIR/system/vendor/odm/etc/thermal-normal.conf"
							cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "$MODDIR/system/vendor/odm/etc/thermal-thermal-highfps.conf"
								cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "$MODDIR/system/vendor/odm/etc/thermal-thermal-cclassvideo.conf"
			cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "$MODDIR/system/vendor/odm/etc/thermal-class0.conf"
			cp -f "$MODDIR/system/cloud/thermal/thermal-cnormal.conf" "$MODDIR/system/vendor/odm/etc/thermal-per-normal.conf"
			cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "$MODDIR/system/vendor/odm/etc/thermal-per-class0.conf"
			cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "$MODDIR/system/vendor/odm/etc/thermal-nolimits.conf"
			cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "$MODDIR/system/vendor/odm/etc/thermal-tgame.conf"
			cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "$MODDIR/system/vendor/odm/etc/thermal-mgame.conf"
					cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "$MODDIR/system/vendor/odm/etc/thermal-cgame.conf"
							cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "$MODDIR/system/vendor/odm/etc/thermal-cgame2.conf"
			cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "$MODDIR/system/vendor/odm/etc/thermal-yuanshen.conf"
			cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "$MODDIR/system/vendor/odm/etc/thermal-video.conf"
			cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "$MODDIR/system/vendor/odm/etc/thermal-per-video.conf"
			cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "$MODDIR/system/vendor/odm/etc/thermal-nolimits.conf"
				cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "$MODDIR/system/vendor/odm/etc/thermal-performance-boost-game.conf"
		fi		
				
			
		if [ -f /data/media/0/Android/备份温控（请勿删除）/thermal-cgame.conf ]; then
			cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "/data/vendor/thermal/config/thermal-cgame.conf"
					cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "$MODDIR/system/vendor/etc/thermal-cgame.conf"
					fi
	if [ -f /system/vendor/odm/etc/thermal-cgame.conf ]; then
			cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "/data/vendor/thermal/config/thermal-cgame.conf"
		
						cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "/data/vendor/thermal/config/thermal-cgame2.conf"
			
					fi
						if [ -f /system/vendor/odm/etc/thermal-cclassvideo.conf ]; then
			cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "/data/vendor/thermal/config/thermal-cclassvideo.conf"
					fi
if [ -f /system/vendor/odm/etc/thermal-highfps.conf ]; then
			cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "/data/vendor/thermal/config/thermal-highfps.conf"
					fi
					
			cp -f "$MODDIR/system/cloud/thermal/thermal-cnormal.conf" "/data/vendor/thermal/config/thermal-normal.conf"
			cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "/data/vendor/thermal/config/thermal-class0.conf"
			cp -f "$MODDIR/system/cloud/thermal/thermal-cnormal.conf" "/data/vendor/thermal/config/thermal-per-normal.conf"
			cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "/data/vendor/thermal/config/thermal-per-class0.conf"
			cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "/data/vendor/thermal/config/thermal-nolimits.conf"
			cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "/data/vendor/thermal/config/thermal-tgame.conf"
			cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "/data/vendor/thermal/config/thermal-mgame.conf"
			cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "/data/vendor/thermal/config/thermal-yuanshen.conf"
			cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "/data/vendor/thermal/config/thermal-video.conf"
			cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "/data/vendor/thermal/config/thermal-per-video.conf"
			cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "/data/vendor/thermal/config/thermal-nolimits.conf"
				cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "/data/vendor/thermal/config/thermal-performance-boost-game.conf"
			else
					mkdir -p $MODDIR/system/vendor/etc
			#本地
			cp -f "$MODDIR/system/cloud/thermal/thermal-cnormal.conf" "$MODDIR/system/vendor/etc/thermal-normal.conf"
			cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "$MODDIR/system/vendor/etc/thermal-class0.conf"
			cp -f "$MODDIR/system/cloud/thermal/thermal-cnormal.conf" "$MODDIR/system/vendor/etc/thermal-per-normal.conf"
			cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "$MODDIR/system/vendor/etc/thermal-per-class0.conf"
			cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "$MODDIR/system/vendor/etc/thermal-nolimits.conf"
			cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "$MODDIR/system/vendor/etc/thermal-tgame.conf"
			cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "$MODDIR/system/vendor/etc/thermal-mgame.conf"
			cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "$MODDIR/system/vendor/etc/thermal-yuanshen.conf"
			cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "$MODDIR/system/vendor/etc/thermal-video.conf"
			cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "$MODDIR/system/vendor/etc/thermal-per-video.conf"
			cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "$MODDIR/system/vendor/etc/thermal-nolimits.conf"
					cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "/data/vendor/thermal/config/thermal-highfps.conf"
					fi
			cp -f "$MODDIR/system/cloud/thermal/thermal-cnormal.conf" "/data/vendor/thermal/config/thermal-normal.conf"
			cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "/data/vendor/thermal/config/thermal-class0.conf"
			cp -f "$MODDIR/system/cloud/thermal/thermal-cnormal.conf" "/data/vendor/thermal/config/thermal-per-normal.conf"
			cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "/data/vendor/thermal/config/thermal-per-class0.conf"
			cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "/data/vendor/thermal/config/thermal-nolimits.conf"
			cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "/data/vendor/thermal/config/thermal-tgame.conf"
			cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "/data/vendor/thermal/config/thermal-mgame.conf"
			cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "/data/vendor/thermal/config/thermal-yuanshen.conf"
			cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "/data/vendor/thermal/config/thermal-video.conf"
			cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "/data/vendor/thermal/config/thermal-per-video.conf"
			cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "/data/vendor/thermal/config/thermal-nolimits.conf"
			chmod 777 /sys/class/thermal/thermal_message/sconfig

			# 兜底: 把上面清单没列到的档位一并覆盖
			cover_thermal_profiles "$MODDIR/system/cloud/thermal/thermal-cnormal.conf" "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf"

			case "$var_device" in
			xagapro)
				var_device_trans=l16u
				;;
			star | mars)
				var_device_trans=k1a
				;;
			esac
			if [[ $var_device_trans != "" ]]; then
				#云端
				cp -f "$MODDIR/system/cloud/thermal/thermal-cnormal.conf" "/data/vendor/thermal/config/thermal-per-${var_device_trans}-normal.conf"
				cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "/data/vendor/thermal/config/thermal-per-${var_device_trans}-class0.conf"
				cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "/data/vendor/thermal/config/thermal-${var_device_trans}-nolimits.conf"
				cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "/data/vendor/thermal/config/thermal-${var_device_trans}-tgame.conf"
				cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "/data/vendor/thermal/config/thermal-${var_device_trans}-mgame.conf"
				cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "/data/vendor/thermal/config/thermal-per-${var_device_trans}-video.conf"
				cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "/data/vendor/thermal/config/thermal-${var_device_trans}-video.conf"
				cp -f "$MODDIR/system/cloud/thermal/thermal-cnormal.conf" "/data/vendor/thermal/config/thermal-${var_device_trans}-normal.conf"
				cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "/data/vendor/thermal/config/thermal-${var_device_trans}-class0.conf"
				#本地
				cp -f "$MODDIR/system/cloud/thermal/thermal-cnormal.conf" "$MODDIR/system/vendor/etc/thermal-per-${var_device_trans}-normal.conf"
				cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "$MODDIR/system/vendor/etc/thermal-per-${var_device_trans}-class0.conf"
				cp -f "$MODDIR/system/cloud/thermal/thermal-cnormal.conf" "$MODDIR/system/vendor/etc/thermal-${var_device_trans}-normal.conf"
				cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "$MODDIR/system/vendor/etc/thermal-${var_device_trans}-class0.conf"
				cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "$MODDIR/system/vendor/etc/thermal-${var_device_trans}-nolimits.conf"
				cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "$MODDIR/system/vendor/etc/thermal-${var_device_trans}-tgame.conf"
				cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "$MODDIR/system/vendor/etc/thermal-${var_device_trans}-mgame.conf"
				cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "$MODDIR/system/vendor/etc/thermal-per-${var_device_trans}-video.conf"
				cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "$MODDIR/system/vendor/etc/thermal-${var_device_trans}-video.conf"
		fi
	fi
	
	fi
fi
chmod 777 /sys/class/thermal/thermal_message/sconfig

if [ -f /data/media/0/Android/备份温控（请勿删除）/thermal-normal.conf ]; then
if [ "$(show_value '均衡式性能温控')" = "true" ]; then

		
		rm -rf /data/system/thermal/*mgame.conf
		rm -rf $MODDIR/system/vendor/etc/*mgame.conf
		cp -f /data/media/0/Android/备份温控（请勿删除）/thermal-tgame.conf /data/vendor/thermal/config/thermal-mgame.conf
		cp -f /data/media/0/Android/备份温控（请勿删除）/thermal-tgame.conf $MODDIR/system/vendor/etc/thermal-mgame.conf
				cp -f -f $MODDIR/system/cloud/thermal/thermal-performance.conf /data/vendor/thermal/config/thermal-normal.conf
		cp -f -f $MODDIR/system/cloud/thermal/thermal-performance.conf $MODDIR/system/vendor/etc/thermal-mgame.conf
	
	if [[ $var_device_trans != "" ]]; then
		
		rm -rf /data/system/thermal/*mgame.conf
		rm -rf $MODDIR/system/vendor/etc/*mgame.conf
	
		cp -f -f "$MODDIR/system/cloud/thermal/thermal-performance.conf" "$MODDIR/system/vendor/etc/thermal-${var_device_trans}-normal.conf"
			cp -f -f "$MODDIR/system/cloud/thermal/thermal-performance.conf" "/data/vendor/thermal/config/thermal-${var_device_trans}-normal.conf"
		cp -f "$MODDIR/system/cloud/thermal/thermal-${var_device_trans}-tgame.conf" "/data/vendor/thermal/config/thermal-${var_device_trans}-mgame.conf"
		cp -f "$MODDIR/system/cloud/thermal/thermal-${var_device_trans}-tgame.conf" "$MODDIR/system/vendor/etc/thermal-${var_device_trans}-mgame.conf"
	fi
fi

fi
if [ "$(show_value '关闭录制温控')" = "true" ]; then
	if [ ! -d /data/media/0/Android/备份温控（请勿删除） ]; then
		cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "$MODDIR/system/vendor/odm/etc/thermal-4k.conf"
				cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "$MODDIR/system/vendor/odm/etc/thermal-8k.conf"
		else
	cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "/data/vendor/thermal/config/thermal-4k.conf"
	cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "$MODDIR/system/vendor/etc/thermal-4k.conf"
	cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "/data/vendor/thermal/config/thermal-8k.conf"
	cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "$MODDIR/system/vendor/etc/thermal-8k.conf"
	fi
	if [[ $var_device_trans != "" ]]; then
		cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "/data/vendor/thermal/config/thermal-${var_device_trans}-4k.conf"
		cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "$MODDIR/system/vendor/etc/thermal-${var_device_trans}-4k.conf"
		cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "/data/vendor/thermal/config/thermal-${var_device_trans}-8k.conf"
		cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "$MODDIR/system/vendor/etc/thermal-${var_device_trans}-8k.conf"
	fi
elif
	[ "$(show_value '关闭录制温控')" = "false" ]
then
	rm -rf /data/vendor/thermal/config/*4k.conf
	rm -rf $MODDIR/system/vendor/etc/*4k.conf
		rm -rf $MODDIR/system/vendor/odm/etc/*4k.conf
				rm -rf $MODDIR/system/vendor/odm/etc/*8k.conf
	rm -rf /data/vendor/thermal/config/*8k.conf
	rm -rf $MODDIR/system/vendor/etc/*8k.conf
fi

if [ "$(show_value '关闭相机温控')" = "true" ]; then
	if [ ! -d /data/media/0/Android/备份温控（请勿删除） ]; then
		cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "$MODDIR/system/vendor/odm/etc/thermal-camera.conf"
		else
	cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "/data/vendor/thermal/config/thermal-camera.conf"
	cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "$MODDIR/system/vendor/etc/thermal-camera.conf"
	cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "/data/vendor/thermal/config/thermal-per-camera.conf"
	cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "$MODDIR/system/vendor/etc/thermal-per-camera.conf"
	fi
	if [[ $var_device_trans != "" ]]; then
		cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "/data/vendor/thermal/config/thermal-per-${var_device_trans}-camera.conf"
		cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "$MODDIR/system/vendor/etc/thermal-per-${var_device_trans}-camera.conf"
		cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "/data/vendor/thermal/config/thermal-${var_device_trans}-camera.conf"
		cp -f "$MODDIR/system/cloud/thermal/thermal-per-huanji.conf" "$MODDIR/system/vendor/etc/thermal-${var_device_trans}-camera.conf"
	fi

elif

	[ "$(show_value '关闭相机温控')" = "false" ]
then
	rm -rf /data/vendor/thermal/config/*camera.conf
	rm -rf $MODDIR/system/vendor/etc/*camera.conf
			rm -rf $MODDIR/system/vendor/odm/etc/*camera.conf
fi
function restart_mi_thermald() {
	pkill -9 -f mi_thermald
	pkill -9 -f thermal-engine
	for i in $(which -a thermal-engine); do
		nohup "$i" >/dev/null 2>&1 &
	done
	for i in $(which -a mi_thermald); do
		nohup "$i" >/dev/null 2>&1 &
	done
	killall -15 mi_thermald
	for i in $(which -a mi_thermald); do
		nohup "$i" >/dev/null 2>&1 &
	done
	setprop ctl.restart thermal-engine
	setprop ctl.restart mi_thermald
	setprop ctl.restart thermal_manager
	setprop ctl.restart thermal
}
restart_mi_thermald
if [ "$(show_value '开启修改电流数')" = "true" ]; then
	b=$(grep "最大电流数" "$file1" | cut -c7-)
		[ -n "$file3" ] && echo "$b" >"$file3"
	[ -n "$file2" ] && echo "$b" >"$file2"
fi

if [ "$(show_value '开启修改电流数')" = "false" ]; then
	[ -n "$file2" ] && echo "50000000" >"$file2"
	[ -n "$file3" ] && echo "50000000" >"$file3"
fi

if [ "$(show_value '全局高刷（和dfps冲突）')" = "true" ]; then
	{
		until [[ "$(getprop sys.boot_completed)" == "1" ]]; do
			sleep 1
		done
		sh $MODDIR/system/cloud/Seto_shadow3.sh
	} &
fi

if [ "$(show_value '关闭millet')" = "true" ]; then
	cp -f $MODDIR/system/cloud/post-fs-data.sh /data/adb/post-fs-data.d/post-fs-data.sh
elif
	[ "$(show_value '关闭millet')" = "false" ]
then
	rm -rf /data/adb/post-fs-data.d/post-fs-data.sh
fi

if [ "$(show_value '关闭锁游戏分辨率（记得游戏加速选高质量）')" = "true" ]; then
	rm -rf /data/system/mcd
	touch /data/system/mcd
	chmod 444 /data/system/mcd
	chattr +i /data/system/mcd
fi

if [ -f /data/media/0/Android/备份温控（请勿删除）/thermal-normal.conf ]; then
if [ "$(show_value '还原性能模式温控')" = "true" ]; then
	if [ ! -f /data/media/0/Android/备份温控（请勿删除）/thermal-normal.conf ]; then
		cp -f "$MODDIR/system/cloud/thermal/thermal-performance.conf" "$MODDIR/system/vendor/odm/etc/thermal-normal.conf"
		rm -rf $MODDIR/system/vendor/odm/etc/*per*.conf
	rm -rf $MODDIR/system/vendor/odm/etc/*tgame.conf
	rm -rf $MODDIR/system/vendor/odm/etc/thermal-yuanshen.conf
		fi
	cp -f -f $MODDIR/system/cloud/thermal/thermal-performance.conf $MODDIR/system/vendor/etc/thermal-normal.conf
		cp -f -f $MODDIR/system/cloud/thermal/thermal-performance.conf /data/vendor/thermal/config/thermal-normal.conf
		
	
	rm -rf $MODDIR/system/vendor/etc/*per*.conf
	rm -rf $MODDIR/system/vendor/etc/*tgame.conf
	rm -rf $MODDIR/system/vendor/etc/thermal-yuanshen.conf
	rm -rf /data/vendor/thermal/config/*per*.conf
	rm -rf /data/vendor/thermal/config/*tgame.conf
	rm -rf /data/vendor/thermal/config/thermal-yuanshen.conf
			cp -f /data/media/0/Android/备份温控（请勿删除）/*per*.conf /data/vendor/thermal/config/
				cp -f /data/media/0/Android/备份温控（请勿删除）/*tgame*.conf /data/vendor/thermal/config/
fi
fi
if [ "$(show_value '关闭logd')" = "true" ]; then
	cp -f -r $MODDIR/system/cloud/files/* $MODDIR/system
	touch $MODDIR/system.prop
	echo "persist.logd.limit=OFF\npersist.logd.size=65536\npersist.logd.size.crash=1M\npersist.logd.size.radio=1M\npersist.logd.size.system=1M\nlog.tag.stats_log=OFF\nro.logd.size=64K\nro.logd.size.stats=64K" >$MODDIR/system.prop
elif
	[ "$(show_value '关闭logd')" = "false" ]
then
	rm -rf $MODDIR/system/bin/*log*
	rm -rf $MODDIR/system/etc/init/*log*
	rm -rf $MODDIR/system/vendor/bin/tcpdump
	rm -rf $MODDIR/system/vendor/bin/cnss_diag
	rm -rf $MODDIR/system/vendor/bin/log
	rm -rf $MODDIR/Seto_logd.sh
	sed -i '/log/d' $MODDIR/system.prop
fi

if [ "$(show_value '加快部分游戏启动速度')" = "true" ]; then
	echo "debug.game.video.speed=true\ndebug.game.video.support=true\n" >$MODDIR/system.prop
elif
	[ "$(show_value '加快部分游戏启动速度')" = "false" ]
then
	sed -i '/debug.game.video.speed=true/d' $MODDIR/system.prop
		sed -i '/debug.game.video.support=true/d' $MODDIR/system.prop
fi
if [ "$(show_value '温控空文件挂载')" = "true" ]; then
	mkdir -p $MODDIR/system/vendor/bin $MODDIR/system/vendor/etc $MODDIR/system/bin $MODDIR/system/lib64 $MODDIR/system/etc/init
	cp -f -r $MODDIR/system/cloud/vendor/bin/ $MODDIR/system/vendor/
	cp -f -r $MODDIR/system/cloud/vendor/etc/* $MODDIR/system/vendor/etc/
	cp -f -r $MODDIR/system/cloud/lib64/ $MODDIR/system
	cp -f -r $MODDIR/system/cloud/bin/ $MODDIR/system
	cp -f -r $MODDIR/system/cloud/etc/ $MODDIR/system
elif
	[ "$(show_value '温控空文件挂载')" = "false" ]
then
	rm -rf $MODDIR/system/bin/thermalserviced
	rm -rf $MODDIR/system/lib64
	rm -rf $MODDIR/system/etc/init/thermalservice.rc
	rm -rf $MODDIR/system/vendor/etc
	rm -rf $MODDIR/system/vendor/bin/thermal*
	rm -rf $MODDIR/system/init
fi

if [ "$(show_value '亮息屏调速')" = "false" ]; then
	rm -rf $MODDIR/黑名单.prop
fi

if [ "$(show_value '跳电修复模式')" = "true" ]; then
	sh $MODDIR/跳电请执行/root权限运行.sh
	setprop ctl.restart thermal-engine
	setprop ctl.restart mi_thermald
	setprop ctl.restart thermal_manager
	setprop ctl.restart thermal
	mkdir -p $MODDIR/system/vendor/etc
	rm -rf $MODDIR/system/vendor/etc/*
	chattr -R -i -a /data/vendor/thermal/
	#云端
	cp -f "$MODDIR/system/cloud/thermal/thermal-normal.conf" "/data/vendor/thermal/config/thermal-normal.conf"

	#本地
	cp -f "$MODDIR/system/cloud/thermal/thermal-normal.conf" "$MODDIR/system/vendor/etc/thermal-normal.conf"

	if [[ $var_device_trans != "" ]]; then
		#云端
		cp -f "$MODDIR/system/cloud/thermal/thermal-normal.conf" "/data/vendor/thermal/config/thermal-${var_device_trans}-normal.conf"
		#本地
		cp -f "$MODDIR/system/cloud/thermal/thermal-normal.conf" "$MODDIR/system/vendor/etc/thermal-${var_device_trans}-normal.conf"
	fi

	# 兜底: 原版只换了 thermal-normal.conf, 一切到游戏/导航/通话/换机档就是满血原厂温控。
	# 这里对所有档位统一用跳电修复配置 —— 同样去掉限频/降GPU/压亮度/高温警报,
	# 但保留 MONITOR-BAT / MONITOR-BCL / PARALLEL-TO-SERIAL 这几条电池保护回路。
	cover_thermal_profiles "$MODDIR/system/cloud/thermal/thermal-normal.conf" "$MODDIR/system/cloud/thermal/thermal-normal.conf"

	while true; do
		sleep 10
		pid=$(ps -ef | grep "mi_thermald" | grep -v grep | awk '{print $2}')
		a=$(kill -9 "$pid")
		if [ -n "$a" ]; then
			restart_mi_thermald() {
				killall -15 mi_thermald
				for i in $(which -a mi_thermald); do
					nohup "$i" >/dev/null 2>&1 &
				done
			}
		fi
	done
fi
restart_mi_thermald