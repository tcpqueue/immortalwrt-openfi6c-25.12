//go:build !windows

package kernel

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"modemd/module/config"
	"modemd/module/dial"
	"modemd/module/netdev"
)

func TestUCIOptionNames(t *testing.T) {
	dir := t.TempDir()
	const uci = `#!/bin/sh
[ "$*" = "-q show network.modem0" ] || exit 1
echo "network.modem0=interface"
echo "network.modem0.apn='a.b'"
echo "network.modem0.dns='1.1.1.1' '8.8.8.8'"
echo "network.modem0.password='foo=bar'"
`
	if err := os.WriteFile(filepath.Join(dir, "uci"), []byte(uci), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	if got := strings.Join(uciOptionNames("modem0"), ","); got != "apn,dns,password" {
		t.Errorf("选项名 = %q，期望 apn,dns,password", got)
	}
}

func TestMBIMWithoutHostDial(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	log := filepath.Join(dir, "log")
	t.Setenv("UCI_LOG", log)
	t.Setenv("OLD_PROTO", "")
	const record = `#!/bin/sh
echo "$*" >> "$UCI_LOG"
case "$*" in
  "-q get network.modem0.proto") echo "$OLD_PROTO";;
  "-q get network.modem0.device") echo "wwan0";;
  "-q show network.modem0") echo "network.modem0.ifname='wwan0'";;
esac
`
	for _, name := range []string{"uci", "ifup"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(record), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	oldTTY, oldMisc, oldProto := netdev.TtyClassRoot, usbmiscRoot, protoScriptRoot
	oldHost, oldIPv6 := config.Cfg.Net.HostDial, config.Cfg.Net.WANIPv6
	defer func() {
		netdev.TtyClassRoot, usbmiscRoot, protoScriptRoot = oldTTY, oldMisc, oldProto
		config.Cfg.Net.HostDial, config.Cfg.Net.WANIPv6 = oldHost, oldIPv6
	}()
	netdev.TtyClassRoot, usbmiscRoot, protoScriptRoot = filepath.Join(dir, "tty"), filepath.Join(dir, "usbmisc"), dir
	config.Cfg.Net.HostDial, config.Cfg.Net.WANIPv6 = false, false

	dev := filepath.Join(dir, "2-1")
	writeFile(t, filepath.Join(dev, "idVendor"), "2c7c\n")
	for _, name := range []string{"tty/ttyUSB1", "usbmisc/cdc-wdm2"} {
		if err := os.MkdirAll(filepath.Join(dir, name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(dev, filepath.Join(dir, name, "device")); err != nil {
			t.Fatal(err)
		}
	}
	mod := &Modem{ATPort: "/dev/ttyUSB1", dialType: &DialTypeInfo{Kind: "mbim"}, dialTypeAt: time.Now()}
	st := &dial.DialState{APN: "ctnet"}
	if info := ensureModemWAN(mod, "wwan0", st); info.Created || !strings.Contains(info.Error, "umbim") {
		t.Fatalf("缺少 mbim.sh 时不应创建接口，实际 %+v", info)
	}
	writeFile(t, filepath.Join(dir, "mbim.sh"), "")
	for _, old := range []string{"", "dhcp"} {
		t.Setenv("OLD_PROTO", old)
		writeFile(t, log, "")
		info := ensureModemWAN(mod, "wwan0", st)
		if info.Created != (old == "") || info.Proto != "mbim" || info.Error != "" {
			t.Fatalf("原协议 %q，MBIM 配置失败：%+v", old, info)
		}
		b, err := os.ReadFile(log)
		if err != nil {
			t.Fatal(err)
		}
		for _, option := range []string{"device=/dev/cdc-wdm2", "proto=mbim", "apn=ctnet", "pdptype=ip"} {
			if !strings.Contains(string(b), "set network.modem0."+option+"\n") {
				t.Errorf("原协议 %q，缺少 %s：\n%s", old, option, b)
			}
		}
		if old == "dhcp" && (!strings.Contains(string(b), "delete network.modem0.ifname") || strings.Contains(string(b), "device=wwan0")) {
			t.Errorf("迁移 MBIM 时不应绑定原 DHCP 网卡：\n%s", b)
		}
	}
}
