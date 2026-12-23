//go:build !windows

package kernel

import (
	"fmt"
	"os"
	"path/filepath"

	"modemd/module/config"
	"modemd/module/netprov"
)

// Only the four binaries shipped with this package implement netifd-event.
// Other firmware binaries can have the same names.
var hostDialDir = "/usr/lib/modemd"

func bundledHostDial(bin string) bool {
	if filepath.Dir(bin) != hostDialDir {
		return false
	}
	switch filepath.Base(bin) {
	case "quectel-CM", "fibocom-dial", "meig-cm", "simcom-cm":
		return true
	}
	return false
}

// A previous version created dhcp + dhcpv6, or used a control port.
// Adopt only the selected modem's interface. Record the device we bound so
// re-enumeration can be distinguished from a user's subsequent edits.
func modemdWANPlan(p WANPlan, sections []UCISection, wdm string) ([][]string, bool, error) {
	parent := QMAPParentOf(p.Device)
	if name := otherUplink(sections, p.ModemID, p.Device, parent, wdm); name != "" {
		return nil, false, fmt.Errorf("模组已由 %s 使用", name)
	}
	var main, sibling UCISection
	for _, s := range sections {
		switch s.Name {
		case p.Iface:
			main = s
		case WAN6InterfaceName(p.ModemID):
			sibling = s
		}
	}
	cur := main.Options
	prev, proto := cur["device"], cur["proto"]
	created := main.Name == ""
	if !created {
		ours := prev != "" && prev == cur["modemd_device"]
		match := prev != "" && (prev == p.Device || prev == parent || prev == wdm)
		switch proto {
		case "dhcp", "none", "qmi", "quectel", "mbim", netprov.ModemProtoName, netprov.ModemdProtoName:
		default:
			return nil, false, fmt.Errorf("保留已有的 %s 接口（proto=%s）", p.Iface, proto)
		}
		if main.Type != "interface" || cur["auto"] == "0" || (!ours && !match) {
			return nil, false, fmt.Errorf("保留已有的 %s 接口（device=%s）", p.Iface, prev)
		}
	}
	if sibling.Name != "" {
		v6 := sibling.Options
		dev := v6["device"]
		if sibling.Type != "interface" || v6["proto"] != "dhcpv6" || dev == "" ||
			(dev != p.Device && dev != prev) || v6["ifname"] != dev || v6["force_link"] != "1" {
			return nil, false, fmt.Errorf("保留手工配置的 %s 接口", sibling.Name)
		}
	}
	return modemdWANCommands(p, cur, sibling.Name != ""), created, nil
}

func ensureModemdWAN(mod *Modem, info AutoWANInfo) AutoWANInfo {
	network, err := os.ReadFile(networkCfgPath)
	if err != nil {
		info.Error = err.Error()
		return info
	}
	p := WANPlan{
		ModemID: mod.ID, Iface: info.Iface, Device: info.Device, Proto: info.Proto,
		Metric: config.Cfg.Net.WANMetric, IPv6: WANIPv6Enabled(), Delegate: config.Cfg.Net.LANIPv6,
	}
	cmds, created, err := modemdWANPlan(p, ParseUCIConfig(string(network)), pickModemWDM(mod))
	if err != nil {
		info.Error = err.Error()
		return info
	}
	if len(cmds) > 0 {
		// Tear down the old session before ifup. A new netifd instance needs
		// fresh events even when the APN and command arguments are unchanged.
		stopHostDial(mod.ID, "切换 netifd 接口配置")
		if err := runNetProvCmds(cmds); err != nil {
			info.Error = err.Error()
			return info
		}
		info.Created = created
	}
	info.Note = fmt.Sprintf("WAN 接口 %s（proto=modemd，device=%s），地址和路由由 netifd 管理", info.Iface, info.Device)
	return info
}
