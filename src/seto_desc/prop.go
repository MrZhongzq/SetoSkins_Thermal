package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
)

const descKey = "description="

// ReplaceDescription 替换第一行 description=, 保留该行原有换行符与其它所有行。
// desc 里的 \r、\n 换成空格。找不到 description= 行时 ok=false。
func ReplaceDescription(prop []byte, desc string) ([]byte, bool) {
	desc = strings.NewReplacer("\r", " ", "\n", " ").Replace(desc)
	start := 0
	for start < len(prop) {
		end := bytes.IndexByte(prop[start:], '\n')
		lineEnd := len(prop) // 不含换行符的行尾
		next := len(prop)
		if end >= 0 {
			next = start + end + 1
			lineEnd = start + end
		}
		if lineEnd > start && prop[lineEnd-1] == '\r' {
			lineEnd--
		}
		if bytes.HasPrefix(prop[start:lineEnd], []byte(descKey)) {
			var out bytes.Buffer
			out.Write(prop[:start])
			out.WriteString(descKey + desc)
			out.Write(prop[lineEnd:]) // 原换行符及之后的内容
			return out.Bytes(), true
		}
		start = next
	}
	return nil, false
}

// WriteDescription 把 path 的简介改成 desc。内容不变或没有 description= 行时不写。
// 写入走「唯一名字的临时文件 + fsync + rename」:
//   - 唯一名字: 万一同时有两个实例在写, 各自 rename 的都是完整文件, 只是后写的覆盖先写的;
//     固定名字时一方的 O_TRUNC 会截断另一方正要 rename 的文件, 把 module.prop 写空
//   - fsync: 写到一半遇到强制重启时, 不会留下 0 字节的 module.prop
//
// module.prop 一旦被写空就再也找不到 description= 行, 本程序不会再写, 只能重装模块, 所以这里宁可多花一次 fsync。
func WriteDescription(path, desc string) (bool, error) {
	old, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	out, ok := ReplaceDescription(old, desc)
	if !ok || bytes.Equal(out, old) {
		return false, nil
	}
	f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".seto_desc.*")
	if err != nil {
		return false, err
	}
	tmp := f.Name()
	_, werr := f.Write(out)
	if werr == nil {
		werr = f.Sync()
	}
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	if werr == nil {
		werr = os.Chmod(tmp, 0644)
	}
	if werr == nil {
		werr = os.Rename(tmp, path)
	}
	if werr != nil {
		os.Remove(tmp)
		return false, werr
	}
	return true, nil
}

// FeatureEnabled 读 配置.prop 里的「模块简介显示充电信息」, 去掉 \r 后严格等于 true 才算开启。
func FeatureEnabled(cfgPath string) bool {
	b, err := os.ReadFile(cfgPath)
	if err != nil {
		return false
	}
	const key = "模块简介显示充电信息="
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSuffix(line, "\r")
		if strings.HasPrefix(line, key) {
			return strings.TrimPrefix(line, key) == "true"
		}
	}
	return false
}
