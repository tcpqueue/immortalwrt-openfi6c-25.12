package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"
)

func editTestConfig(t *testing.T, text string) {
	t.Helper()
	oldPath, oldCfg := ConfigPath, Cfg
	t.Cleanup(func() { ConfigPath, Cfg = oldPath, oldCfg })
	ConfigPath = filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(ConfigPath, []byte(text), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestEditCommentedSection(t *testing.T) {
	const header = "[net] # 上网设置\r\n"
	editTestConfig(t, header+"wan_ipv6 = false\r\n[ui] # 其他设置\r\n")
	if err := SetWANIPv6(true); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(ConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	var cfg Config
	if _, err := toml.Decode(string(data), &cfg); err != nil {
		t.Fatal(err)
	}
	if !cfg.Net.WANIPv6 || !strings.HasPrefix(string(data), header+"wan_ipv6 = true\r\n") {
		t.Fatalf("unexpected config: %q", data)
	}
}

func TestConcurrentConfigEdits(t *testing.T) {
	editTestConfig(t, "[net]\nwan_ipv6 = false\nallow_roaming = true\n")
	start := make(chan struct{})
	errs := make(chan error, 2)
	go func() { <-start; errs <- SetWANIPv6(true) }()
	go func() { <-start; errs <- SetAllowRoaming(false) }()
	close(start)
	for range 2 {
		if err := <-errs; err != nil {
			t.Error(err)
		}
	}
	var cfg Config
	if _, err := toml.DecodeFile(ConfigPath, &cfg); err != nil {
		t.Fatal(err)
	}
	if !cfg.Net.WANIPv6 || cfg.Net.AllowRoaming {
		t.Errorf("lost edit: wan_ipv6=%v allow_roaming=%v", cfg.Net.WANIPv6, cfg.Net.AllowRoaming)
	}
}
