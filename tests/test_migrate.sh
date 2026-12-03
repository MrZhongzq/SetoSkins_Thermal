#!/usr/bin/env bash
# lib/config_migrate.sh 的主机侧测试
cd "$(dirname "$0")/.." || exit 1
. tests/lib/assert.sh
LIB=$PWD/SetoSkins/lib/config_migrate.sh
TEMPLATE=$PWD/SetoSkins/配置.prop
FIXTURE=$PWD/tests/fixtures/z25_配置.prop

# <旧文件> -> 设置 OUT (迁移结果) 与 ERR (stderr)
migrate() {
	. "$LIB"
	local d; d=$(mktemp -d)
	seto_migrate_config "$1" "$TEMPLATE" "$d/out" 2>"$d/err"
	OUT=$(cat "$d/out"); ERR=$(cat "$d/err")
}
value_of() { printf '%s\n' "$OUT" | grep -E "^$1=" | head -n 1 | sed 's/^[^=]*=//'; }
count_of() { printf '%s\n' "$OUT" | grep -cE "^$1="; }

test_migrate_z25_fixture() {
	migrate "$FIXTURE"
	assert_eq true "$(value_of 跳电修复模式)" 跳电修复模式
	assert_eq true "$(value_of 模块简介显示充电信息)" 模块简介显示充电信息
	assert_eq 5000000 "$(value_of 最大电流数)" 最大电流数
	assert_eq false "$(value_of 修改最大电流数)" "开启修改电流数 -> 修改最大电流数"
	assert_eq false "$(value_of 游戏均衡式性能温控)" "均衡式性能温控 -> 游戏均衡式性能温控"
	assert_eq "" "$(value_of 息屏限制电流)" "last line without newline"
	local k
	for k in $(grep -oE '^[^#=[:space:]][^=]*=' "$TEMPLATE" | tr -d '='); do
		assert_eq 1 "$(count_of "$k")" "key $k exactly once"
	done
	assert_contains "$OUT" '# 22A＝22000mA＝22000000' "template comments kept"
	assert_eq "dropped: 快充模式" "$ERR" stderr
}

test_migrate_edge_values() {
	local d; d=$(mktemp -d)
	printf '一限温度阈值=\n黑白名单=白名单\n最大电流数=1=2\n' >"$d/old"
	migrate "$d/old"
	assert_eq "" "$(value_of 一限温度阈值)" empty
	assert_eq 白名单 "$(value_of 黑白名单)" chinese
	assert_eq 1=2 "$(value_of 最大电流数)" "value with ="
}

test_migrate_new_key_wins_over_alias() {
	local d; d=$(mktemp -d)
	printf '开启充电调速=false\n充电调速=true\n' >"$d/old"
	migrate "$d/old"
	assert_eq true "$(value_of 充电调速)" "new key first"
	printf '充电调速=true\n开启充电调速=false\n' >"$d/old"
	migrate "$d/old"
	assert_eq true "$(value_of 充电调速)" "new key last"
}

test_migrate_empty_new_key_takes_alias_value() {
	local d; d=$(mktemp -d)
	# Z2.5 的 WebUI 会在末尾留一行空的新键名, 而二进制实际读的是旧键名
	printf '锁屏限制电流=500000\n息屏限制电流=\n' >"$d/old"
	migrate "$d/old"
	assert_eq 500000 "$(value_of 息屏限制电流)" "alias value kept when new key empty"
	printf '息屏限制电流=\n锁屏限制电流=500000\n' >"$d/old"
	migrate "$d/old"
	assert_eq 500000 "$(value_of 息屏限制电流)" "order independent"
	printf '息屏限制电流=300000\n锁屏限制电流=500000\n' >"$d/old"
	migrate "$d/old"
	assert_eq 300000 "$(value_of 息屏限制电流)" "non-empty new key still wins"
}

test_migrate_crlf_old_file() {
	local d; d=$(mktemp -d)
	printf '跳电修复模式=true\r\n' >"$d/old"
	migrate "$d/old"
	assert_eq true "$(value_of 跳电修复模式)" "CR stripped"
}

# --- seto_choose_keep ---

choose() { # [超时] -> 设置 RC 与 SECS
	. "$LIB"
	local t0=$SECONDS
	seto_choose_keep "$@"; RC=$?
	SECS=$((SECONDS - t0))
}

test_choose_keep_no_getevent() {
	local empty; empty=$(mktemp -d)
	PATH=$empty choose 10
	assert_eq 0 "$RC" "keep when getevent missing"
	[ "$SECS" -lt 1 ] || _fail "took ${SECS}s"
}

test_choose_keep_timeout() {
	local bin; bin=$(mktemp -d)
	printf '#!/usr/bin/env bash\nsleep 5\n' >"$bin/getevent"; chmod 755 "$bin/getevent"
	PATH=$bin:$PATH choose 1
	assert_eq 0 "$RC" "keep on timeout"
	[ "$SECS" -lt 3 ] || _fail "took ${SECS}s"
}

test_choose_keep_volume_down() {
	local bin; bin=$(mktemp -d)
	printf '#!/usr/bin/env bash\necho "/dev/input/event2: EV_KEY       KEY_VOLUMEDOWN       DOWN"\n' >"$bin/getevent"; chmod 755 "$bin/getevent"
	PATH=$bin:$PATH choose 5
	assert_eq 1 "$RC" "reset on volume down"
}

test_choose_keep_volume_up() {
	local bin; bin=$(mktemp -d)
	printf '#!/usr/bin/env bash\necho "/dev/input/event2: EV_KEY       KEY_VOLUMEUP         DOWN"\n' >"$bin/getevent"; chmod 755 "$bin/getevent"
	PATH=$bin:$PATH choose 5
	assert_eq 0 "$RC" "keep on volume up"
}

run_tests
