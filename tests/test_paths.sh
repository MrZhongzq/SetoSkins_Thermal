#!/usr/bin/env bash
# 静态检查: Seto_fuckthermal.sh 里引用的 $MODDIR/... 和 $ROOTDIR/... 路径在仓库里真实存在。
# 运行时 MODDIR=<模块根>/system (仓库 SetoSkins/system), ROOTDIR=<模块根> (仓库 SetoSkins)。
# 跳过注释行和 rm 行 (删除目标本来就可以不存在); cp/mv 的最后一个参数是写入目标, 只要求父目录存在。
cd "$(dirname "$0")/.." || exit 1
. tests/lib/assert.sh
SCRIPT=${SETO_FT:-SetoSkins/system/Seto_fuckthermal.sh}

# 运行时才会创建的目标, 不要求仓库里存在
RUNTIME_MODDIR=" vendor bin etc lib64 init Seto_log.sh "
# 执行作者主页.sh: 旧版本遗留在根上的文件, 脚本只在它存在时才搬走
RUNTIME_ROOTDIR=" system.prop 执行作者主页.sh "

REF_RE='\$(MODDIR|ROOTDIR)/[^ "'"'"';)|&>]+'

# 打印 "<变量> <路径> <是否写入目标>"
refs() {
	local line trimmed last r var path full dest
	while IFS= read -r line; do
		trimmed=${line#"${line%%[![:space:]]*}"}
		case "$trimmed" in '#'* | rm\ *) continue ;; esac
		last=$(echo "$trimmed" | grep -oE "$REF_RE" | tail -n 1)
		case "$trimmed" in cp\ * | mv\ *) ;; *) last= ;; esac
		for r in $(echo "$trimmed" | grep -oE "$REF_RE"); do
			dest=0; [ "$r" = "$last" ] && dest=1
			r=${r#\$}; var=${r%%/*}; path=${r#*/}
			full=$path
			path=${path%%\$*}; path=${path%%\**}
			# 被变量/通配截断的路径只能检查到所在目录
			if [ "$path" != "$full" ]; then case "$path" in */) ;; *) path=${path%/*}/ ;; esac; fi
			path=${path%/}
			[ -n "$path" ] && [ "$path" != "$var" ] && echo "$var $path $dest"
		done
	done <"$SCRIPT" | sort -u
}

check_refs() { # 打印所有不存在的引用
	local var path dest first base allow
	refs | while read -r var path dest; do
		first=${path%%/*}
		if [ "$var" = MODDIR ]; then
			base=SetoSkins/system; allow=$RUNTIME_MODDIR
		else
			base=SetoSkins; allow=$RUNTIME_ROOTDIR
		fi
		case "$allow" in *" $first "*) continue ;; esac
		[ -e "$base/$path" ] && continue
		[ "$dest" = 1 ] && [ "$path" != "$first" ] && [ -d "$base/${path%/*}" ] && continue
		echo "\$$var/$path"
	done
}

test_all_literal_paths_exist() {
	local missing; missing=$(check_refs)
	assert_eq "" "$missing" "missing paths"
}

test_rootdir_defined_from_moddir() {
	grep -qxF 'ROOTDIR=${MODDIR%/*}' "$SCRIPT" || _fail 'ROOTDIR=${MODDIR%/*} line missing'
}

run_tests
