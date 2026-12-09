'use strict';
/*
 * luci-app-quartzmodem — LuCI view shell (hand-written, not part of the Vue build)
 *
 * Responsibilities:
 *   1. inject the Vite bundle (root/www/luci-static/resources/quartzmodem/)
 *   2. expose a versioned host adapter to Vue: info/snapshot/signal/poll/t/notify
 *   3. show a readable error instead of a blank page when the bundle is missing
 *
 * The bundle contract is window.QuartzModem.mount(el, host); the bundle must not
 * import LuCI modules directly. Data comes only from the quartz-modem-api ubus
 * object (see utils/quartz-modem-api).
 */

'require view';
'require ui';
'require rpc';
'require poll';

var BUNDLE = 'quartzmodem/app.js';
var STYLES = 'quartzmodem/app.css';
var BUILD = '3e4e8eb5';

var callInfo = rpc.declare({ object: 'quartz-modem-api', method: 'info' });
var callSnapshot = rpc.declare({ object: 'quartz-modem-api', method: 'snapshot', params: [ 'modem' ] });
var callSignal = rpc.declare({ object: 'quartz-modem-api', method: 'signal', params: [ 'modem' ] });
var callNeighborGet = rpc.declare({ object: 'quartz-modem-api', method: 'neighbor_get', params: [ 'modem' ] });
var callCellLockSet = rpc.declare({ object: 'quartz-modem-api', method: 'cell_lock_set', params: [ 'modem', 'rat', 'pci', 'arfcn', 'band', 'scs', 'boot_hook' ] });
var callCellUnlock = rpc.declare({ object: 'quartz-modem-api', method: 'cell_unlock', params: [ 'modem' ] });
var callConfigGet = rpc.declare({ object: 'quartz-modem-api', method: 'config_get', params: [ 'modem' ] });
var callConfigSet = rpc.declare({ object: 'quartz-modem-api', method: 'config_set', params: [ 'modem', 'config' ] });
var callDial = rpc.declare({ object: 'quartz-modem-api', method: 'dial', params: [ 'modem', 'action' ] });
var callNetworkSet = rpc.declare({ object: 'quartz-modem-api', method: 'network_set', params: [ 'modem', 'prefer' ] });
var callLockbandGet = rpc.declare({ object: 'quartz-modem-api', method: 'lockband_get', params: [ 'modem' ] });
var callLockbandSet = rpc.declare({ object: 'quartz-modem-api', method: 'lockband_set', params: [ 'modem', 'class', 'bands' ] });
var callSmsList = rpc.declare({ object: 'quartz-modem-api', method: 'sms_list', params: [ 'modem', 'limit', 'offset' ] });
var callSmsSync = rpc.declare({ object: 'quartz-modem-api', method: 'sms_sync', params: [ 'modem' ] });
var callSmsSend = rpc.declare({ object: 'quartz-modem-api', method: 'sms_send', params: [ 'modem', 'recipient', 'content', 'conversation_contact' ] });
var callSmsDelete = rpc.declare({ object: 'quartz-modem-api', method: 'sms_delete', params: [ 'modem', 'ids' ] });
var callSmsMarkRead = rpc.declare({ object: 'quartz-modem-api', method: 'sms_mark_read', params: [ 'modem', 'ids' ] });
var callSmsStorage = rpc.declare({ object: 'quartz-modem-api', method: 'sms_storage_get', params: [ 'modem' ] });
var callSmsConfig = rpc.declare({ object: 'quartz-modem-api', method: 'sms_config_get', params: [ 'modem' ] });
var callSmsModems = rpc.declare({ object: 'quartz-modem-api', method: 'sms_modems' });
var callDiagGet = rpc.declare({ object: 'quartz-modem-api', method: 'diag_get', params: [ 'modem' ] });
var callDialLog = rpc.declare({ object: 'quartz-modem-api', method: 'dial_log', params: [ 'modem', 'lines' ] });
var callDialLogClear = rpc.declare({ object: 'quartz-modem-api', method: 'dial_log_clear', params: [ 'modem' ] });
var callAtCfg = rpc.declare({ object: 'quartz-modem-api', method: 'at_cfg', params: [ 'modem' ] });
var callAtSend = rpc.declare({ object: 'quartz-modem-api', method: 'at_send', params: [ 'modem', 'port', 'command' ] });
var callReboot = rpc.declare({ object: 'quartz-modem-api', method: 'reboot', params: [ 'modem', 'method' ] });
var callImeiSet = rpc.declare({ object: 'quartz-modem-api', method: 'imei_set', params: [ 'modem', 'imei', 'confirm' ] });
var callNetworkRestart = rpc.declare({ object: 'quartz-modem-api', method: 'network_restart', params: [ 'modem' ] });
var callSimSlots = rpc.declare({ object: 'quartz-modem-api', method: 'sim_slots', params: [ 'modem' ] });
var callSimSetSlot = rpc.declare({ object: 'quartz-modem-api', method: 'sim_set_slot', params: [ 'modem', 'slot' ] });
var callModemsAvailable = rpc.declare({ object: 'quartz-modem-api', method: 'modems_available' });
var callModemsScan = rpc.declare({ object: 'quartz-modem-api', method: 'modems_scan', params: [ 'type' ] });
var callModemRemove = rpc.declare({ object: 'quartz-modem-api', method: 'modem_remove', params: [ 'modem' ] });

function unwrap(promise) {
	return promise.then(function (res) {
		if (res && res.ok === true)
			return res.data;
		var err = new Error((res && res.error && res.error.message) || 'request failed');
		err.code = res && res.error && res.error.code;
		throw err;
	});
}

return view.extend({
	load() {
		return Promise.resolve();
	},

	render() {
		var self = this;
		var host = {
			version: BUILD,
			t: function (s) { return _(s); },
			info: function () { return unwrap(callInfo()); },
			snapshot: function (modem) { return unwrap(callSnapshot(modem)); },
			signal: function (modem) { return unwrap(callSignal(modem)); },
			neighborGet: function (modem) { return unwrap(callNeighborGet(modem)); },
			cellLockSet: function (modem, req) {
				req = req || {};
				return unwrap(callCellLockSet(modem, req.rat || 'NR', req.pci || '', req.arfcn || '', req.band || '', req.scs || '', !!req.bootHook));
			},
			cellUnlock: function (modem) { return unwrap(callCellUnlock(modem)); },
			configGet: function (modem) { return unwrap(callConfigGet(modem)); },
			configSet: function (modem, config) { return unwrap(callConfigSet(modem, config)); },
			dial: function (modem, action) { return unwrap(callDial(modem, action)); },
			networkSet: function (modem, prefer) { return unwrap(callNetworkSet(modem, prefer)); },
			lockbandGet: function (modem) { return unwrap(callLockbandGet(modem)); },
			lockbandSet: function (modem, klass, bands) { return unwrap(callLockbandSet(modem, klass, bands)); },
			smsList: function (modem, limit, offset) { return unwrap(callSmsList(modem, limit, offset)); },
			smsSync: function (modem) { return unwrap(callSmsSync(modem)); },
			smsSend: function (modem, recipient, content, contact) { return unwrap(callSmsSend(modem, recipient, content, contact)); },
			smsDelete: function (modem, ids) { return unwrap(callSmsDelete(modem, ids)); },
			smsMarkRead: function (modem, ids) { return unwrap(callSmsMarkRead(modem, ids)); },
			smsStorage: function (modem) { return unwrap(callSmsStorage(modem)); },
			smsConfig: function (modem) { return unwrap(callSmsConfig(modem)); },
			smsModems: function () { return unwrap(callSmsModems()); },
			diagGet: function (modem) { return unwrap(callDiagGet(modem)); },
			dialLog: function (modem, lines) { return unwrap(callDialLog(modem, lines)); },
			dialLogClear: function (modem) { return unwrap(callDialLogClear(modem)); },
			atCfg: function (modem) { return unwrap(callAtCfg(modem)); },
			atSend: function (modem, port, command) { return unwrap(callAtSend(modem, port, command)); },
			reboot: function (modem, method) { return unwrap(callReboot(modem, method)); },
			imeiSet: function (modem, imei, confirm) { return unwrap(callImeiSet(modem, imei, confirm)); },
			networkRestart: function (modem) { return unwrap(callNetworkRestart(modem)); },
			simSlots: function (modem) { return unwrap(callSimSlots(modem)); },
			simSetSlot: function (modem, slot) { return unwrap(callSimSetSlot(modem, slot)); },
			modemsAvailable: function () { return unwrap(callModemsAvailable()); },
			modemsScan: function (type) { return unwrap(callModemsScan(type)); },
			modemRemove: function (modem) { return unwrap(callModemRemove(modem)); },
			poll: function (fn, sec) {
				var wrapped = function () {
					if (document.hidden)
						return;
					return fn();
				};
				var onVis = function () {
					if (!document.hidden)
						fn();
				};
				document.addEventListener('visibilitychange', onVis);
				poll.add(wrapped, sec || 5);
				return function () {
					document.removeEventListener('visibilitychange', onVis);
					poll.remove(wrapped);
				};
			},
			notify: function (message, kind) {
				ui.addNotification(null, E('p', {}, String(message)), kind || 'info');
			}
		};

		var root = E('div', { 'id': 'qz-quartzmodem' });
		var bust = '?v=' + encodeURIComponent([ L.env.resource_version || '', BUILD ].filter(Boolean).join('-'));

		document.head.appendChild(E('link', {
			'rel': 'stylesheet',
			'href': L.resource(STYLES) + bust
		}));

		var script = E('script', { 'src': L.resource(BUNDLE) + bust, 'async': 'async' });
		script.onload = function () {
			if (!window.QuartzModem || typeof window.QuartzModem.mount !== 'function') {
				root.appendChild(self.errorBox(
					_('Modem console failed to render'),
					_('Bundle entry point window.QuartzModem.mount() is missing.')));
				return;
			}
			try {
				window.QuartzModem.mount(root, host);
			} catch (e) {
				root.appendChild(self.errorBox(_('Modem console failed to render'), String((e && e.message) || e)));
			}
		};
		script.onerror = function () {
			root.appendChild(self.errorBox(
				_('Modem console bundle is missing'),
				_('Build frontend/ and commit the bundle to root/www/luci-static/resources/quartzmodem/.')));
		};
		document.head.appendChild(script);
		return root;
	},

	errorBox(title, msg) {
		return E('div', { 'class': 'alert-message error' }, [
			E('h4', {}, title),
			E('p', {}, msg)
		]);
	},

	/* Read-only M1: suppress LuCI's save/apply footer. */
	handleSaveApply: null,
	handleSave: null,
	handleReset: null
});
