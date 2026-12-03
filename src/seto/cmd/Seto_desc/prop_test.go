package main

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestReplaceDescriptionKeepsOtherLinesAndCRLF(t *testing.T) {
	in := "id=SetoSkins\r\nname=X\r\ndescription=old\r\nversion=Z3.1\r\n"
	out, ok := ReplaceDescription([]byte(in), "new")
	want := "id=SetoSkins\r\nname=X\r\ndescription=new\r\nversion=Z3.1\r\n"
	if !ok || string(out) != want {
		t.Fatalf("ok=%v got %q want %q", ok, out, want)
	}
}

func TestReplaceDescriptionLastLineNoNewline(t *testing.T) {
	out, ok := ReplaceDescription([]byte("id=a\ndescription=old"), "new")
	if !ok || string(out) != "id=a\ndescription=new" {
		t.Fatalf("ok=%v got %q", ok, out)
	}
}

func TestReplaceDescriptionNoLine(t *testing.T) {
	if _, ok := ReplaceDescription([]byte("id=a\nname=b\n"), "x"); ok {
		t.Fatal("want ok=false")
	}
}

func TestReplaceDescriptionSanitizesNewlines(t *testing.T) {
	out, _ := ReplaceDescription([]byte("description=old\n"), "a\nb\r")
	if string(out) != "description=a b \n" {
		t.Fatalf("got %q", out)
	}
}

func TestWriteDescriptionAtomicAndSkipUnchanged(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "module.prop")
	os.WriteFile(p, []byte("id=a\ndescription=old\n"), 0644)

	changed, err := WriteDescription(p, "new")
	if err != nil || !changed {
		t.Fatalf("first write: changed=%v err=%v", changed, err)
	}
	if b, _ := os.ReadFile(p); string(b) != "id=a\ndescription=new\n" {
		t.Fatalf("content %q", b)
	}
	if ents, _ := os.ReadDir(dir); len(ents) != 1 {
		t.Fatalf("leftover files: %v", ents)
	}

	past := time.Now().Add(-time.Hour)
	os.Chtimes(p, past, past)
	changed, err = WriteDescription(p, "new")
	if err != nil || changed {
		t.Fatalf("second write: changed=%v err=%v", changed, err)
	}
	if st, _ := os.Stat(p); !st.ModTime().Equal(past) {
		t.Fatal("mtime changed on identical write")
	}

	q := filepath.Join(dir, "nodesc.prop")
	os.WriteFile(q, []byte("id=a\n"), 0644)
	changed, err = WriteDescription(q, "x")
	if err != nil || changed {
		t.Fatalf("no description line: changed=%v err=%v", changed, err)
	}
	if b, _ := os.ReadFile(q); string(b) != "id=a\n" {
		t.Fatalf("file modified: %q", b)
	}
}

// 两个实例同时写 (开机 seto_launch_bins 与 WebUI 热重载重叠): module.prop 不能被写空或写成半截,
// 也不能留下临时文件。旧实现用固定的 tmp 文件名, 一方 O_TRUNC 会截断另一方正要 rename 的文件。
func TestWriteDescriptionConcurrentWritersNeverCorrupt(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "module.prop")
	base := "id=SetoSkins\nname=Seto\ndescription=init\nversion=Z3.1\n"
	os.WriteFile(p, []byte(base), 0644)

	descs := []string{strings.Repeat("A", 4000), strings.Repeat("B", 4000)}
	var wg sync.WaitGroup
	for w := 0; w < 8; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			for i := 0; i < 200; i++ {
				WriteDescription(p, descs[(w+i)%2])
			}
		}(w)
	}
	wg.Wait()

	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	got := string(b)
	okA := got == strings.Replace(base, "init", descs[0], 1)
	okB := got == strings.Replace(base, "init", descs[1], 1)
	if !okA && !okB {
		t.Fatalf("module.prop corrupted: len=%d head=%q", len(got), got[:min(len(got), 60)])
	}
	if ents, _ := os.ReadDir(dir); len(ents) != 1 {
		names := []string{}
		for _, e := range ents {
			names = append(names, e.Name())
		}
		t.Fatalf("leftover files: %v", names)
	}
}

func TestFeatureEnabled(t *testing.T) {
	dir := t.TempDir()
	cases := map[string]bool{
		"模块简介显示充电信息=true\r\n":  true,
		"a=1\n模块简介显示充电信息=true": true,
		"模块简介显示充电信息=true \n":   false,
		"模块简介显示充电信息=false\n":   false,
		"#模块简介显示充电信息=true\n":   false,
		"其它=true\n":            false,
	}
	i := 0
	for content, want := range cases {
		i++
		p := filepath.Join(dir, "c"+string(rune('a'+i))+".prop")
		os.WriteFile(p, []byte(content), 0644)
		if got := FeatureEnabled(p); got != want {
			t.Errorf("%q: got %v want %v", content, got, want)
		}
	}
	if FeatureEnabled(filepath.Join(dir, "missing.prop")) {
		t.Error("missing file should be false")
	}
}
