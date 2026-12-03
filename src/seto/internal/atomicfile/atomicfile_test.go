package atomicfile

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)

func TestWriteReplacesAtomically(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "f.prop")
	os.WriteFile(p, []byte("old"), 0600)
	if err := Write(p, []byte("new\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); string(b) != "new\n" {
		t.Fatalf("content %q", b)
	}
	if ents, _ := os.ReadDir(dir); len(ents) != 1 {
		t.Fatalf("leftover files: %v", ents)
	}
	if runtime.GOOS != "windows" { // Windows 没有 unix 权限位
		if st, _ := os.Stat(p); st.Mode().Perm() != 0644 {
			t.Fatalf("perm %v", st.Mode().Perm())
		}
	}
}

func TestWriteCreatesMissingFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "state")
	if err := Write(p, []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); string(b) != "x" {
		t.Fatalf("content %q", b)
	}
}

// 多个写入者并发: 文件始终是某一方的完整内容, 不会被截断或消失
func TestWriteConcurrentNeverCorrupt(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "module.prop")
	os.WriteFile(p, []byte("init"), 0644)
	vals := []string{strings.Repeat("A", 4000), strings.Repeat("B", 4000)}
	var wg sync.WaitGroup
	for w := 0; w < 8; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			for i := 0; i < 200; i++ {
				Write(p, []byte(vals[(w+i)%2]), 0644)
			}
		}(w)
	}
	wg.Wait()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != vals[0] && string(b) != vals[1] {
		t.Fatalf("corrupted: len=%d", len(b))
	}
	if ents, _ := os.ReadDir(dir); len(ents) != 1 {
		t.Fatalf("leftover files: %d", len(ents))
	}
}
