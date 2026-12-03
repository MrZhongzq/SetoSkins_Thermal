#!/usr/bin/env bash
# lib/seto_launch.sh 的主机侧测试: 用桩二进制记录被启动的程序。
cd "$(dirname "$0")/.." || exit 1
. tests/lib/assert.sh
LIB=$PWD/SetoSkins/lib/seto_launch.sh
BINS="SetoCharge SetoLog SetoSpecificApp SetoSpecificCurrent SetoStop Seto_temp_threshold Seto_desc Seto_bypass"
CONFLICT_BINS="SetoCharge Seto_temp_threshold SetoSpecificApp SetoSpecificCurrent SetoStop Seto_bypass"

# 搭一个假模块根: system/ 下桩二进制 + 桩脚本, 每个被执行时把名字追加到 $ROOT/launched
make_root() {
	ROOT=$(mktemp -d)
	mkdir -p "$ROOT/system"
	for b in $BINS; do
		printf '#!/usr/bin/env bash\necho %s >>"%s/launched"\n' "$b" "$ROOT" >"$ROOT/system/$b"
		chmod 755 "$ROOT/system/$b"
	done
	printf 'echo a.sh >>"%s/launched"\n' "$ROOT" >"$ROOT/system/a.sh"
	: >"$ROOT/配置.prop"
}

# 主机上没有 /system/bin/sh, pkill 也不能真的去杀进程
setup_env() {
	export SETO_SH=bash
	pkill() { echo "pkill $*" >>"$ROOT/killed"; }
	. "$LIB"
}

launched() { sort "$ROOT/launched" 2>/dev/null | tr '\n' ' '; }

test_launch_no_conflict() {
	make_root; setup_env
	echo '充电调速=true' >"$ROOT/配置.prop"
	seto_launch_all "$ROOT"
	wait; local got; got=$(launched)
	for b in $CONFLICT_BINS Seto_desc a.sh; do assert_contains "$got" "$b " "$b launched"; done
	assert_not_contains "$got" "SetoLog" "SetoLog is launched by service.sh only when 开启充电Log"
}

test_launch_conflict_skips() {
	make_root; setup_env
	echo '充电调速=true' >"$ROOT/配置.prop"
	printf '全局旁路=true\n' >"$ROOT/旁路充电配置.prop"
	seto_launch_all "$ROOT"
	wait; local got; got=$(launched)
	for b in $CONFLICT_BINS; do assert_not_contains "$got" "$b " "$b skipped"; done
	assert_contains "$got" "a.sh " "scripts still launched"
	assert_contains "$got" "Seto_desc " "Seto_desc is not a charge-control binary, never skipped"
}

test_conflict_count_counts_closed_loop_bypass() {
	make_root; setup_env
	printf '充电调速=true\n' >"$ROOT/配置.prop"
	printf '闭环旁路=true\n' >"$ROOT/旁路充电配置.prop"
	assert_eq 2 "$(seto_conflict_count "$ROOT")"
}

test_conflict_count_missing_bypass_file() {
	make_root; setup_env
	printf '充电调速=true\n亮息屏调速=true\n修改最大电流数=false\n' >"$ROOT/配置.prop"
	assert_eq 2 "$(seto_conflict_count "$ROOT")"
}

test_conflict_count_ignores_prefix_keys() {
	make_root; setup_env
	# 「分应用调速」不能被「分应用调速X」之类的键误匹配, 值必须恰好是 true
	printf '分应用调速X=true\n充电调速=true \n无温控应用=true\n' >"$ROOT/配置.prop"
	assert_eq 1 "$(seto_conflict_count "$ROOT")"
}

test_stop_all_kills_seto_processes() {
	make_root; setup_env
	seto_stop_all "$ROOT"
	local k; k=$(cat "$ROOT/killed")
	for p in Seto_fuckthermal Seto_desc $CONFLICT_BINS; do
		# 整行匹配: Seto_desc 是 Seto_description 的子串, 子串断言会误判
		grep -qx "pkill -f $p" "$ROOT/killed" || _fail "kill $p: no exact 'pkill -f $p'"
	done
	assert_not_contains "$k" "SetoLog" "SetoLog keeps running across reloads"
}

run_tests
