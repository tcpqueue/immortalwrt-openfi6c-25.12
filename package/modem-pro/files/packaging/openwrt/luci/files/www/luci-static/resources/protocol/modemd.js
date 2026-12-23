'use strict';
'require network';
'require form';

return network.registerProtocol('modemd', {
	getI18n: function() {
		return 'modemd (QMI / MBIM)';
	},

	getPackageName: function() {
		return 'modemd-pro';
	},

	renderFormOptions: function(s) {
		// LuCI supplies device, metric, defaultroute and delegate for wired devices.
		const dns = s.taboption('advanced', form.Flag, 'peerdns', _('Use DNS servers advertised by peer'));
		dns.default = dns.enabled;
	}
});
