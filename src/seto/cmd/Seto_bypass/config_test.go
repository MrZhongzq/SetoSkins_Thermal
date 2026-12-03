package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadConfig(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name    string
		content string
		want    Config
	}{
		{"missing_keys", "全局旁路=false\n", Config{Enabled: false, EnterDeci: 410, MinSOC: 20}},
		{"enabled_defaults", "闭环旁路=true\n", Config{Enabled: true, EnterDeci: 410, MinSOC: 20}},
		{"decimal", "闭环旁路=true\n闭环旁路温度=41.5\n", Config{Enabled: true, EnterDeci: 415, MinSOC: 20}},
		{"two_decimals_truncated", "闭环旁路=true\n闭环旁路温度=41.55\n", Config{Enabled: true, EnterDeci: 415, MinSOC: 20}},
		{"integer_other", "闭环旁路=true\n闭环旁路温度=38\n闭环旁路最低电量=30\n", Config{Enabled: true, EnterDeci: 380, MinSOC: 30}},
		{"invalid_temp", "闭环旁路=true\n闭环旁路温度=abc\n", Config{Enabled: true, EnterDeci: 410, MinSOC: 20}},
		{"temp_out_of_range", "闭环旁路=true\n闭环旁路温度=70\n", Config{Enabled: true, EnterDeci: 410, MinSOC: 20}},
		{"empty_temp", "闭环旁路=true\n闭环旁路温度=\n", Config{Enabled: true, EnterDeci: 410, MinSOC: 20}},
		{"soc_out_of_range", "闭环旁路=true\n闭环旁路最低电量=0\n", Config{Enabled: true, EnterDeci: 410, MinSOC: 20}},
		{"trailing_space_not_true", "闭环旁路=true \n", Config{Enabled: false, EnterDeci: 410, MinSOC: 20}},
		{"crlf", "闭环旁路=true\r\n闭环旁路温度=42\r\n", Config{Enabled: true, EnterDeci: 420, MinSOC: 20}},
		{"legacy_global", "闭环旁路=true\n全局旁路=true\n", Config{Enabled: true, EnterDeci: 410, MinSOC: 20, LegacyOn: true}},
		{"legacy_app", "分应用旁路=true\n", Config{Enabled: false, EnterDeci: 410, MinSOC: 20, LegacyOn: true}},
		{"comment_ignored", "#闭环旁路=true\n", Config{Enabled: false, EnterDeci: 410, MinSOC: 20}},
	}
	for _, c := range cases {
		p := filepath.Join(dir, c.name+".prop")
		os.WriteFile(p, []byte(c.content), 0644)
		if got := LoadConfig(p); got != c.want {
			t.Errorf("%s: got %+v want %+v", c.name, got, c.want)
		}
	}
	if got := LoadConfig(filepath.Join(dir, "missing.prop")); got != (Config{EnterDeci: 410, MinSOC: 20}) {
		t.Errorf("missing file: got %+v", got)
	}
}
