//go:build !windows

package kernel

import (
	"os"
	"path/filepath"
	"strings"

	"modemd/module/config"
	"modemd/module/netprov"
	"modemd/module/sysfs"

	"go.uber.org/zap"
)

// A modem with an embedded router may export Ethernet without an AT port.
// Only use an unambiguous USB Ethernet function. QMI and MBIM require control.
func openFiEthernet(root string) string {
	entries, _ := os.ReadDir(root)
	var dev string
	for _, entry := range entries {
		name := entry.Name()
		if name == "eth0" || !netprov.ValidNetdevName(name) {
			continue
		}
		path, err := filepath.EvalSymlinks(filepath.Join(root, name, "device"))
		if err != nil || !strings.Contains(path, "/usb") {
			continue
		}
		driver, _ := filepath.EvalSymlinks(filepath.Join(path, "driver"))
		switch filepath.Base(driver) {
		case "cdc_ether", "rndis_host", "cdc_ncm", "huawei_cdc_ncm":
			if dev != "" {
				return ""
			}
			dev = name
		}
	}
	return dev
}

// Never start a second client on a user-managed uplink. The legacy
// OpenFi migration leaves its old wan section in place with auto=0.
func otherUplink(sections []UCISection, id int, devices ...string) string {
	for _, s := range sections {
		if s.Type != "interface" || s.Options["auto"] == "0" || s.Name == WANInterfaceName(id) || s.Name == WAN6InterfaceName(id) {
			continue
		}
		for _, dev := range devices {
			if dev != "" && (s.Options["device"] == dev || (s.Options["device"] == "" && contains(strings.Fields(s.Options["ifname"]), dev))) {
				return s.Name
			}
		}
	}
	return ""
}

// Reuse the first modem's names so late AT discovery adopts the same
// interfaces. Existing sections are never rewritten by the fallback.
func openFiEthernetPlan(sections []UCISection, dev string, ipv6 bool, metric int) ([][]string, bool) {
	if dev == "" || otherUplink(sections, 0, dev) != "" {
		return nil, false
	}
	var has4, has6 bool
	for _, s := range sections {
		switch s.Name {
		case WANInterfaceName(0):
			has4 = true
			if s.Options["device"] != dev || s.Options["proto"] != "dhcp" || s.Options["auto"] == "0" {
				return nil, false
			}
		case WAN6InterfaceName(0):
			has6 = true
		}
	}
	var cmds [][]string
	if !has4 {
		cmds = WANCommands(WANPlan{Iface: WANInterfaceName(0), Device: dev, Proto: "dhcp", Metric: metric})
	}
	if ipv6 && !has6 {
		cmds = append(cmds, WAN6Commands(WAN6Plan{Iface: WAN6InterfaceName(0), Device: dev, Metric: metric})...)
	}
	return cmds, true
}

func openFiEthernetWAN(sections []UCISection) string {
	board, _ := os.ReadFile("/tmp/sysinfo/board_name")
	switch strings.TrimSpace(string(board)) {
	case "openfi,6c", "openfi,6c1":
	default:
		return ""
	}
	dev := openFiEthernet(sysfs.NetClassRoot)
	cmds, ok := openFiEthernetPlan(sections, dev, modemWAN6Allowed("dhcp"), config.Cfg.Net.WANMetric)
	if !ok {
		return ""
	}
	if err := runNetProvCmds(cmds); err != nil {
		logger.Warn("USB Ethernet provisioning failed", zap.String("device", dev), zap.Error(err))
	}
	return dev
}
