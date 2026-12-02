#!/system/bin/sh

##########################
# Language Detection
##########################
sys_lang=$(getprop persist.sys.locale 2>/dev/null || getprop ro.product.locale 2>/dev/null || echo "")
sys_lang=$(echo "$sys_lang" | tr '[:upper:]' '[:lower:]')

is_zh() {
    echo "$sys_lang" | grep -qE '^zh' && return 0 || return 1
}

lang_print() {
    if is_zh; then
        echo "$1"
    else
        echo "$2"
    fi
}

##########################
# Root Manager Detection
##########################
ROOT_MANAGER="magisk"
if [ -n "$KSU" ]; then
    if [ -n "$KSU_SUKISU" ] || [ -n "$SUKISU" ]; then
        ROOT_MANAGER="sukisu"
        lang_print "- 检测到: SukiSU Ultra" "- Detected: SukiSU Ultra"
    else
        ROOT_MANAGER="ksu"
        lang_print "- 检测到: KernelSU" "- Detected: KernelSU"
    fi
    lang_print "- KSU 版本: ${KSU_VER:-unknown} (${KSU_VER_CODE:-?})" "- KSU Version: ${KSU_VER:-unknown} (${KSU_VER_CODE:-?})"
elif [ -n "$SUKISU" ]; then
    ROOT_MANAGER="sukisu"
    lang_print "- 检测到: SukiSU Ultra" "- Detected: SukiSU Ultra"
    lang_print "- SukiSU 版本: ${SUKISU_VER:-unknown}" "- SukiSU Version: ${SUKISU_VER:-unknown}"
else
    lang_print "- 检测到: Magisk ${MAGISK_VER:-unknown} (${MAGISK_VER_CODE:-?})" "- Detected: Magisk ${MAGISK_VER:-unknown} (${MAGISK_VER_CODE:-?})"
fi

##########################
# Helper Functions
##########################
identify() {
    a=$(getprop ro.product.vendor.brand)
    if [[ ! $a == "Xiaomi" ]] && [[ ! $a == "Redmi" ]]; then
        lang_print "- 非小米/红米设备，不支持" "- Not a Xiaomi/Redmi device, not supported"
        abort "$(lang_print '非小米/红米设备，不支持' 'Not a Xiaomi/Redmi device, not supported')"
    fi
}

##########################
# Pre-installation Cleanup
##########################
status=$(cat /sys/class/power_supply/battery/status 2>/dev/null) || status=""
current=$(cat /sys/class/power_supply/battery/current_now 2>/dev/null) || current=""
if [ -f "/data/adb/service.d/seto2.sh" ]; then
    lang_print "- 正在清理残留文件..." "- Cleaning up residual files..."
    for i in $(seq 60); do
        if [ -f "/data/adb/service.d/seto.sh" ]; then
            sleep 1
        else
            break
        fi
    done
fi

##########################
# Changelog
##########################
ui_print "—————————————————————————"
lang_print "- Seto 温控 __VERSION__" "- Seto Thermal __VERSION__"
lang_print "- 强烈建议搭配模块App一起使用，将在几秒后跳转至下载链接。" "- It is highly recommended to use this app in conjunction with the module app. You will be redirected to the download link in a few seconds."
lang_print "- 配置位置: /data/adb/modules/SetoSkins/" "- Config location: /data/adb/modules/SetoSkins/"
ui_print "—————————————————————————"
sleep 0.5

if [ -d "/data/media/0/Android/备份温控（请勿删除）" ]; then
    sleep 4
fi

##########################
# Config Restore (音量键选择, 默认保留)
##########################
PERSISTENT_DIR="/data/adb/SetoSkins"
OLD_MODULE="/data/adb/modules/SetoSkins"
# 二进制和 WebUI 读写的附属配置, 都在模块根
SIDE_FILES="无温控应用.prop 旁路充电配置.prop 分应用调速.prop 旁路充电名单.prop"
mkdir -p "$PERSISTENT_DIR" 2>/dev/null || true
. "$MODPATH/lib/config_migrate.sh"

identify

# 旧配置来源: 先旧模块目录, 再持久化目录 (WebUI 每次保存都会同步一份过去)
OLD_CFG=""
for f in "$OLD_MODULE/配置.prop" "$PERSISTENT_DIR/配置.prop"; do
    if [ -f "$f" ]; then OLD_CFG=$f; break; fi
done
side_src() { # <文件名>: 打印旧附属文件路径, 没有则不输出
    if [ -f "$OLD_MODULE/$1" ]; then echo "$OLD_MODULE/$1"
    elif [ -f "$PERSISTENT_DIR/$1" ]; then echo "$PERSISTENT_DIR/$1"; fi
}
HAS_OLD=0
[ -n "$OLD_CFG" ] && HAS_OLD=1
for n in $SIDE_FILES; do [ -n "$(side_src "$n")" ] && HAS_OLD=1; done

KEEP_CONFIG=1
if [ "$HAS_OLD" = 1 ]; then
    ui_print "—————————————————————————"
    lang_print "- 检测到已有配置" "- Existing config found"
    lang_print "-   音量+ 保留配置（默认，10 秒后自动选择）" "-   Vol+ keep config (default, auto in 10s)"
    lang_print "-   音量- 恢复默认配置" "-   Vol- reset to defaults"
    ui_print "—————————————————————————"
    seto_choose_keep 10 || KEEP_CONFIG=0
fi

if [ "$HAS_OLD" = 1 ] && [ "$KEEP_CONFIG" = 1 ]; then
    lang_print "- 保留配置" "- Keeping config"
    if [ -n "$OLD_CFG" ]; then
        seto_migrate_config "$OLD_CFG" "$MODPATH/配置.prop" "$MODPATH/配置.prop.new" 2>"$MODPATH/.dropped"
        mv -f "$MODPATH/配置.prop.new" "$MODPATH/配置.prop"
        while IFS= read -r line; do
            lang_print "-   已不再使用的配置项: ${line#dropped: }" "-   No longer used: ${line#dropped: }"
        done <"$MODPATH/.dropped"
        rm -f "$MODPATH/.dropped"
        cp -f "$MODPATH/配置.prop" "$PERSISTENT_DIR/配置.prop" 2>/dev/null || true
    fi
    for n in $SIDE_FILES; do
        src=$(side_src "$n")
        [ -n "$src" ] || continue
        cp -f "$src" "$MODPATH/$n" 2>/dev/null || true
        [ "$src" = "$PERSISTENT_DIR/$n" ] || cp -f "$src" "$PERSISTENT_DIR/$n" 2>/dev/null || true
    done

    # 开机后 3 秒再恢复一次附属配置 (沿用上游做法), 执行一次后自删
    mkdir -p /data/adb/service.d
    cat >/data/adb/service.d/seto_restore_config.sh <<RESTOREEOF
#!/system/bin/sh
sleep 3
for n in $SIDE_FILES; do
    [ -f "$PERSISTENT_DIR/\$n" ] && [ -d "$OLD_MODULE" ] && cp -f "$PERSISTENT_DIR/\$n" "$OLD_MODULE/\$n" 2>/dev/null
done
rm -f "\$0"
RESTOREEOF
    chmod 755 /data/adb/service.d/seto_restore_config.sh 2>/dev/null || true
else
    if [ "$HAS_OLD" = 1 ]; then lang_print "- 已恢复默认配置" "- Config reset to defaults"; fi
    rm -f "$PERSISTENT_DIR"/*.prop 2>/dev/null || true
    rm -f /data/adb/service.d/seto_restore_config.sh 2>/dev/null || true
fi

##########################
# Thermal Setup
##########################
chattr -i /data/vendor/thermal/ 2>/dev/null || true
[[ -d /data/vendor/thermal ]] && chattr -i /data/vendor/thermal/ 2>/dev/null || true
rm -rf /data/vendor/thermal/config/* 2>/dev/null || true

##########################
# Remove Conflicting Modules
##########################
remove_all_modules() {
    local module_id
    for i in $(find /data/adb/modules* -name module.prop 2>/dev/null); do
        module_id=$(awk -F= '/id=/ {print $2}' "$i")
        case "$module_id" in
        "MIUI_Optimization" | "chargeauto" | "fuck_miui_thermal" | "He_zheng" | "JE" | "turbo-charge")
            sh "$(dirname $i)/uninstall.sh" 2>/dev/null || true
            chattr -i "$(dirname $i)"* 2>/dev/null || true
            chmod 666 "$(dirname $i)"* 2>/dev/null || true
            rm -rf "$(dirname $i)"* 2>/dev/null || true
            touch "$(dirname $i)"* 2>/dev/null || true
            chattr -i "$(dirname $i)" 2>/dev/null || true
            ;;
        esac
    done
}
remove_all_modules

##########################
# Thermal Folder Init
##########################
mk_thermal_folder() {
    resetprop -n sys.thermal.data.path /data/vendor/thermal/ 2>/dev/null || true
    resetprop -n vendor.sys.thermal.data.path /data/vendor/thermal/ 2>/dev/null || true
    chattr -R -i -a '/data/vendor/thermal' 2>/dev/null || true
    rm -rf '/data/vendor/thermal' 2>/dev/null || true
    mkdir -p '/data/vendor/thermal/config' 2>/dev/null || true
    chmod -R 0771 '/data/vendor/thermal' 2>/dev/null || true
    chown -R root:system '/data/vendor/thermal' 2>/dev/null || true
    chcon -R 'u:object_r:vendor_data_file:s0' '/data/vendor/thermal' 2>/dev/null || true
}

restart_mi_thermald() {
    pkill -9 -f mi_thermald 2>/dev/null || true
    pkill -9 -f thermal-engine 2>/dev/null || true
    for i in $(which -a thermal-engine 2>/dev/null); do
        nohup "$i" >/dev/null 2>&1 &
    done
    for i in $(which -a mi_thermald 2>/dev/null); do
        nohup "$i" >/dev/null 2>&1 &
    done
    killall -15 mi_thermald 2>/dev/null || true
    for i in $(which -a mi_thermald 2>/dev/null); do
        nohup "$i" >/dev/null 2>&1 &
    done
    setprop ctl.restart thermal-engine 2>/dev/null || true
    setprop ctl.restart mi_thermald 2>/dev/null || true
    setprop ctl.restart thermal_manager 2>/dev/null || true
    setprop ctl.restart thermal 2>/dev/null || true
}

if [ ! -f /data/vendor/thermal/decrypt.txt ]; then
    mk_thermal_folder
    restart_mi_thermald
fi

##########################
# KSU-specific Setup
##########################
if [ "$ROOT_MANAGER" = "ksu" ] || [ "$ROOT_MANAGER" = "sukisu" ]; then
    # Set proper permissions for webroot
    if [ -d "$MODPATH/webroot" ]; then
        set_perm_recursive "$MODPATH/webroot" 0 0 0755 0644
    fi
    # Set permissions for action.sh
    if [ -f "$MODPATH/action.sh" ]; then
        set_perm "$MODPATH/action.sh" 0 0 0755
    fi
fi

##########################
# Finish
##########################

# Thanox integration
thanos=$(find /data/system/ -type d -name 'thanos*' 2>/dev/null) || thanox=""
if [ -d "$thanos" ]; then
    lang_print "- 检测到 Thanox" "- Thanox detected"
    chmod 777 /data/system/*thanos* 2>/dev/null || true
    if [ ! -d "$thanos/profile_user_io" ]; then
        lang_print "- 正在创建 profile_user_io" "- Creating profile_user_io"
        mkdir -v "$thanos/profile_user_io" 2>/dev/null || true
    fi
fi

# Cleanup
rm -rf /data/system/package_cache/* 2>/dev/null || true
rm -rf /data/adb/1 2>/dev/null || true
rm -rf /data/media/0/Seto.zip 2>/dev/null || true
rm -rf /data/Seto.zip 2>/dev/null || true

# Backup original thermal configs
if [ ! -f /data/media/0/Android/备份温控（请勿删除）/thermal-normal.conf ]; then
    sleep 8
    mkdir -p /data/media/0/Android/备份温控（请勿删除） 2>/dev/null || true
   cp $(find /system/vendor/etc/ -type f -iname "thermal*.conf*" 2>/dev/null | grep -v '/system/vendor/etc/thermal/') /data/media/0/Android/备份温控（请勿删除）/ 2>/dev/null || true
    if [ ! -f /data/media/0/Android/备份温控（请勿删除）/thermal-normal.conf ]; then
        rm -rf /data/media/0/Android/备份温控（请勿删除）/* 2>/dev/null || true
        cp /odm/etc/thermal* /sdcard/Android/备份温控（请勿删除）/ 2>/dev/null || true
    fi
fi

lang_print "- 安装完成！" "- Installation complete!"
am start -a android.intent.action.VIEW -d "https://github.com/SetoSkins/SetoSkins_Thermal_App/releases" >/dev/null 2>&1 &
