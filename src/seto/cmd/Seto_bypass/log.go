package main

import (
	"bytes"
	"os"

	"seto/internal/atomicfile"
)

const (
	logMax  = 256 * 1024
	logKeep = 64 * 1024
)

// AppendLog 追加一行事件日志; 文件超过 256KB 时先截成最后 64KB (从完整行开始)。
// 日志只记事件 (进入、退出、抬下限、外部改写), 量很小, 失败直接忽略。
func AppendLog(path, line string) {
	if st, err := os.Stat(path); err == nil && st.Size() > logMax {
		if b, err := os.ReadFile(path); err == nil {
			tail := b[len(b)-logKeep:]
			if i := bytes.IndexByte(tail, '\n'); i >= 0 {
				tail = tail[i+1:]
			}
			atomicfile.Write(path, tail, 0644)
		}
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0644)
	if err != nil {
		return
	}
	f.WriteString(line + "\n")
	f.Close()
}
