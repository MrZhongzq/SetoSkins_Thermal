# 设备脚本公用。测试机走无线调试, 每次重启端口都会变:
# 当前 serial 记在 out/.device, 重启后用 adb mdns 按 IP 找回新端口。
export MSYS_NO_PATHCONV=1
_SETO_ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
SETO_DEVICE_FILE="$_SETO_ROOT/out/.device"
if [ -z "${SETO_DEVICE:-}" ]; then
	SETO_DEVICE=$(cat "$SETO_DEVICE_FILE" 2>/dev/null)
	SETO_DEVICE=${SETO_DEVICE:-10.0.1.104:5555}
fi
A() { adb -s "$SETO_DEVICE" "$@"; }
# 以 root 在设备上执行脚本文本 (经 stdin 传入, 不受引号嵌套影响)
S() { printf '%s
' "$*" | A shell su; }

# 等设备重启完成; 无线设备按 IP 在 mDNS 里找新端口并更新 out/.device
seto_wait_reboot() {
	local ip=${SETO_DEVICE%%:*} cand _
	sleep 20
	case "$SETO_DEVICE" in
	*:*)
		for _ in $(seq 60); do
			cand=$(adb mdns services 2>/dev/null | awk -v ip="$ip" '$2 ~ /_adb-tls-connect/ && index($3, ip ":") == 1 {print $3; exit}')
			if [ -n "$cand" ] && adb connect "$cand" 2>/dev/null | grep -q connected; then
				SETO_DEVICE=$cand; break
			fi
			sleep 3
		done ;;
	esac
	mkdir -p "$(dirname "$SETO_DEVICE_FILE")"; echo "$SETO_DEVICE" >"$SETO_DEVICE_FILE"
	for _ in $(seq 60); do
		[ "$(A shell getprop sys.boot_completed 2>/dev/null | tr -d '\r')" = "1" ] && break
		sleep 3
	done
	[ "$(A shell getprop sys.boot_completed 2>/dev/null | tr -d '\r')" = "1" ] || { echo "boot timeout ($SETO_DEVICE)" >&2; return 1; }
	sleep 25   # service.sh 等 sdcard 解锁后才开始跑
	echo "booted: $SETO_DEVICE"
}

seto_reboot() { A reboot; seto_wait_reboot; }
