package main

import (
	"os"
	"path/filepath"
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

func TestFeatureEnabled(t *testing.T) {
	dir := t.TempDir()
	cases := map[string]bool{
		"模块简介显示充电信息=true\r\n":        true,
		"a=1\n模块简介显示充电信息=true":       true,
		"模块简介显示充电信息=true \n":         false,
		"模块简介显示充电信息=false\n":         false,
		"#模块简介显示充电信息=true\n":         false,
		"其它=true\n":                  false,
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
