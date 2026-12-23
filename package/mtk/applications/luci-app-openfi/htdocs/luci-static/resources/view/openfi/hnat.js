'use strict';
'require view';
'require rpc';
'require poll';

const getHnat = rpc.declare({ object: 'luci.openfi', method: 'hnat', expect: { '': {} } });
const packets = [
	[ 'raw_rx', _('Raw-IP 下行送入 PPE') ],
	[ 'raw_tx', _('Raw-IP 上行绑定回送') ],
	[ 'ppd_tx', _('PPD 成功提交') ]
];
const events = [
	[ 'raw_fallback', _('Raw-IP 软件回退') ],
	[ 'ppd_busy', _('PPD 队列忙') ],
	[ 'ppd_validate_fail', _('PPD 发送校验失败') ],
	[ 'ppd_error', _('PPD 其他错误') ],
	[ 'lookup_miss', _('外部接口查找失败') ],
	[ 'ext_full', _('外部接口表已满') ]
];

const missing = '—';
const count = n => Number.isSafeInteger(n) && n >= 0;
const number = n => n.toLocaleString(undefined, { maximumFractionDigits: 1 });

function change(previous, current, key, rate) {
	const old = previous?.counters?.[key], value = current.counters?.[key];
	const seconds = current.now - previous?.now;
	if (!count(old) || !count(value) || value < old || !(seconds > 0) || seconds > 15)
		return missing;
	const delta = value - old;
	return rate ? number(delta / seconds) : (delta ? '+' : '') + number(delta);
}

function devices(list) {
	if (!Array.isArray(list))
		return missing;
	return list.map(d => {
		const type = d.type === 65534 ? _('纯 IP') : d.type === 1 ? _('以太网') : null;
		return [ d.name, d.driver, type ].filter(Boolean).join(' · ');
	}).join(' / ') || _('暂无注册接口');
}

function summary(data) {
	const ppe = data.ppe;
	const bridge = data.master
		? 'rxppd → ' + data.master + (data.up ? '' : _('（未启用）'))
		: _('未接入网桥');
	return {
		hook: data.hook === 'enabled' ? _('已启用') : _('已停用'),
		rawip: data.rawip === 'Y' ? _('已启用') : data.rawip === 'N' ? _('已停用') : missing,
		ppd: data.ppd || _('未就绪'),
		bridge,
		devices: devices(data.external),
		bound: count(ppe?.bound) && ppe.capacity > 0
			? number(ppe.bound) + ' / ' + number(ppe.capacity) : missing
	};
}

return view.extend({
	handleSaveApply: null,
	handleSave: null,
	handleReset: null,

	load() {
		return L.resolveDefault(getHnat(), null);
	},

	render(initial) {
		const cells = {};
		const cell = key => cells[key] = E('td', {}, missing);
		const field = (key, label) => E('tr', {}, [
			E('th', { scope: 'row' }, label), cell(key)
		]);
		const table = (items, heading, total) => E('table', { 'class': 'of-stats' }, [
			E('thead', {}, E('tr', {}, [ _('统计项'), heading, total ].map(label =>
				E('th', { scope: 'col' }, label)))),
			E('tbody', {}, items.map(([ key, label ]) => E('tr', {}, [
				E('th', { scope: 'row' }, label), cell(key + '_change'), cell(key)
			])))
		]);
		const desc = text => E('div', { 'class': 'cbi-section-descr' }, text);
		const notice = E('div', { 'class': 'alert-message warning', role: 'status', hidden: '' });
		const stamp = E('span');
		const node = E('div', { id: 'of-hnat', 'class': 'cbi-map' }, [
			E('style', [
				'#of-hnat table{width:100%;table-layout:fixed;border-collapse:collapse;font-variant-numeric:tabular-nums}',
				'#of-hnat th,#of-hnat td{text-align:left;white-space:normal;overflow-wrap:anywhere;padding:.6em .45em}',
				'#of-hnat th:first-child{width:39%}',
				'#of-hnat th[scope=row]{font-weight:normal}',
				'#of-hnat tr{border-bottom:1px solid var(--border,rgba(128,128,128,.2))}',
				'#of-hnat .of-stats :is(td,th:not(:first-child)){text-align:right}',
				'#of-hnat .of-stats td:first-of-type{color:var(--brand,var(--primary-color-high,inherit));font-weight:600}',
				'#of-hnat [hidden]{display:none}',
				'@media(max-width:520px){#of-hnat table{font-size:.92em}#of-hnat th,#of-hnat td{padding:.55em .2em}}'
			].join('\n')),
			E('h2', _('HNAT 状态')),
			E('div', { 'class': 'cbi-map-descr' }, [ _('每 3 秒采样一次。'), stamp ]),
			notice,
			E('div', { 'class': 'cbi-section' }, [
				E('h3', _('硬件转发路径')),
				E('table', {}, E('tbody', {}, [
					field('hook', _('HNAT 钩子')),
					field('rawip', _('Raw-IP 支持开关')),
					field('devices', _('外部网卡')),
					field('ppd', _('内部回送网口')),
					field('bridge', _('回送网桥')),
					field('bound', _('全局 BIND / 容量'))
				])),
				desc(_('全局绑定数包含所有 PPE 的流表，每 30 秒刷新。接口已注册或存在绑定，均不能单独证明 USB 流量已加速。'))
			]),
			E('div', { 'class': 'cbi-section' }, [
				E('h3', _('双向报文统计')),
				table(packets, _('包/秒'), _('累计包数')),
				desc(_('Raw-IP 下行含学习包，上行统计已绑定并提交给网卡的回送包。PPD 包含各类内部回送，可能与下行重叠。'))
			]),
			E('div', { 'class': 'cbi-section' }, [
				E('h3', _('回退与异常')),
				table(events, _('本次增量'), _('累计次数')),
				desc(_('软件回退含跳过收包加速或建流的事件，不等同于丢包。累计值从驱动加载时开始，首次采样或计数重置时增量显示为横线。'))
			])
		]);

		let previous;
		function update(data) {
			const valid = data?.hook === 'enabled' || data?.hook === 'disabled';
			const fields = valid ? summary(data) : {};
			for (const key in cells)
				cells[key].textContent = fields[key] ?? missing;
			for (const [ key ] of [ ...packets, ...events ]) {
				if (valid && count(data.counters?.[key])) {
					cells[key].textContent = number(data.counters[key]);
					cells[key + '_change'].textContent = change(previous, data, key, packets.some(row => row[0] === key));
				}
			}
			notice.textContent = !valid ? _('无法读取 HNAT 状态，请检查驱动、debugfs 和 LuCI 权限。')
				: !count(data.counters?.ppd_tx) ? _('当前驱动未提供 USB 计数器。') : '';
			notice.hidden = !notice.textContent;
			stamp.textContent = valid ? _('最近更新 ') + new Date().toLocaleTimeString() : '';
			previous = valid ? data : null;
		}

		update(initial);
		poll.add(() => {
			if (document.hidden) {
				previous = null;
				return;
			}
			return this.load().then(update);
		}, 3);
		return node;
	}
});
