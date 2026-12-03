#!/system/bin/sh
# 安装时的配置保留: 音量键选择 + 旧配置迁移到新模板。由 customize.sh 引入:
#   . "$MODPATH/lib/config_migrate.sh"

# 旧键名 -> 新键名 (Z2.x / WebUI 旧版 -> 上游 Z3)
seto_config_alias() {
	case "$1" in
	开启修改电流数) echo 修改最大电流数 ;;
	开启充电调速) echo 充电调速 ;;
	锁屏限制电流) echo 息屏限制电流 ;;
	均衡式性能温控) echo 游戏均衡式性能温控 ;;
	指定应用无温控) echo 无温控应用 ;;
	*) echo "$1" ;;
	esac
}

# <旧文件> <新模板> <输出>
# 以新模板为骨架 (注释、顺序、空行原样保留), 模板里每个 key= 行的值换成旧文件里
# 同名键或旧别名键的值 (第一个 = 之后的全部内容); 新键名优先于别名, 新键名为空时取别名的值。
# 旧文件里有、模板里没有的键, 每个向 stderr 输出一行 "dropped: <键>"。
seto_migrate_config() {
	local old=$1 tpl=$2 out=$3 mapped
	# 先把旧文件规范化为 "新键名<TAB>是否别名<TAB>值", 别名映射用 shell 做, awk 只做合并
	mapped=$(sed 's/\r$//' "$old" | while IFS= read -r line || [ -n "$line" ]; do
		case "$line" in '#'* | [[:space:]]*'#'*) continue ;; *=*) ;; *) continue ;; esac
		key=${line%%=*}
		[ -n "$key" ] || continue
		new=$(seto_config_alias "$key")
		alias=0; [ "$new" != "$key" ] && alias=1
		printf '%s\t%s\t%s\n' "$new" "$alias" "${line#*=}"
	done)
	printf '%s\n' "$mapped" | awk -F'\t' '
		NR == FNR {
			if ($0 == "") next
			k = $1; v = substr($0, length($1) + length($2) + 3)
			# 新键名优先, 但空值不算: Z2.5 的 WebUI 会在末尾留一行空的新键名,
			# 而二进制实际读的是旧键名 (如 锁屏限制电流), 不能用空值盖掉它
			if (!(k in val)) { val[k] = v; isalias[k] = $2 }
			else if (isalias[k] == 1 && $2 == 0 && v != "") { val[k] = v; isalias[k] = 0 }
			else if (isalias[k] == 0 && $2 == 1 && val[k] == "" && v != "") { val[k] = v; isalias[k] = 1 }
			next
		}
		{
			sub(/\r$/, "")
			line = $0
			if (line ~ /^[[:space:]]*#/ || index(line, "=") == 0) { print line; next }
			k = substr(line, 1, index(line, "=") - 1)
			seen[k] = 1
			if (k in val) print k "=" val[k]; else print line
		}
		END {
			for (k in val) if (!(k in seen)) print "dropped: " k > "/dev/stderr"
		}
	' - "$tpl" >"$out"
}

# [超时秒数=10]: 返回 0 = 保留配置 (音量+ / 超时 / 无法读按键), 1 = 恢复默认 (音量-)
seto_choose_keep() {
	local limit=${1:-10} start left ev
	command -v getevent >/dev/null 2>&1 || return 0
	command -v timeout >/dev/null 2>&1 || return 0
	start=$(date +%s)
	while :; do
		left=$((limit - ($(date +%s) - start)))
		[ "$left" -gt 0 ] || return 0
		ev=$(timeout "$left" getevent -lqc 1 2>/dev/null)
		case "$ev" in
		*KEY_VOLUMEUP*DOWN*) return 0 ;;
		*KEY_VOLUMEDOWN*DOWN*) return 1 ;;
		esac
		# 超时或 getevent 失败: 默认保留
		[ -n "$ev" ] || return 0
	done
}
