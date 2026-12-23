//go:build !windows

package kernel

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"modemd/module/config"
	"modemd/module/dial"
	"modemd/module/netprov"
)

func testModemdPaths(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	oldProto, oldHost, oldState, oldNetwork := protoScriptRoot, hostDialDir, modemdStateDir, networkCfgPath
	oldNet := config.Cfg.Net
	t.Cleanup(func() {
		protoScriptRoot, hostDialDir, modemdStateDir, networkCfgPath = oldProto, oldHost, oldState, oldNetwork
		config.Cfg.Net = oldNet
	})
	t.Setenv("PATH", dir)
	protoScriptRoot, hostDialDir, modemdStateDir, networkCfgPath = dir, dir, dir, filepath.Join(dir, "network")
	config.Cfg.Net.HostDial, config.Cfg.Net.WANIPv6, config.Cfg.Net.LANIPv6 = true, true, true
	config.Cfg.Net.WANMode, config.Cfg.Net.QMIProto, config.Cfg.Net.WANMetric = "dhcp", "auto", 20
	config.Cfg.Net.HostDialBin = filepath.Join(dir, "quectel-CM")
	writeFile(t, config.Cfg.Net.HostDialBin, "")
	writeFile(t, networkCfgPath, "")
	return dir
}

func TestModemdProtocol(t *testing.T) {
	dir := testModemdPaths(t)
	mod := &Modem{Vendor: VendorQuectel}
	check := func(kind, want string) {
		t.Helper()
		if got := wanProtoForModemWAN(mod, kind, false); got != want {
			t.Fatalf("kind=%s cfg=%s binary=%s, got %s want %s", kind, config.Cfg.Net.QMIProto, config.Cfg.Net.HostDialBin, got, want)
		}
	}
	check("qmi", "dhcp") // no protocol installed
	writeFile(t, filepath.Join(dir, "modemd.sh"), "")
	for _, bin := range []string{"simcom-cm", "meig-cm", "fibocom-dial", "quectel-CM"} {
		config.Cfg.Net.HostDialBin = filepath.Join(dir, bin)
		writeFile(t, config.Cfg.Net.HostDialBin, "")
		check("qmi", "modemd")
	}
	check("mbim", "modemd")
	for _, kind := range []string{"rndis", "ecm", "ncm"} {
		check(kind, "dhcp")
	}
	if modemV6SiblingWanted(mod, "modemd") || modemWAN6Allowed("modemd") {
		t.Fatal("modemd must own both families")
	}
	for _, proto := range []string{"none", "dhcp"} {
		config.Cfg.Net.QMIProto = proto
		check("mbim", proto)
		check("qmi", proto)
	}
	config.Cfg.Net.QMIProto = ""
	check("qmi", "modemd")
	mod.ModelName = "FM350-GL"
	check("qmi", "static")
	mod.ModelName = ""
	config.Cfg.Net.HostDial = false
	check("qmi", "dhcp")
	check("mbim", "mbim")
	config.Cfg.Net.HostDial = true
	config.Cfg.Net.HostDialBin = filepath.Join(dir, "external", "quectel-CM")
	writeFile(t, config.Cfg.Net.HostDialBin, "")
	check("qmi", "dhcp")
	config.Cfg.Net.WANMode = "modem_pro"
	if got := wanProtoForModemWAN(mod, "mbim", true); got != netprov.ModemProtoName {
		t.Fatalf("legacy single-interface mode got %s", got)
	}
}

func TestModemdMigration(t *testing.T) {
	p := WANPlan{Iface: "modem0", Device: "wwan0_1", Proto: "modemd", IPv6: true, Delegate: true}
	fresh := joinCmds(WANCommands(p))
	for _, k := range []string{"proto=modemd", "device=wwan0_1", "metric=20", "force_link=1", "ipv6=1", "delegate=1"} {
		if !strings.Contains(fresh, "network.modem0."+k+"\n") {
			t.Fatalf("missing %s: %s", k, fresh)
		}
	}
	p.Metric = 41
	const v4 = "config interface modem0\n option proto dhcp\n option device wwan0\n"
	const v6 = "config interface modem0_6\n option proto dhcpv6\n option ifname wwan0\n option device wwan0\n option force_link 1\n"
	const manual = " option metric 0\n option defaultroute 0\n option peerdns 0\n list dns 1.1.1.1\n"
	plan := func(file string) string {
		t.Helper()
		cmds, created, err := modemdWANPlan(p, ParseUCIConfig(file), "/dev/cdc-wdm0")
		if err != nil || created != (file == "") {
			t.Fatalf("created=%v err=%v commands=%v", created, err, cmds)
		}
		return joinCmds(cmds)
	}
	if !strings.Contains(plan(""), "metric=41") {
		t.Fatal("configured initial metric missing")
	}
	migration := plan(v4 + manual + v6)
	for _, s := range []string{"uci delete network.modem0_6", "network.modem0.proto=modemd", "network.modem0.device=wwan0_1", "network.modem0.force_link=1", "uci commit network", "ifup modem0"} {
		if !strings.Contains(migration, s) {
			t.Fatalf("missing %s: %s", s, migration)
		}
	}
	for _, s := range []string{"metric", "defaultroute", "peerdns", ".dns", "ifup modem0_6", "route ", "flush "} {
		if strings.Contains(migration, s) {
			t.Fatalf("unwanted %s: %s", s, migration)
		}
	}
	const current = "config interface modem0\n option proto modemd\n option device wwan0_1\n option modemd_device wwan0_1\n option ifname wwan0_1\n option force_link 1\n option ipv6 1\n option delegate 1\n"
	if cmds := plan(current + manual); cmds != "" {
		t.Fatalf("poll reset a configured link: %s", cmds)
	}
	p.IPv6 = false
	if cmds := plan(current + manual); !strings.Contains(cmds, ".ipv6=0") || !strings.Contains(cmds, ".delegate=0") {
		t.Fatalf("IPv6 disabled: %s", cmds)
	}
	for _, file := range []string{
		v4 + " option auto 0\n", v4 + " option device eth0\n", v4 + " option proto static\n",
		v4 + v6 + " option device eth7\n", "config interface wan\n option device /dev/cdc-wdm0\n",
		"config interface cell\n option device wwan0\n", current + " option device eth0\n",
	} {
		if cmds, _, err := modemdWANPlan(p, ParseUCIConfig(file), "/dev/cdc-wdm0"); err == nil || len(cmds) != 0 {
			t.Fatalf("changed manual interface %s: %v", file, cmds)
		}
	}
}

func TestModemdSwitchToECM(t *testing.T) {
	dir := testModemdPaths(t)
	t.Setenv("LOG", filepath.Join(dir, "log"))
	const record = `#!/bin/sh
echo "$*" >> "$LOG"
case "$*" in
  '-q get network.modem0.proto') echo modemd;;
  '-q get network.modem0.device'|'-q get network.modem0.modemd_device') echo wwan0;;
  '-q show network.modem0')
    for opt in ipv6 delegate modemd_device force_link metric dns defaultroute peerdns; do
      echo "network.modem0.$opt=1"
    done;;
esac
`
	for _, name := range []string{"uci", "ifup"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(record), 0755); err != nil {
			t.Fatal(err)
		}
	}
	mod := &Modem{dialType: &DialTypeInfo{Kind: "ecm"}, dialTypeAt: time.Now()}
	info := ensureModemWAN(mod, "usb0", &dial.DialState{Kind: "ecm"})
	if info.Error != "" || info.Proto != "dhcp" || info.Iface6 != "modem0_6" {
		t.Fatalf("ECM: %+v", info)
	}
	b, err := os.ReadFile(os.Getenv("LOG"))
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"set network.modem0.proto=dhcp", "set network.modem0.device=usb0", "delete network.modem0.ipv6", "delete network.modem0.delegate", "delete network.modem0.modemd_device", "set network.modem0_6.proto=dhcpv6"} {
		if !strings.Contains(string(b), k+"\n") {
			t.Fatalf("missing %s: %s", k, b)
		}
	}
	for _, k := range []string{"metric", "dns", "defaultroute", "peerdns"} {
		if strings.Contains(string(b), "network.modem0."+k) {
			t.Errorf("overwrote %s: %s", k, b)
		}
	}
}

func TestModemdLeaseIP(t *testing.T) {
	for ip, want := range map[string]bool{
		"10.1.0.2": true, "2001:db8::7": true, "fe80::1": false, "::": false,
	} {
		if hostDialLeaseIP(net.ParseIP(ip), "modemd") != want {
			t.Errorf("lease %s want %v", ip, want)
		}
	}
	if hostDialLeaseIP(net.ParseIP("2001:db8::7"), "dhcp") {
		t.Fatal("legacy DHCP still requires an IPv4 lease")
	}
}

func TestModemdChildLifecycle(t *testing.T) {
	dir := testModemdPaths(t)
	const id = 7610
	const dev = "wwan0_1"
	t.Setenv("LOG", filepath.Join(dir, "child"))
	t.Setenv("PROTO", "modemd")
	for name, script := range map[string]string{
		"uci": `[ "$*" = "-q get network.modem7610.proto" ] || exit 1
echo "$PROTO"`,
		"quectel-CM": `echo "$MODEMD_INTERFACE $MODEMD_NETIFD_DHCP $*" >> "$LOG"
kill -9 $$`,
		"netifd-event": `echo "$*" >> "$LOG"`,
		"ip":           `echo "unexpected ip $*" >> "$LOG"`,
	} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script+"\n"), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path, 0755); err != nil {
			t.Fatal(err)
		}
	}
	defer func() {
		hostDials.mu.Lock()
		delete(hostDials.runs, id)
		hostDials.mu.Unlock()
	}()
	start := func() error {
		return startHostDial(id, config.Cfg.Net.HostDialBin, dev, []string{"-i", "wwan0"}, "modemd")
	}
	enabled := filepath.Join(dir, "modem7610.enabled")
	if err := start(); err == nil {
		t.Fatal("started without netifd setup")
	}
	writeFile(t, enabled, "wwan0\n")
	if err := start(); err == nil {
		t.Fatal("accepted the QMAP parent")
	}
	writeFile(t, enabled, dev+"\n")
	for _, proto := range []string{"", "dhcp", "none"} {
		t.Setenv("PROTO", proto)
		if err := start(); err == nil {
			t.Fatalf("unexpected legacy fallback: %q", proto)
		}
	}
	t.Setenv("PROTO", "modemd")
	if err := start(); err != nil {
		t.Fatal(err)
	}
	hostDials.mu.Lock()
	run := hostDials.runs[id]
	hostDials.mu.Unlock()
	<-run.done
	b, err := os.ReadFile(os.Getenv("LOG"))
	if err != nil {
		t.Fatal(err)
	}
	const want = "modem7610  -i wwan0\ndown modem7610 wwan0_1\n"
	if string(b) != want {
		t.Fatalf("child events after SIGKILL = %q, want %q", b, want)
	}
	if err := os.WriteFile(config.Cfg.Net.HostDialBin, []byte("#!/bin/sh\nexec /bin/sleep 10\n"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := start(); err != nil {
		t.Fatal(err)
	}
	if err := start(); err == nil {
		t.Error("started a second child for a live interface")
	}
	stopHostDial(id, "test")
	b, err = os.ReadFile(os.Getenv("LOG"))
	if err != nil || string(b) != want+"down modem7610 wwan0_1\n" {
		t.Fatalf("stop events: %q (%v)", b, err)
	}
}
