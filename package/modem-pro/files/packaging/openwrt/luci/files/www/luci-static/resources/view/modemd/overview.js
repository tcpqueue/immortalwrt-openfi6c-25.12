'use strict';
'require view';
'require poll';
'require modemd';

const t = modemd.text;

return view.extend({
	load: function() {
		return Promise.all([ modemd.settings(), modemd.running() ]);
	},

	render: function(data) {
		const url = (data[0].https ? 'https://' : 'http://') + location.hostname + ':' + data[0].port + '/';
		const title = t('Device Center', '设备中心', '設備中心');
		const status = E('strong');
		const panel = E('div');
		let previous;
		function update(running) {
			if (previous === running)
				return;
			previous = running;
			status.textContent = running ? t('Running', '运行中', '執行中') : t('Stopped', '未运行', '未執行');
			// HTTPS 后台无法嵌入 HTTP 页面，保留独立窗口入口。
			if (running && (location.protocol === 'http:' || data[0].https))
				panel.appendChild(E('iframe', {
					src: url, title: title, referrerpolicy: 'no-referrer',
					style: 'display:block;width:100%;height:calc(100vh - 12rem);min-height:420px;border:0'
				}));
			else
				panel.textContent = '';
		}
		update(data[1]);
		poll.add(() => modemd.running().then(update), 3);
		return E('div', {}, [
			E('h2', {}, [ title ]),
			E('p', {}, [
				status, ' · ',
				E('a', { href: L.url('admin', 'modemd', 'service') }, t('Service Control', '服务控制', '服務控制')),
				' · ', E('a', { href: url, target: '_blank', rel: 'noopener noreferrer' },
					t('Open in a new window', '在新窗口打开', '另開視窗'))
			]),
			panel
		]);
	},

	handleSave: null,
	handleSaveApply: null,
	handleReset: null
});
