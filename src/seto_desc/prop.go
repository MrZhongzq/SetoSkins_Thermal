package main

import (
	"bytes"
	"os"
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
// 写入走临时文件 + rename, 中途失败不会留下半截的 module.prop。
func WriteDescription(path, desc string) (bool, error) {
	old, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	out, ok := ReplaceDescription(old, desc)
	if !ok || bytes.Equal(out, old) {
		return false, nil
	}
	tmp := path + ".seto_desc.tmp"
	if err := os.WriteFile(tmp, out, 0644); err != nil {
		os.Remove(tmp)
		return false, err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return false, err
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
