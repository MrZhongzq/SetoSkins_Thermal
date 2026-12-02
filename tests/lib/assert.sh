# 主机侧 shell 测试断言。用法: . tests/lib/assert.sh; 定义 test_* 函数; 末尾调用 run_tests
# 每个 test_* 在子 shell 中运行, 互不影响。
# 断言失败只记数不退出 (在 if 里 set -e 会失效, 不能依赖它), 测试结束时按计数判定。

_ASSERT_FAILS=0
_fail() { echo "    $*" >&2; _ASSERT_FAILS=$((_ASSERT_FAILS + 1)); return 1; }

assert_eq() { # <expected> <actual> [msg]
	[ "$1" = "$2" ] || _fail "assert_eq ${3:-}: expected [$1] got [$2]"
}

assert_contains() { # <haystack> <needle> [msg]
	case "$1" in *"$2"*) return 0 ;; esac
	_fail "assert_contains ${3:-}: [$2] not in [$1]"
}

assert_not_contains() { # <haystack> <needle> [msg]
	case "$1" in *"$2"*) _fail "assert_not_contains ${3:-}: [$2] found" ;; esac
	return 0
}

assert_file_missing() { # <path>
	[ ! -e "$1" ] || _fail "assert_file_missing: $1 exists"
}

run_tests() {
	local pass=0 fail=0 t
	for t in $(declare -F | awk '{print $3}' | grep '^test_'); do
		if ( "$t"; [ "$_ASSERT_FAILS" -eq 0 ] ); then
			echo "PASS $t"; pass=$((pass + 1))
		else
			echo "FAIL $t"; fail=$((fail + 1))
		fi
	done
	echo "$pass passed, $fail failed"
	[ "$fail" -eq 0 ]
}
