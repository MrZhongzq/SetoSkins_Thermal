#!/usr/bin/env bash
# 推送 zip -> magisk --install-module -> 重启 -> 等开机完成 + service.sh 跑完
# 用法: bash tests/device/install.sh <zip>   (设备见 tests/device/common.sh)
set -u
. "$(dirname "$0")/common.sh"
ZIP=${1:?zip path required}
A push "$ZIP" /data/local/tmp/seto_install.zip >/dev/null || exit 1
S "magisk --install-module /data/local/tmp/seto_install.zip" || { echo "install failed" >&2; exit 1; }
seto_reboot
