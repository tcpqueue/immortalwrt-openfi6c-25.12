'use strict';
'require baseclass';
'require fs';
'require rpc';

const configPath = '/etc/modemd/config.toml';
const lang = (document.documentElement.lang || navigator.language || 'en').toLowerCase().replace('_', '-');
const list = rpc.declare({
	object: 'service', method: 'list', params: [ 'name' ], reject: true
});

function text(en, cn, tw) {
	return /^zh-(tw|hk|hant)/.test(lang) ? tw : /^zh/.test(lang) ? cn : en;
}

// 只读写 [server] 下的指定项，[wechat] 也有一个 listen。
function serverConfig(data, changes) {
	const eol = data.includes('\r\n') ? '\r\n' : '\n';
	const lines = data.split(/\r?\n/);
	const start = lines.findIndex(line => /^\s*\[\s*server\s*\]\s*(?:#.*)?$/.test(line));
	const settings = { port: 9527, https: false, push_interval: 1, network_interval: 3, traffic_interval: 1 };

	if (start < 0) {
		if (changes)
			throw new Error(text('Missing [server] section', '缺少 [server] 配置段', '缺少 [server] 設定區段'));
		return settings;
	}

	let tls, hasCert = false, hasKey = false;
	const pending = Object.assign({}, changes);
	for (let i = start + 1; i < lines.length && !/^\s*\[/.test(lines[i]); i++) {
		const listen = lines[i].match(/^\s*listen\s*=\s*["'][^"']*:(\d+)["']/);
		if (listen)
			settings.port = Number(listen[1]);

		const option = lines[i].match(/^\s*tls_(enabled|cert_file|key_file)\s*=\s*(true|false|["'][^"']+["'])/);
		if (option) {
			if (option[1] === 'enabled') tls = option[2] === 'true';
			if (option[1] === 'cert_file') hasCert = true;
			if (option[1] === 'key_file') hasKey = true;
		}

		const match = lines[i].match(/^(\s*(push_interval|network_interval|traffic_interval)\s*=\s*)([+-]?\d+)(\s*(?:#.*)?)$/);
		if (!match)
			continue;

		const key = match[2];
		settings[key] = Number(match[3]);
		if (key in pending) {
			lines[i] = match[1] + pending[key] + match[4];
			delete pending[key];
		}
	}

	settings.https = tls === true || (tls == null && hasCert && hasKey);
	if (!changes)
		return settings;
	lines.splice(start + 1, 0, ...Object.keys(pending).map(key => key + ' = ' + pending[key]));
	return lines.join(eol);
}

return baseclass.extend({
	text: text,

	settings: function() {
		return fs.read(configPath).then(data => serverConfig(data));
	},

	saveIntervals: function(values) {
		// 保存前重新读取，避免覆盖设备中心在页面打开后修改的其他设置。
		return fs.read(configPath).then(data => fs.write(configPath, serverConfig(data, values), 384));
	},

	running: function() {
		return list('modemd').then(result => {
			const instances = (result.modemd || {}).instances || {};
			return Object.keys(instances).some(name => instances[name].running);
		});
	}
});
