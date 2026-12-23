// Render the HNAT LuCI view with a mocked read-only RPC and controllable poll ticks.
const assert = require('node:assert/strict');
const fs = require('node:fs');
const app = 'package/mtk/applications/luci-app-openfi/';
const file = path => fs.readFileSync(app + path, 'utf8');
const menu = JSON.parse(file('root/usr/share/luci/menu.d/luci-app-openfi.json'));
const acl = JSON.parse(file('root/usr/share/rpcd/acl.d/luci-app-openfi.json'))['luci-app-openfi'];
assert.equal(menu['admin/openfi/hnat'].action.path, 'openfi/hnat');
assert.deepEqual(acl.read.ubus['luci.openfi'], ['hnat']);
assert.deepEqual(acl.write, { uci: ['openfi'] });
assert(!JSON.stringify(acl).includes('/sys/kernel/debug/'));

const rows = {};
let tick, notice, requests = 0, data;
function E(tag, attrs, content) {
	if (typeof attrs === 'string' || Array.isArray(attrs))
		content = attrs;
	const element = { textContent: typeof content === 'string' ? content : '' };
	if (tag === 'tr' && content[0].textContent !== '统计项')
		rows[content[0].textContent] = content.slice(1);
	if (attrs?.role === 'status')
		notice = element;
	return element;
}

const poll = { add(fn, seconds) { assert.equal(seconds, 3); tick = fn; } };
const rpc = { declare({ object, method }) {
	assert.equal(object, 'luci.openfi');
	assert.equal(method, 'hnat');
	return async () => {
		requests++;
		if (!data) throw new Error('rpcd unavailable');
		return structuredClone(data);
	};
} };
const document = { hidden: false };
const L = { resolveDefault: (p, fallback) => p.catch(() => fallback) };
const source = file('htdocs/luci-static/resources/view/openfi/hnat.js');
const view = new Function('view', 'E', '_', 'rpc', 'poll', 'document', 'L', source)(
	{ extend: value => value }, E, label => label, rpc, poll, document, L);
const value = (label, i = 0) => rows[label][i].textContent;

module.exports = async function() {
	for (const handler of ['handleSave', 'handleSaveApply', 'handleReset'])
		assert.equal(view[handler], null);
	view.render(await view.load());
	assert(!notice.hidden);
	assert.equal(value('HNAT 钩子'), '—');

	data = {
		hook: 'enabled', rawip: 'Y', now: 1.25, ppd: 'eth0', master: 'br-lan', up: true,
		ppe: { bound: 125, capacity: 16384 },
		external: [{ name: 'wwan0', type: 65534, driver: 'qmi_wwan' }],
		counters: { raw_rx: 25, raw_tx: 0, ppd_tx: 3000000000, ppd_busy: 3 }
	};
	await tick();
	assert(notice.hidden);
	assert.equal(value('HNAT 钩子'), '已启用');
	assert.equal(value('回送网桥'), 'rxppd → br-lan');
	assert.equal(value('外部网卡'), 'wwan0 · qmi_wwan · 纯 IP');
	assert.equal(value('全局 BIND / 容量'), '125 / ' + (16384).toLocaleString());
	assert.equal(value('PPD 成功提交', 1), (3000000000).toLocaleString());
	assert.equal(value('Raw-IP 下行送入 PPE'), '—');
	assert.equal(value('Raw-IP 上行绑定回送', 1), '0');

	data.now += 3;
	data.counters.raw_rx += 18;
	data.counters.raw_tx += 9;
	data.counters.ppd_busy += 2;
	await tick();
	assert.equal(value('Raw-IP 下行送入 PPE'), '6');
	assert.equal(value('Raw-IP 上行绑定回送'), '3');
	assert.equal(value('PPD 队列忙'), '+2');

	data.now += 3;
	data.counters.raw_rx = 0;
	data.ppe = { bound: null, capacity: 0 };
	await tick();
	assert.equal(value('Raw-IP 下行送入 PPE'), '—');
	assert.equal(value('全局 BIND / 容量'), '—');

	const before = requests;
	document.hidden = true;
	await tick();
	assert.equal(requests, before);
	document.hidden = false;
	data.now += 6;
	await tick();
	assert.equal(value('Raw-IP 上行绑定回送'), '—');

	data = { hook: 'disabled', counters: {}, rawip: 'N' };
	await tick();
	assert.equal(value('HNAT 钩子'), '已停用');
	assert.equal(value('Raw-IP 支持开关'), '已停用');
	assert(!notice.hidden);
	data = null;
	await tick();
	assert.equal(value('PPD 成功提交', 1), '—');
	assert.equal(value('内部回送网口'), '—');
	console.log('OpenFi HNAT view: read-only RPC, rendering, rates, reset, hidden tab and unavailable state passed.');
};
if (require.main === module)
	module.exports().catch(e => { console.error(e); process.exitCode = 1; });
