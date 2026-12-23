'use strict';
'require view';
'require poll';
'require rpc';
'require ui';
'require modemd';

const t = modemd.text;
const getInit = rpc.declare({
	object: 'luci', method: 'getInitList', params: [ 'name' ], reject: true
});
const control = rpc.declare({
	object: 'luci', method: 'setInitAction', params: [ 'name', 'action' ], reject: true
});

function status() {
	return Promise.all([ modemd.running(), getInit('modemd') ]);
}

return view.extend({
	load: function() {
		return Promise.all([ modemd.settings(), status() ]);
	},

	render: function(data) {
		const state = E('p');
		const writable = L.hasViewPermission();
		const fields = {};
		const actions = E('div', { class: 'cbi-section' }, [ state ]);
		const intervals = E('div', { class: 'cbi-section' }, [
			E('h3', {}, t('Refresh intervals', '刷新间隔', '重新整理間隔')),
			E('p', {}, t('Set signal push to 0 to disable periodic signal and network updates.',
				'信号推送间隔设为 0 会关闭周期信号和网络更新。', '訊號推送間隔設為 0 會關閉週期訊號與網路更新。'))
		]);

		function update(result) {
			const init = result[1].modemd;
			state.textContent = init
				? (result[0] ? t('Running', '运行中', '執行中') : t('Stopped', '未运行', '未執行')) +
					' · ' + (init.enabled ? t('Enabled at boot', '已设开机自启', '已設開機自啟') :
						t('Not enabled at boot', '未设开机自启', '未設開機自啟'))
				: t('No such init script', '未找到启动脚本', '未找到啟動指令碼');
		}
		update(data[1]);
		poll.add(() => status().then(update), 3);

		function button(label, action, save) {
			return E('button', {
				type: 'button', class: 'btn cbi-button', disabled: !writable || null,
				click: ui.createHandlerFn(null, async function() {
					try {
						if (save) {
							const values = {};
							for (const key of Object.keys(fields)) {
								if (!fields[key].reportValidity())
									return;
								values[key] = fields[key].valueAsNumber;
							}
							await modemd.saveIntervals(values);
						}
						const res = await control('modemd', action);
						if (!res.result)
							throw new Error(res.error || _('Command failed'));
						update(await status());
					} catch (err) {
						ui.addNotification(null, E('p', {}, [ document.createTextNode(err.message) ]));
					}
				})
			}, label);
		}

		[
			[ 'start', t('Start', '启动', '啟動') ], [ 'stop', t('Stop', '停止', '停止') ],
			[ 'restart', t('Restart', '重启', '重新啟動') ],
			[ 'enable', t('Enable at boot', '设为开机自启', '設為開機自啟') ],
			[ 'disable', t('Disable at boot', '取消开机自启', '取消開機自啟') ]
		].forEach(([ action, label ]) => actions.appendChild(button(label, action)));

		[
			[ 'push_interval', 0, 60, t('Signal push interval (seconds)', '信号推送间隔（秒）', '訊號推送間隔（秒）') ],
			[ 'network_interval', 1, 3600, t('Network/operator interval (seconds)', '网络/运营商状态间隔（秒）', '網路/電信商狀態間隔（秒）') ],
			[ 'traffic_interval', 1, 60, t('Upload/download speed interval (seconds)', '上下行速率采样间隔（秒）', '上下行速率取樣間隔（秒）') ]
		].forEach(([ key, min, max, label ]) => {
			fields[key] = E('input', {
				id: key, type: 'number', min: min, max: max, required: true, value: data[0][key], disabled: !writable || null
			});
			intervals.appendChild(E('div', { class: 'cbi-value' }, [
				E('label', { class: 'cbi-value-title', for: key }, label),
				E('div', { class: 'cbi-value-field' }, [ fields[key] ])
			]));
		});
		intervals.appendChild(button(t('Save intervals and restart', '保存并重启服务', '儲存並重新啟動服務'), 'restart', true));

		return E('div', {}, [ E('h2', {}, t('Service Control', '服务控制', '服務控制')), actions, intervals ]);
	},

	handleSave: null,
	handleSaveApply: null,
	handleReset: null
});
