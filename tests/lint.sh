#!/usr/bin/env bash
# 语法检查: SetoSkins 下所有 .sh 跑 bash -n, webroot/js/*.js 跑 node --check
cd "$(dirname "$0")/.." || exit 1
fail=0
# 已知例外: 上游遗留语法错误, 见 docs/superpowers/notes/2026-12-02-device-baseline.md
KNOWN_BAD="SetoSkins/system/cloud/thermal/seto2.sh"
while IFS= read -r -d '' f; do
	case " $KNOWN_BAD " in *" $f "*) echo "SKIP sh  $f (known)"; continue ;; esac
	if ! out=$(bash -n "$f" 2>&1); then
		echo "FAIL sh  $f"; echo "$out" | sed 's/^/    /'; fail=1
	fi
done < <(find SetoSkins -name '*.sh' -type f -print0)
if [ -d SetoSkins/webroot/js ]; then
	for f in SetoSkins/webroot/js/*.js; do
		[ -f "$f" ] || continue
		if ! out=$(node --check "$f" 2>&1); then
			echo "FAIL js  $f"; echo "$out" | sed 's/^/    /'; fail=1
		fi
	done
fi
[ "$fail" -eq 0 ] && echo "lint OK"
exit $fail
