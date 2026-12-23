//go:build !windows

package kernel

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOpenFiUSBFunction(t *testing.T) {
	for driver, want := range map[string]string{
		"cdc_ether": "usb0", "rndis_host": "usb0", "cdc_ncm": "usb0",
		"huawei_cdc_ncm": "usb0", "qmi_wwan": "", "cdc_mbim": "", "r8152": "",
	} {
		t.Run(driver, func(t *testing.T) {
			root := t.TempDir()
			net := filepath.Join(root, "class", "net")
			add := func(name, bus string) {
				t.Helper()
				dev := filepath.Join(root, "devices", bus, name)
				for _, dir := range []string{filepath.Join(net, name), dev, filepath.Join(root, driver)} {
					if err := os.MkdirAll(dir, 0755); err != nil {
						t.Fatal(err)
					}
				}
				if err := os.Symlink(dev, filepath.Join(net, name, "device")); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(filepath.Join(root, driver), filepath.Join(dev, "driver")); err != nil {
					t.Fatal(err)
				}
			}
			add("eth0", "usb1")
			add("eth1", "pci")
			add("usb0", "usb2")
			if got := openFiEthernet(net); got != want {
				t.Fatalf("got %q, want %q", got, want)
			}
			add("eth2", "usb2")
			if got := openFiEthernet(net); got != "" {
				t.Fatalf("multiple candidates: %s", got)
			}
		})
	}
}

func TestOpenFiEthernetHandoff(t *testing.T) {
	const legacy = "config interface 'wan'\n option proto 'dhcp'\n option device 'usb0'\n"
	const v4 = "config interface 'modem0'\n option device 'usb0'\n option proto 'dhcp'\n"
	const v6 = "config interface 'modem0_6'\n option device 'usb0'\n option proto 'dhcpv6'\n"
	const migrated = legacy + " option auto '0'\n"
	for _, tt := range []struct {
		name, file           string
		want4, want6, active bool
	}{
		{"fresh", "", true, true, true},
		{"old WAN retired", migrated, true, true, true},
		{"existing IPv4", v4, false, true, true},
		{"repeat", migrated + v4 + v6, false, false, true},
		{"manual WAN", legacy, false, false, false},
		{"manual legacy ifname", "config interface backup\n option ifname 'usb0'\n", false, false, false},
		{"manual slot", "config interface modem0\n option device 'eth9'\n", false, false, false},
		{"other NIC", "config interface wan\n option device 'eth8'\n", true, true, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			sections := ParseUCIConfig(tt.file)
			cmds, active := openFiEthernetPlan(sections, "usb0", true, 20)
			text := joinCmds(cmds)
			if active != tt.active || strings.Contains(text, "ifup modem0_6") != tt.want6 || strings.Contains(text, "network.modem0.proto=dhcp") != tt.want4 {
				t.Fatalf("active=%t commands=%s", active, text)
			}
		})
	}
	if cmds, _ := openFiEthernetPlan(nil, "usb0", false, 20); strings.Contains(joinCmds(cmds), "modem0_6") {
		t.Fatal("IPv6 disabled")
	}
	if otherUplink(ParseUCIConfig(migrated+v4+v6), 0, "usb0") != "" {
		t.Fatal("late AT discovery must adopt the same interfaces")
	}
	if got := otherUplink(ParseUCIConfig(legacy), 0, "usb0"); got != "wan" {
		t.Fatalf("manual WAN: got %s", got)
	}
}

func TestOpenFiPreserveUserNDP(t *testing.T) {
	for _, mode := range []string{"relay", "hybrid", "disabled"} {
		cmd := LAN6NDPCommands([]string{"modem0_6"}, nil, mode, false)
		if strings.Contains(joinCmds(cmd), "dhcp.lan.") {
			t.Errorf("changed manual %s: %v", mode, cmd)
		}
	}
}

func TestOpenFiManualDialer(t *testing.T) {
	for _, dev := range []string{"wwan0_1", "wwan0", "/dev/cdc-wdm0"} {
		file := "config interface 'cell'\n option device '" + dev + "'\n"
		if name := otherUplink(ParseUCIConfig(file), 0, "wwan0_1", "wwan0", "/dev/cdc-wdm0"); name != "cell" {
			t.Errorf("ignored user binding on %s", dev)
		}
	}
	file := "config interface 'cell'\n option proto 'mbim'\n option device '/dev/cdc-wdm1'\n"
	if name := otherUplink(ParseUCIConfig(file), 0, "wwan0_1", "wwan0", "/dev/cdc-wdm0"); name != "" {
		t.Errorf("unrelated modem blocked by %s", name)
	}
}
