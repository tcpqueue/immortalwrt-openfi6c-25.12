// Run with ucode tests/openfi6c/hnat_status.uc [path/to/luci.openfi].
'use strict';
import { readfile } from 'fs';

const plugin = readfile(ARGV[0] || 'package/mtk/applications/luci-app-openfi/root/usr/share/rpcd/ucode/luci.openfi');
const path = '/sys/kernel/debug/hnat/';
let files = {}, scans = 0, seconds = 1;
global.testRead = function(name) {
	if (name == path + 'hnat_stats')
		scans++;
	return files[name];
};
global.testClock = () => [ seconds, 500000000 ];
const fixture = replace(replace(plugin, "import { basename, readfile, readlink } from 'fs';",
	"import { basename } from 'fs'; const readfile = global.testRead, readlink = global.testRead;"),
	'clock(true)', 'global.testClock()');
const status = loadstring(fixture)()['luci.openfi'].hnat.call;

assert(status().hook == null && scans == 0);
files[path + 'hook_toggle'] = 'enabled\n';
files[path + 'hnat_stats'] = 'PPE num=2\nPPE0: entry num=16384, BIND state num=101\nPPE1: entry num=16384, BIND state num=17\n';
files[path + 'usb_stats'] = 'raw_rx 3000000000\nraw_tx 50\nppd_tx 21\nraw_fallback 1\nppd_error unknown\n';
files[path + 'external_interface'] = 'ext devices [0] = ra0  (dev=hidden, ifindex=5)\next devices [1] = wwan0  (dev=hidden, ifindex=158)\n';
files[path + 'hnat_ppd_if'] = 'eth0\ng_ppdev=eth0\n';
files['/sys/class/net/wwan0/type'] = '65534\n';
files['/sys/class/net/wwan0/device/driver'] = '../../drivers/qmi_wwan';
files['/sys/class/net/rxppd/master'] = '../br-lan';
files['/sys/class/net/rxppd/flags'] = '0x1003\n';
files['/sys/module/mtkhnat/parameters/rawip'] = 'Y\n';
let s = status();
assert(s.hook == 'enabled' && s.rawip == 'Y' && s.now == 1.5);
assert(s.ppd == 'eth0' && s.master == 'br-lan' && s.up);
assert(s.ppe.bound == 118 && s.ppe.capacity == 32768 && scans == 1);
assert(s.counters.raw_rx == 3000000000 && s.counters.ppd_error == null);
assert(length(s.external) == 1 && s.external[0].driver == 'qmi_wwan' && s.external[0].type == 65534);
assert(index(sprintf('%J', s), 'hidden') < 0);

seconds += 3;
files[path + 'hnat_stats'] = 'PPE0: entry num=16384, FIN state num=999\n';
files[path + 'usb_stats'] = 'raw_rx 3000050000\n';
files[path + 'hnat_ppd_if'] = 'eth0\ng_ppdev=NULL\n';
files['/sys/class/net/rxppd/flags'] = '0x1002\n';
s = status();
assert(s.counters.raw_rx == 3000050000 && s.ppe.bound == 118 && scans == 1);
assert(!s.up && s.ppd == null);
seconds += 27;
assert(status().ppe.bound == null && scans == 2);
files[path + 'hook_toggle'] = 'disabled\n';
files[path + 'hnat_stats'] = 'PPE0: entry num=16384, BIND state num=0\n';
s = status();
assert(s.hook == 'disabled' && s.ppe.bound === 0 && scans == 3);
print('OpenFi HNAT rpcd method: counters, bridge, BIND caching and interface filtering passed.\n');
