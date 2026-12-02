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
# index.html 的内联脚本
if [ -f SetoSkins/webroot/index.html ]; then
	mkdir -p out
	node -e '
		const html = require("fs").readFileSync("SetoSkins/webroot/index.html", "utf8");
		const blocks = [...html.matchAll(/<script>([\s\S]*?)<\/script>/g)].map((m) => m[1]);
		require("fs").writeFileSync("out/inline.js", blocks.join("\n;\n"));
	' && if ! out=$(node --check out/inline.js 2>&1); then
		echo "FAIL js  SetoSkins/webroot/index.html (inline)"; echo "$out" | sed 's/^/    /'; fail=1
	fi
fi
# Go: go vet + gofmt (本机有 go 时)
if command -v go >/dev/null 2>&1 && [ -d src/seto_desc ]; then
	if ! out=$(cd src/seto_desc && go vet ./... 2>&1); then
		echo "FAIL go  vet"; echo "$out" | sed 's/^/    /'; fail=1
	fi
	if [ -n "$(cd src/seto_desc && gofmt -l .)" ]; then
		echo "FAIL go  gofmt: $(cd src/seto_desc && gofmt -l . | tr '\n' ' ')"; fail=1
	fi
fi
[ "$fail" -eq 0 ] && echo "lint OK"
exit $fail
