#!/usr/bin/env bash
# 不重启地更新设备上正在运行的模块: 把仓库 SetoSkins/ 下指定文件推到 /data/adb/modules/SetoSkins/
# 用法: bash tests/device/sync.sh system/Seto_fuckthermal.sh service.sh ...   (路径相对 SetoSkins/)
set -u
. "$(dirname "$0")/common.sh"
cd "$_SETO_ROOT/SetoSkins" || exit 1
for rel in "$@"; do
	tmp=/data/local/tmp/seto_sync_$$
	A push "$rel" "$tmp" >/dev/null || exit 1
	S "mkdir -p \"/data/adb/modules/SetoSkins/$(dirname "$rel")\" && cp -f $tmp \"/data/adb/modules/SetoSkins/$rel\" && sed -i 's/\r\$//' \"/data/adb/modules/SetoSkins/$rel\" && chmod 755 \"/data/adb/modules/SetoSkins/$rel\" && rm -f $tmp" || exit 1
	echo "synced $rel"
done
