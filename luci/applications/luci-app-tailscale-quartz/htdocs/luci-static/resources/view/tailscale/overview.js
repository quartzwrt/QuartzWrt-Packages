/* SPDX-License-Identifier: GPL-3.0-only
 *
 * luci-app-tailscale-quartz — QuartzWrt Tailscale console (WP-20)
 *
 * 数据面：
 *   quartz.tailscale.status / self_check / login / logout / apply / config_*
 *   （rpcd ucode；App 经 quartz-app-api 的 tailscale.* 转发项复用同一契约）
 *
 * 保存链路（本基座实测语义）：UCI set 即落盘，无 stage/apply/rollback；
 *   form.Map.save() → quartz.tailscale.apply（tailscale_helper apply）。
 *   不覆盖 form.Map.prototype.handleSave（该对象上不存在此方法，坑位 #88）。
 */

'use strict';
'require dom';
'require form';
'require fs';
'require network';
'require poll';
'require rpc';
'require uci';
'require ui';
'require view';

const callStatus = rpc.declare({
	object: 'quartz.tailscale', method: 'status', expect: { '': {} }
});
const callSelfCheck = rpc.declare({
	object: 'quartz.tailscale', method: 'self_check', expect: { '': {} }
});
const callLogin = rpc.declare({
	object: 'quartz.tailscale', method: 'login', expect: { '': {} }
});
const callLogout = rpc.declare({
	object: 'quartz.tailscale', method: 'logout', expect: { '': {} }
});
const callApply = rpc.declare({
	object: 'quartz.tailscale', method: 'apply', expect: { '': {} }
});
const callConfigGet = rpc.declare({
	object: 'quartz.tailscale', method: 'config_get', expect: { '': {} }
});
const callConfigSet = rpc.declare({
	object: 'quartz.tailscale', method: 'config_set', params: [ 'data' ], expect: { '': {} }
});

const STATE = {
	status: null,
	checks: [],
	config: null,
	ifaces: [],
	logs: { lines: [] },
	logPaused: false,
	currentTab: 'overview',
	pendingApply: false,
	lastCheckAt: 0,
	transientHold: 0,
	refreshing: false,
	eventsBound: false
};

/* ------------------------------------------------------------------ helpers */

function S(tag, attrs, children) {
	const el = document.createElementNS('http://www.w3.org/2000/svg', tag);
	for (const k in (attrs || {}))
		el.setAttribute(k, attrs[k]);
	(children || []).forEach(c => el.appendChild(c));
	return el;
}

const ICON_PATHS = {
	refresh: [ 'M20 11.5a8 8 0 1 0-2.34 5.66', 'M20 4.5v7h-7' ],
	copy: [ 'M8.5 8.5h11v11h-11z', 'M15.5 8.5v-2a2 2 0 0 0-2-2h-7a2 2 0 0 0-2 2v7a2 2 0 0 0 2 2h2' ],
	more: [ 'M5 12h.01', 'M12 12h.01', 'M19 12h.01' ],
	check: [ 'm5 12.5 4.3 4.3L19 6.8' ],
	alert: [ 'M12 4 21 19.5H3z', 'M12 9v4.5', 'M12 16.6v.1' ],
	x: [ 'm6 6 12 12', 'M18 6 6 18' ],
	external: [ 'M14 4.5h5.5V10', 'M19.5 4.5 11 13', 'M18 14.5v3a2 2 0 0 1-2 2H6.5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h3' ],
	key: [ 'M12 12h8.5', 'M17.5 12v3', 'M20.5 12v2' ],
	play: [ 'M8 5.5v13l10-6.5z' ],
	shield: [ 'M12 3.5 20 6v5.2c0 4.8-3.2 7.7-8 9.3-4.8-1.6-8-4.5-8-9.3V6z', 'm8.7 12 2.2 2.2 4.4-4.4' ],
	terminal: [ 'M4 5.5h16v13H4z', 'm7 9 3 3-3 3', 'M12.5 15H17' ],
	search: [ 'M10.8 4.5a6.3 6.3 0 1 0 0 12.6 6.3 6.3 0 0 0 0-12.6z', 'm15.5 15.5 4.2 4.2' ],
	pause: [ 'M9 6v12', 'M15 6v12' ],
	down: [ 'M12 4v16', 'M6.5 14.5 12 20l5.5-5.5' ],
	up: [ 'M12 20V4', 'M6.5 9.5 12 4l5.5 5.5' ],
	info: [ 'M12 3.5a8.5 8.5 0 1 0 0 17 8.5 8.5 0 0 0 0-17z', 'M12 11v5', 'M12 8v.1' ],
	phone: [ 'M7 3.5h10v17H7z', 'M10.5 17.5h3' ],
	laptop: [ 'M4.5 5h15v10h-15z', 'M3 18.5h18' ],
	router: [ 'M4 12.5h16v7H4z', 'M7.5 16h.1', 'M11 16h.1', 'M8 12.5V9', 'M16 12.5V9', 'M12 12.5V7' ]
};

function icon(name, cls) {
	const body = [];
	for (const d of (ICON_PATHS[name] || []))
		body.push(S('path', { d: d }));
	if (name === 'key') {
		body.unshift(S('circle', { cx: 8.5, cy: 12, r: 3.5 }));
	}
	if (name === 'play') {
		body.forEach(p => { p.setAttribute('fill', 'currentColor'); p.setAttribute('stroke', 'none'); });
	}
	if (name === 'more') {
		body.length = 0;
		[ 5, 12, 19 ].forEach(cx => {
			const c = S('circle', { cx: cx, cy: 12, r: 1.6 });
			c.setAttribute('fill', 'currentColor');
			c.setAttribute('stroke', 'none');
			body.push(c);
		});
	}
	return S('svg', {
		'class': 'qz-ts-icon ' + (cls || ''),
		viewBox: '0 0 24 24',
		fill: 'none',
		stroke: 'currentColor',
		'stroke-width': name === 'more' ? '2.6' : '1.7',
		'stroke-linecap': 'round',
		'stroke-linejoin': 'round',
		'aria-hidden': 'true'
	}, body);
}

function meshSvg() {
	const line = (d, cls) => S('path', { d: d, 'class': 'qz-ts-mesh-line ' + (cls || '') });
	const node = (cx, cy, r, core) => S('circle', {
		cx: cx, cy: cy, r: r, 'class': 'qz-ts-mesh-node' + (core ? ' core' : '')
	});
	return S('svg', {
		'class': 'qz-ts-mesh',
		viewBox: '0 0 168 70',
		'aria-hidden': 'true'
	}, [
		line('M34 37 H68'), line('M100 37 H134'),
		line('M34 37 C60 10, 108 10, 134 37', 'soft'),
		node(24, 37, 10), node(84, 37, 14, true), node(144, 37, 10)
	]);
}

function card(title, sub, body, actions) {
	return E('section', { 'class': 'qz-ts-card' }, [
		E('div', { 'class': 'qz-ts-card-head' }, [
			E('div', {}, [
				E('h3', { 'class': 'qz-ts-card-title' }, title),
				sub ? E('div', { 'class': 'qz-ts-card-sub' }, sub) : ''
			]),
			actions ? E('div', { 'class': 'qz-ts-card-actions' }, actions) : ''
		]),
		E('div', { 'class': 'qz-ts-card-body' }, body)
	]);
}

function chip(text, tone, id) {
	const attrs = { 'class': 'qz-ts-chip ' + (tone || '') };
	if (id) attrs.id = id;
	return E('span', attrs, [
		E('span', { 'class': 'qz-ts-chip-dot', 'aria-hidden': 'true' }),
		text
	]);
}

function kv(label, value, mono) {
	return E('div', { 'class': 'qz-ts-kv' }, [
		E('dt', {}, label),
		E('dd', { 'class': mono ? 'qz-ts-mono' : '' }, value == null || value === '' ? '—' : value)
	]);
}

function copyButton(getText, label) {
	const b = E('button', {
		'class': 'qz-ts-copy', type: 'button',
		title: label, 'aria-label': label
	}, icon('copy'));
	b.addEventListener('click', function() {
		const text = getText();
		if (!text || text === '—') return;
		copyText(text, label);
	});
	return b;
}

function copyText(text, label) {
	const done = function() {
		ui.addNotification(null, E('p', {}, _('%s copied.').format(label || _('Value'))), 'info');
	};
	const fallback = function() {
		const ta = E('textarea', { readonly: 'readonly', style: 'position:fixed;left:-9999px;top:0' });
		ta.value = text;
		document.body.appendChild(ta);
		ta.select();
		try { document.execCommand('copy'); done(); }
		catch (e) { ui.addNotification(null, E('p', {}, _('Copy failed; select the value manually.')), 'error'); }
		document.body.removeChild(ta);
	};
	if (navigator.clipboard && window.isSecureContext)
		navigator.clipboard.writeText(text).then(done, fallback);
	else
		fallback();
}

function stateOf(st) {
	if (!st || st.installed === false)
		return { key: 'error', tone: 'err', label: _('Not installed'), chip: _('Unavailable'), primary: _('Refresh'), action: 'refresh', badge: _('Unavailable') };
	if (!st.enabled)
		return { key: 'disabled', tone: 'idle', label: _('Disabled'), chip: _('Disabled'), primary: _('Enable Tailscale'), action: 'enable', badge: _('Disabled') };
	const bs = st.backend_state || '';
	if (bs === 'Running')
		return { key: 'running', tone: 'ok', label: _('Running'), chip: _('Node joined'), primary: _('Open console'), action: 'console', badge: _('Ready') };
	if (bs === 'NeedsLogin')
		return { key: 'needslogin', tone: 'warn', label: _('Sign-in required'), chip: _('Not signed in'), primary: _('Sign in'), action: 'login', badge: _('Sign-in required') };
	if (bs.indexOf('Error') === 0)
		return { key: 'error', tone: 'err', label: _('Connection error'), chip: _('Needs attention'), primary: _('Apply again'), action: 'apply', badge: _('Error') };
	if (st.running)
		return { key: 'starting', tone: 'starting', label: _('Starting'), chip: _('Waiting for daemon'), primary: _('Connecting…'), action: 'wait', badge: _('Starting') };
	return { key: 'stopped', tone: 'err', label: _('Not running'), chip: _('Stopped'), primary: _('Apply again'), action: 'apply', badge: _('Stopped') };
}

function checkTitle(id) {
	const titles = {
		daemon: _('Service running'),
		login: _('Signed in'),
		tailnet_ip: _('Tailnet address'),
		app_api: _('App API on 443'),
		firewall: _('Firewall access'),
		magicdns: _('MagicDNS'),
		app_pin: _('Certificate pinning (App)')
	};
	return titles[id] || id;
}

function fmtBytes(n) {
	n = Number(n) || 0;
	const units = [ 'B', 'KB', 'MB', 'GB', 'TB' ];
	let i = 0;
	while (n >= 1024 && i < units.length - 1) { n /= 1024; i++; }
	return (i ? n.toFixed(1) : String(n)) + ' ' + units[i];
}

function parseLogLine(line) {
	const m = line.match(/^\S+\s+(\S+\s+\d+\s+\S+)\s+\S+\s+(\S+)\s+(\S+):\s*(.*)$/);
	if (m) {
		let msg = m[4].replace(/^\d{4}\/\d{2}\/\d{2} \d{2}:\d{2}:\d{2} /, '');
		return { time: m[1], level: m[2], proc: m[3], msg: msg };
	}
	const parts = line.split(/\s+/).filter(Boolean);
	if (parts.length >= 6) {
		const level = parts[5];
		const start = level === 'daemon.notice' ? 10 : 9;
		let msg = parts.slice(start).join(' ');
		msg = msg.replace(/^\d{4}\/\d{2}\/\d{2} \d{2}:\d{2}:\d{2} /, '');
		return { time: parts[1] + ' ' + parts[2] + ' ' + parts[3], level: level, proc: '', msg: msg };
	}
	return { time: '', level: '', proc: '', msg: line };
}

function levelClass(level) {
	if (!level) return '';
	if (level.indexOf('err') !== -1) return 'err';
	if (level.indexOf('warn') !== -1) return 'warn';
	return 'ok';
}

/* ------------------------------------------------------------------ load */

async function readInterfaces() {
	try {
		const res = await fs.exec('/sbin/ip', [ '-s', '-j', 'ad' ]);
		if (res.code !== 0 || !res.stdout) return null;
		const interfaces = JSON.parse(res.stdout);
		return interfaces.filter(iface => /^tailscale[0-9]+$/.test(iface.ifname)).map(iface => {
			const info = { name: iface.ifname, mtu: iface.mtu, ipv4: '', ipv6: '', rx: 0, tx: 0 };
			(iface.addr_info || []).forEach(addr => {
				if (addr.family === 'inet' && !info.ipv4) info.ipv4 = addr.local;
				if (addr.family === 'inet6' && !info.ipv6) info.ipv6 = addr.local;
			});
			if (iface.stats64) {
				info.rx = iface.stats64.rx?.bytes || 0;
				info.tx = iface.stats64.tx?.bytes || 0;
			}
			return info;
		});
	} catch (e) {
		return null;
	}
}

async function readLogs() {
	const candidates = [ '/sbin/logread', '/usr/sbin/logread', '/usr/libexec/logread-ubox' ];
	let lastErr = null;
	for (const p of candidates) {
		try {
			const data = await fs.exec_direct(p, [ '-e', 'tailscale' ]);
			const lines = (data || '').trim().split(/\n/).filter(Boolean).map(parseLogLine)
				.filter(line => line.proc !== 'quartz-app-api');
			return { lines: lines };
		} catch (e) {
			lastErr = e;
		}
	}
	return { lines: [], error: lastErr ? (lastErr.message || String(lastErr)) : null };
}

async function getInterfaceSubnets() {
	try {
		const networks = await network.getNetworks();
		return [ ...new Set(
			networks
				.filter(ifc => [ 'lan', 'wan' ].includes(ifc.getName()))
				.flatMap(ifc => ifc.getIPAddrs())
				.filter(addr => addr.includes('/'))
				.map(addr => {
					const [ ip, cidr ] = addr.split('/');
					const ipParts = ip.split('.').map(Number);
					const mask = ~((1 << (32 - parseInt(cidr))) - 1);
					const subnetParts = ipParts.map((part, i) => (part & (mask >> (24 - i * 8))) & 255);
					return `${subnetParts.join('.')}/${cidr}`;
				})
		) ];
	} catch (e) {
		return [];
	}
}

function networkAddressOk(value) {
	const m = /^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})\/(\d{1,2})$/.exec(value || '');
	if (!m)
		return true; // IPv6/other forms: leave to Tailscale/backend
	const cidr = Number(m[5]);
	if (cidr < 0 || cidr > 32)
		return true;
	const ip = [ Number(m[1]), Number(m[2]), Number(m[3]), Number(m[4]) ];
	if (ip.some(part => part < 0 || part > 255))
		return false;
	for (let i = 0; i < 4; i++) {
		const bits = Math.min(8, Math.max(0, cidr - i * 8));
		const mask = bits === 0 ? 0 : (0xFF << (8 - bits)) & 0xFF;
		if ((ip[i] & mask) !== ip[i])
			return false;
	}
	return true;
}

/* ------------------------------------------------------------------ overview */

function buildRibbon(st) {
	const s = stateOf(st);
	const dot = E('span', { 'class': 'qz-ts-dot ' + s.tone, id: 'qz-ts-state-dot', 'aria-hidden': 'true' });
	const stateLabel = E('span', { id: 'qz-ts-state-label' }, s.label);
	const nodeName = E('span', { 'class': 'qz-ts-node', id: 'qz-ts-node' }, st.hostname || _('Router'));
	const stateChip = chip(s.chip, s.tone, 'qz-ts-state-chip');

	const ip = E('span', { 'class': 'qz-ts-mono qz-ts-ip', id: 'qz-ts-ip' }, st.ip4 || '—');
	const dns = E('span', { 'class': 'qz-ts-mono qz-ts-dns', id: 'qz-ts-dns' }, st.dns_name || _('Not joined'));
	const ipCopy = copyButton(() => STATE.status?.ip4, _('Copy tailnet IPv4'));
	const dnsCopy = copyButton(() => STATE.status?.dns_name, _('Copy MagicDNS name'));
	ipCopy.id = 'qz-ts-copy-ip';
	dnsCopy.id = 'qz-ts-copy-dns';

	const metaPeers = E('b', { id: 'qz-ts-meta-peers' }, String(st.peers_online ?? 0));
	const metaTailnet = E('b', { id: 'qz-ts-meta-tailnet' }, st.tailnet_name || '—');
	const metaVersion = E('span', { id: 'qz-ts-meta-version' }, st.version || '—');

	const primary = E('button', {
		'class': 'cbi-button cbi-button-action qz-ts-primary',
		id: 'qz-ts-primary', type: 'button'
	}, [ icon(s.action === 'login' ? 'key' : (s.action === 'enable' ? 'play' : 'external')), E('span', {}, s.primary) ]);
	primary.dataset.action = s.action;

	const refreshBtn = E('button', {
		'class': 'qz-ts-icon-btn', id: 'qz-ts-refresh', type: 'button',
		'aria-label': _('Refresh status'), title: _('Refresh status')
	}, icon('refresh'));
	const moreBtn = E('button', {
		'class': 'qz-ts-icon-btn', id: 'qz-ts-more', type: 'button',
		'aria-label': _('More actions'), 'aria-haspopup': 'menu', 'aria-expanded': 'false'
	}, icon('more'));
	const menu = E('div', { 'class': 'qz-ts-menu', id: 'qz-ts-menu', role: 'menu', hidden: true }, [
		E('button', { type: 'button', role: 'menuitem', id: 'qz-ts-menu-apply' }, [ icon('refresh', 'qz-ts-icon-sm'), _('Apply again') ]),
		E('button', { type: 'button', role: 'menuitem', id: 'qz-ts-menu-copy' }, [ icon('copy', 'qz-ts-icon-sm'), _('Copy diagnostics') ]),
		E('div', { 'class': 'qz-ts-menu-sep', role: 'separator' }),
		E('button', { type: 'button', role: 'menuitem', 'class': 'danger', id: 'qz-ts-menu-logout' }, [ icon('x', 'qz-ts-icon-sm'), _('Sign out and unbind') ])
	]);

	const ribbon = E('section', {
		'class': 'qz-ts-ribbon', id: 'qz-ts-ribbon', 'data-state': s.key,
		'aria-label': _('Tailscale status')
	}, [
		E('div', { 'class': 'qz-ts-ribbon-main' }, [
			E('div', { 'class': 'qz-ts-state-line' }, [ dot, stateLabel, E('span', { 'class': 'qz-ts-sep', 'aria-hidden': 'true' }), nodeName, stateChip ]),
			E('div', { 'class': 'qz-ts-identity' }, [
				E('span', { 'class': 'qz-ts-ip-line' }, [ ip, ipCopy ]),
				dns, dnsCopy
			]),
			E('div', { 'class': 'qz-ts-meta' }, [
				E('span', {}, [ metaPeers, ' ', _('peers online') ]),
				E('span', { 'class': 'qz-ts-sep-dot', 'aria-hidden': 'true' }),
				E('span', {}, [ 'tailnet ', metaTailnet ]),
				E('span', { 'class': 'qz-ts-sep-dot', 'aria-hidden': 'true' }),
				metaVersion
			])
		]),
		E('div', { 'class': 'qz-ts-ribbon-side' }, [
			meshSvg(),
			E('div', { 'class': 'qz-ts-ribbon-actions' }, [
				primary,
				refreshBtn,
				E('div', { 'class': 'qz-ts-more-wrap' }, [ moreBtn, menu ])
			])
		])
	]);

	return ribbon;
}

function buildTabs() {
	const items = [
		[ 'overview', _('Overview') ],
		[ 'settings', _('Settings') ],
		[ 'log', _('Logs') ]
	];
	const ul = E('ul', { 'class': 'cbi-tabmenu', role: 'tablist', 'aria-label': _('Tailscale pages') });
	items.forEach(function(item, i) {
		const a = E('a', {
			href: '#', role: 'tab', id: 'qz-ts-tab-' + item[0],
			'aria-selected': i === 0 ? 'true' : 'false',
			'aria-controls': 'qz-ts-panel-' + item[0],
			tabindex: i === 0 ? '0' : '-1'
		}, item[1]);
		a.addEventListener('click', function(ev) { ev.preventDefault(); selectTab(item[0], true); });
		a.addEventListener('keydown', function(ev) {
			const keys = items.map(x => x[0]);
			let next = null;
			if (ev.key === 'ArrowRight') next = (i + 1) % keys.length;
			if (ev.key === 'ArrowLeft') next = (i - 1 + keys.length) % keys.length;
			if (ev.key === 'Home') next = 0;
			if (ev.key === 'End') next = keys.length - 1;
			if (next != null) { ev.preventDefault(); selectTab(keys[next], true); }
		});
		ul.appendChild(E('li', { 'class': i === 0 ? 'cbi-tab' : '' }, a));
	});
	return E('div', { 'class': 'qz-ts-tabbar' }, [
		ul,
		E('div', { 'class': 'qz-ts-live' }, [
			E('span', { 'class': 'qz-ts-live-dot', 'aria-hidden': 'true' }),
			_('Refresh every 5 s'),
			' · ',
			E('span', { id: 'qz-ts-last-refresh' }, _('now'))
		])
	]);
}

function buildOverview(st, checks) {
	const remote = card(_('Remote access'), _('Quartz App uses its embedded tsnet node to reach this router on 443 — no system VPN, no public port.') + ' ' + _('The following checks are evaluated on the router.'),
		[
			E('div', { 'class': 'qz-ts-banner warn', id: 'qz-ts-banner-login', hidden: true }, [
				icon('alert'),
				E('div', {}, [ E('strong', {}, _('This router has not joined a tailnet') ), E('p', {}, _('Generate a login link and authorize this device in a browser. The network, firewall and MagicDNS glue is applied automatically after sign-in.')) ]),
				E('button', { 'class': 'cbi-button cbi-button-action', type: 'button', id: 'qz-ts-go-login' }, _('Sign in'))
			]),
			E('div', { 'class': 'qz-ts-banner err', id: 'qz-ts-banner-error', hidden: true }, [
				icon('alert'),
				E('div', {}, [ E('strong', {}, _('tailscaled is not healthy') ), E('p', { id: 'qz-ts-error-detail' }, _('Check the service and the logs tab, then apply again.')) ]),
				E('button', { 'class': 'cbi-button', type: 'button', id: 'qz-ts-error-apply' }, _('Apply again'))
			]),
			E('div', { 'class': 'qz-ts-banner info', id: 'qz-ts-banner-disabled', hidden: true }, [
				icon('info'),
				E('div', {}, [ E('strong', {}, _('Tailscale is disabled') ), E('p', {}, _('Enabling starts tailscaled and recreates the tailscale interface, firewall zone and dnsmasq forwarding. Identity and state are preserved.')) ]),
				E('button', { 'class': 'cbi-button cbi-button-action', type: 'button', id: 'qz-ts-enable' }, _('Enable'))
			]),
			E('div', { 'class': 'qz-ts-address-list' }, [
				E('div', { 'class': 'qz-ts-address' }, [ E('span', { 'class': 'qz-ts-address-label' }, _('tailnet IPv4') ), E('span', { 'class': 'qz-ts-mono', id: 'qz-ts-addr-ip' }, st.ip4 || '—'), copyButton(() => STATE.status?.ip4, _('Copy tailnet IPv4')) ]),
				E('div', { 'class': 'qz-ts-address' }, [ E('span', { 'class': 'qz-ts-address-label' }, _('MagicDNS') ), E('span', { 'class': 'qz-ts-mono', id: 'qz-ts-addr-dns' }, st.dns_name || _('Not joined')), copyButton(() => STATE.status?.dns_name, _('Copy MagicDNS name')) ])
			]),
			E('div', { 'class': 'qz-ts-checks', id: 'qz-ts-check-list', 'aria-label': _('Remote access self-check') }),
			E('div', { 'class': 'qz-ts-steps-title' }, _('Connect from the App')),
			E('div', { 'class': 'qz-ts-steps', id: 'qz-ts-steps' }, [
				step(1, _('Enable Tailscale'), _('Switch on this page or apply the helper')),
				step(2, _('Sign in'), _('Authorize this device in a browser')),
				step(3, _('Open App · Remote access'), _('Turn on the embedded tsnet node')),
				step(4, _('Add this address'), _('Paste the IPv4 or MagicDNS name'))
			])
		],
		[
			chip(stateOf(st).badge, stateOf(st).tone === 'ok' ? 'ok' : (stateOf(st).tone === 'warn' ? 'warn' : (stateOf(st).tone === 'err' ? 'err' : '')), 'qz-ts-remote-badge'),
			E('button', { 'class': 'cbi-button cbi-button-neutral', type: 'button', id: 'qz-ts-recheck' }, [ icon('shield', 'qz-ts-icon-sm'), _('Recheck') ])
		]
	);

	const iface = card(_('Interface & traffic'), _('Counters come from the kernel interface and reset when tailscaled restarts.') + ' ' + _('Live values only while the interface exists.'),
		[ E('div', { id: 'qz-ts-iface-body' }) ],
		[ chip('tailscale0', '', 'qz-ts-iface-chip') ]
	);

	const peers = card(_('Peers & network'), _('This device and the other machines in the same tailnet.') + ' ' + _('Online state comes from tailscale status.'),
		[
			E('div', { 'class': 'qz-ts-peer-list', id: 'qz-ts-peer-list' }),
			E('div', { 'class': 'qz-ts-empty', id: 'qz-ts-peers-empty', hidden: true }, [ E('strong', {}, _('Not joined to a tailnet') ), E('p', {}, _('After sign-in this list shows this router, phones, computers and any exit node.')) ]),
			E('dl', { 'class': 'qz-ts-kv-grid qz-ts-kv-grid-2' }, [
				kv(_('tailnet'), st.tailnet_name || '—', true),
				kv(_('Control plane'), (STATE.config?.login_server || 'tailscale.com'), true),
				kv(_('Exit node'), (STATE.config?.exit_node || _('None')), true),
				kv(_('Version'), st.version || '—', true)
			])
		],
		[ chip(String(st.peers_online ?? 0) + ' ' + _('online'), st.peers_online > 0 ? 'ok' : '', 'qz-ts-peers-chip') ]
	);

	const activity = card(_('Recent activity'), _('The latest tailscale log lines; the full log is on the Logs tab.'),
		[ E('div', { 'class': 'qz-ts-activity', id: 'qz-ts-activity' }) ],
		[ E('button', { 'class': 'cbi-button cbi-button-neutral', type: 'button', id: 'qz-ts-view-log' }, _('View logs')) ]
	);

	return E('div', { 'class': 'qz-ts-panel', id: 'qz-ts-panel-overview', role: 'tabpanel', 'aria-labelledby': 'qz-ts-tab-overview', tabindex: '0' }, [
		E('div', { 'class': 'qz-ts-grid' }, [
			E('div', { 'class': 'qz-ts-span-7' }, [ remote ]),
			E('div', { 'class': 'qz-ts-span-5' }, [ iface ]),
			E('div', { 'class': 'qz-ts-span-7' }, [ peers ]),
			E('div', { 'class': 'qz-ts-span-5' }, [ activity ])
		])
	]);
}

function step(n, title, sub) {
	return E('div', { 'class': 'qz-ts-step', 'data-step': n }, [
		E('span', { 'class': 'qz-ts-step-num' }, String(n)),
		E('strong', {}, title),
		E('small', {}, sub)
	]);
}

/* ------------------------------------------------------------------ settings */

function buildSettings(st, subnets) {
	const left = E('div', { 'class': 'qz-ts-settings-col' });
	const right = E('div', { 'class': 'qz-ts-settings-col' });
	const leftSlot = E('div', { 'class': 'qz-ts-map-slot' });
	const rightSlot = E('div', { 'class': 'qz-ts-map-slot' });
	left.appendChild(leftSlot);
	right.appendChild(rightSlot);

	const m1 = new form.Map('tailscale');
	m1.title = null;
	m1.description = null;

	const basic = m1.section(form.NamedSection, 'settings', 'settings', _('Basic'));
	basic.description = _('Saving runs tailscale_helper apply, which reconciles the interface, firewall and MagicDNS. Disabling keeps identity/state.');

	let o = basic.option(form.Flag, 'enabled', _('Enable Tailscale'));
	o.default = o.disabled;
	o.rmempty = false;
	o.description = _('The daemon is stopped and the glue removed while disabled; state and identity are preserved.');

	o = basic.option(form.Value, 'hostname', _('Device name'));
	o.datatype = 'hostname';
	o.placeholder = _('Leave empty to use the system hostname');
	o.rmempty = true;

	o = basic.option(form.Value, 'port', _('Port'));
	o.datatype = 'port';
	o.default = '41641';
	o.rmempty = false;

	o = basic.option(form.ListValue, 'fw_mode', _('Firewall mode'));
	o.value('nftables', 'nftables');
	o.value('iptables', 'iptables');
	o.default = 'nftables';
	o.rmempty = false;

	o = basic.option(form.Flag, 'log_stdout', _('StdOut log'));
	o.default = o.enabled;
	o.rmempty = false;

	o = basic.option(form.Flag, 'log_stderr', _('StdErr log'));
	o.default = o.enabled;
	o.rmempty = false;

	o = basic.option(form.Flag, 'ssh', _('SSH'));
	o.description = _('Run an SSH server on this machine and expose it to the tailnet.');
	o.default = o.disabled;
	o.rmempty = false;

	o = basic.option(form.Flag, 'shields_up', _('Shields Up'));
	o.description = _('Block all incoming connections from the tailnet.');
	o.default = o.disabled;
	o.rmempty = false;

	const routing = m1.section(form.NamedSection, 'settings', 'settings', _('Routing & access'));
	routing.description = _('Only expose the subnets that need to be reachable. Access control selects the tailnet ↔ LAN/WAN forwarding directions.');

	o = routing.option(form.Flag, 'accept_routes', _('Accept routes'));
	o.description = _('Accept subnet routes advertised by other nodes.');
	o.default = o.disabled;
	o.rmempty = false;

	o = routing.option(form.ListValue, 'exit_node', _('Exit node'));
	o.description = _('Send the default route through a machine in the tailnet.');
	o.value('', _('None'));
	(st.exit_nodes || []).forEach(node => o.value(node, node));
	const curExit = STATE.config?.exit_node;
	if (curExit && !(st.exit_nodes || []).includes(curExit))
		o.value(curExit, curExit + ' (' + _('configured') + ')');
	if (!(st.exit_nodes || []).length)
		o.description = _('No online exit nodes; only None is available.');
	o.default = '';
	o.depends('advertise_exit_node', '0');
	o.rmempty = true;

	o = routing.option(form.Flag, 'advertise_exit_node', _('Offer as exit node'));
	o.description = _('Offer this router as an exit node for outbound internet traffic from the tailnet.');
	o.default = o.disabled;
	o.rmempty = false;

	o = routing.option(form.DynamicList, 'advertise_routes', _('Advertise subnets'));
	o.description = _('Expose physical network routes into Tailscale, e.g. 10.0.0.0/24.') + ' '
		+ _('Use the network address (e.g. 192.168.1.0/24, not 192.168.1.1/24).') + ' '
		+ _('After saving, approve the route in the Tailscale admin console (Machines → this device → Edit route settings).');
	(subnets || []).forEach(subnet => o.value(subnet, subnet));
	o.validate = function(section_id, value) {
		return networkAddressOk(value) ? true : _('Use the network address, e.g. 192.168.1.0/24.');
	};
	o.rmempty = true;

	o = routing.option(form.Flag, 'disable_snat_subnet_routes', _('Site to site'));
	o.description = _('Disable SNAT so both subnets can communicate at layer 3.') + ' '
		+ _('The peer must also accept this router\'s advertised subnet for the return path.');
	o.default = o.disabled;
	o.depends('accept_routes', '1');
	o.rmempty = false;

	o = routing.option(form.DynamicList, 'subnet_routes', _('Accept subnets'));
	o.description = _('Subnet routes advertised by other nodes.') + ' '
		+ _('Use the network address (e.g. 10.0.0.0/24).');
	(st.subnet_routes || []).forEach(route => o.value(route, route));
	o.validate = function(section_id, value) {
		return networkAddressOk(value) ? true : _('Use the network address, e.g. 10.0.0.0/24.');
	};
	o.rmempty = true;
	o.depends('disable_snat_subnet_routes', '1');

	o = routing.option(form.MultiValue, 'access', _('Access control'));
	o.value('ts_ac_lan', _('Tailscale → LAN'));
	o.value('ts_ac_wan', _('Tailscale → WAN'));
	o.value('lan_ac_ts', _('LAN → Tailscale'));
	o.value('wan_ac_ts', _('WAN → Tailscale'));
	o.default = 'ts_ac_lan ts_ac_wan lan_ac_ts';
	o.rmempty = true;

	m1.render().then(function(node) {
		leftSlot.appendChild(node);
	}).catch(function(err) {
		leftSlot.appendChild(E('div', { 'class': 'qz-ts-empty' }, [ E('strong', {}, _('Could not load the form') ), E('p', {}, err.message || String(err)) ]));
	});

	const m2 = new form.Map('tailscale');
	m2.title = null;
	m2.description = null;
	const server = m2.section(form.NamedSection, 'settings', 'settings', _('Server'));
	server.description = _('Use the official control plane by default, or point at a self-hosted headscale instance.');

	o = server.option(form.Value, 'login_server', _('Control server'));
	o.description = _('Leave empty for the official Tailscale control plane. A headscale URL must include http:// or https://.');
	o.datatype = 'string';
	o.placeholder = 'https://headscale.example.com';
	o.rmempty = true;

	o = server.option(form.Value, 'authkey', _('Auth key'));
	o.description = _('Optional, used only for the first login. The key is stored in plain text in /etc/config/tailscale; prefer interactive sign-in and clear it afterwards.');
	o.password = true;
	o.placeholder = 'tskey-auth-…';
	o.rmempty = true;

	m2.render().then(function(node) {
		rightSlot.appendChild(node);
	}).catch(function(err) {
		rightSlot.appendChild(E('div', { 'class': 'qz-ts-empty' }, [ E('strong', {}, _('Could not load the form') ), E('p', {}, err.message || String(err)) ]));
	});

	right.appendChild(card(_('Configuration status'), _('Read-only values from UCI and the daemon.'),
		[ E('dl', { 'class': 'qz-ts-kv-grid' }, [
			kv(_('Backend'), st.backend_state || '—', true),
			kv(_('Tailnet'), st.tailnet_name || '—', true),
			kv(_('Access'), (STATE.config?.access || []).join(' ') || '—', true),
			kv(_('Version'), st.version || '—', true)
		]) ],
		[ chip(st.enabled ? _('Enabled') : _('Disabled'), st.enabled ? 'ok' : '', 'qz-ts-config-chip') ]
	));

	right.appendChild(card(_('Danger zone'), _('These actions affect the remote-access path and require confirmation where needed.'),
		[
			dangerRow(_('Apply again'), _('Reconcile tailscaled, firewall and dnsmasq with the current UCI.'), E('button', { 'class': 'cbi-button', type: 'button', id: 'qz-ts-danger-apply' }, _('Apply'))),
			dangerRow(_('Sign out and unbind'), _('Remove identity and the MagicDNS/network/firewall glue.'), E('button', { 'class': 'cbi-button cbi-button-negative', type: 'button', id: 'qz-ts-danger-logout' }, _('Sign out'))),
			dangerRow(_('Disable Tailscale'), _('Stop the daemon and clean the glue; state is kept for the next enable.'), E('button', { 'class': 'cbi-button cbi-button-negative', type: 'button', id: 'qz-ts-danger-disable' }, _('Disable')))
		]
	));

	const grid = E('div', { 'class': 'qz-ts-settings-grid' }, [ left, right ]);
	const savebar = E('div', { 'class': 'qz-ts-savebar', id: 'qz-ts-savebar' }, [
		E('div', { 'class': 'qz-ts-savebar-copy' }, [ _('Saving runs tailscale_helper apply. '), E('strong', { id: 'qz-ts-save-status' }, _('Ready')) ]),
		E('div', { 'class': 'qz-ts-savebar-actions' }, [
			E('button', { 'class': 'cbi-button', type: 'button', id: 'qz-ts-reset' }, _('Reset')),
			E('button', { 'class': 'cbi-button cbi-button-apply', type: 'button', id: 'qz-ts-save' }, _('Save & apply'))
		])
	]);

	return E('div', { 'class': 'qz-ts-panel', id: 'qz-ts-panel-settings', role: 'tabpanel', 'aria-labelledby': 'qz-ts-tab-settings', tabindex: '0', hidden: true }, [ grid, savebar ]);
}

function dangerRow(title, desc, button) {
	return E('div', { 'class': 'qz-ts-danger-row' }, [
		E('div', {}, [ E('strong', {}, title), E('p', {}, desc) ]),
		button
	]);
}

/* ------------------------------------------------------------------ logs */

function buildLog() {
	const filter = E('input', {
		'class': 'cbi-input-text', type: 'search', id: 'qz-ts-log-filter',
		placeholder: _('Filter by keyword, e.g. derp, dns, error'),
		'aria-label': _('Filter logs')
	});
	const pause = E('button', { 'class': 'cbi-button', type: 'button', id: 'qz-ts-log-pause' }, [ icon('pause', 'qz-ts-icon-sm'), _('Pause') ]);
	const refresh = E('button', { 'class': 'cbi-button', type: 'button', id: 'qz-ts-log-refresh' }, [ icon('refresh', 'qz-ts-icon-sm'), _('Refresh') ]);
	const head = E('button', { 'class': 'cbi-button', type: 'button', id: 'qz-ts-log-head' }, _('Head'));
	const tail = E('button', { 'class': 'cbi-button', type: 'button', id: 'qz-ts-log-tail' }, _('Tail'));
	const status = E('span', { 'class': 'qz-ts-log-status', id: 'qz-ts-log-status' }, [ E('span', { 'class': 'qz-ts-live-dot', 'aria-hidden': 'true' }), _('Live') ]);
	const view = E('div', { 'class': 'qz-ts-log-view', id: 'qz-ts-log', tabindex: '0', 'aria-label': _('Tailscale log lines') });
	const count = E('span', { id: 'qz-ts-log-count' }, _('No log lines'));
	const clear = E('button', { 'class': 'cbi-button cbi-button-neutral', type: 'button', id: 'qz-ts-log-clear' }, _('Clear filter'));

	return E('div', { 'class': 'qz-ts-panel', id: 'qz-ts-panel-log', role: 'tabpanel', 'aria-labelledby': 'qz-ts-tab-log', tabindex: '0', hidden: true }, [
		card(_('Tailscale logs'), _('Only lines matching logread -e tailscale are shown; filtering happens in the browser.'),
			[
				E('div', { 'class': 'qz-ts-log-toolbar' }, [ E('div', { 'class': 'qz-ts-log-search' }, [ icon('search', 'qz-ts-icon-sm'), filter ]), pause, refresh, head, tail, status ]),
				view,
				E('div', { 'class': 'qz-ts-log-foot' }, [ count, clear ])
			],
			[ chip('logread -e tailscale', 'mono') ]
		)
	]);
}

/* ------------------------------------------------------------------ render */

const STYLE = `
.qz-ts-page { min-width: 0; }
.qz-ts-page [hidden] { display: none !important; }
.qz-ts-icon { width: 16px; height: 16px; flex: none; display: block; }
.qz-ts-icon-sm { width: 14px; height: 14px; }
.qz-ts-mono { font-family: var(--qz-font-mono, monospace); font-variant-numeric: tabular-nums; letter-spacing: -.01em; }
.qz-ts-ribbon { position: relative; display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: 18px; align-items: center; padding: 18px 20px; margin-bottom: 14px; background: var(--qz-bg-panel, #fff); border: 1px solid var(--qz-border, rgba(127,127,127,.18)); border-radius: var(--qz-radius, 12px); }
.qz-ts-ribbon-main { min-width: 0; }
.qz-ts-state-line { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.qz-ts-dot { width: 8px; height: 8px; border-radius: 50%; background: var(--qz-text-3, rgba(127,127,127,.5)); box-shadow: 0 0 0 3px var(--qz-hover, rgba(127,127,127,.08)); }
.qz-ts-dot.ok { background: var(--qz-ok, #248a3d); box-shadow: 0 0 0 3px var(--qz-ok-soft, rgba(36,138,61,.12)); }
.qz-ts-dot.warn { background: var(--qz-warn, #b25000); box-shadow: 0 0 0 3px var(--qz-warn-soft, rgba(178,80,0,.12)); }
.qz-ts-dot.err { background: var(--qz-err, #d70015); box-shadow: 0 0 0 3px var(--qz-err-soft, rgba(215,0,21,.12)); }
.qz-ts-dot.starting { background: var(--qz-accent, #007aff); box-shadow: 0 0 0 3px var(--qz-focus, rgba(0,122,255,.2)); }
#qz-ts-state-label { font-size: 12.5px; font-weight: 600; }
.qz-ts-node { font-size: 12.5px; font-weight: 550; }
.qz-ts-sep { width: 1px; height: 13px; background: var(--qz-border-strong, rgba(127,127,127,.25)); }
.qz-ts-sep-dot { width: 3px; height: 3px; border-radius: 50%; background: var(--qz-text-3, rgba(127,127,127,.5)); }
.qz-ts-identity { display: flex; align-items: baseline; gap: 10px; flex-wrap: wrap; margin-top: 7px; min-width: 0; }
.qz-ts-ip-line { display: inline-flex; align-items: center; gap: 6px; min-width: 0; }
.qz-ts-ip { font-size: 21px; line-height: 1.15; font-weight: 600; letter-spacing: -.02em; }
.qz-ts-dns { font-size: 12px; color: var(--qz-text-2, rgba(127,127,127,.8)); overflow-wrap: anywhere; }
.qz-ts-copy, .qz-ts-icon-btn { width: 28px; height: 28px; display: inline-grid; place-items: center; padding: 0; border: 1px solid transparent; border-radius: 7px; background: transparent; color: var(--qz-text-2, rgba(127,127,127,.8)); }
.qz-ts-copy:hover, .qz-ts-icon-btn:hover { background: var(--qz-hover, rgba(127,127,127,.08)); color: var(--qz-text, #111); }
.qz-ts-copy:disabled { opacity: .38; cursor: not-allowed; }
.qz-ts-meta { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; margin-top: 7px; color: var(--qz-text-2, rgba(127,127,127,.8)); font-size: 11.5px; }
.qz-ts-meta b { color: var(--qz-text, #111); font-weight: 600; }
.qz-ts-ribbon-side { display: flex; align-items: center; gap: 16px; min-width: 0; }
.qz-ts-mesh { width: 154px; height: 64px; flex: 0 0 auto; overflow: visible; }
.qz-ts-mesh-line { stroke: var(--qz-border-strong, rgba(127,127,127,.25)); stroke-width: 1.2; fill: none; }
.qz-ts-mesh-line.soft { stroke-dasharray: 3 4; stroke: var(--qz-text-3, rgba(127,127,127,.5)); }
.qz-ts-mesh-node { fill: var(--qz-bg-well, #f2f2f7); stroke: var(--qz-border-strong, rgba(127,127,127,.25)); stroke-width: 1.2; }
.qz-ts-mesh-node.core { fill: var(--qz-focus, rgba(0,122,255,.2)); stroke: var(--qz-accent, #007aff); }
.qz-ts-ribbon[data-state="disabled"] .qz-ts-mesh, .qz-ts-ribbon[data-state="starting"] .qz-ts-mesh { opacity: .42; }
.qz-ts-ribbon-actions { display: flex; align-items: center; gap: 6px; }
.qz-ts-primary { white-space: nowrap; }
.qz-ts-more-wrap { position: relative; }
.qz-ts-menu { position: absolute; right: 0; top: calc(100% + 6px); z-index: 60; min-width: 188px; padding: 5px; background: var(--qz-bg-raised, #fff); border: 1px solid var(--qz-border-strong, rgba(127,127,127,.25)); border-radius: 10px; box-shadow: var(--qz-shadow-raised, 0 2px 8px rgba(0,0,0,.1)); }
.qz-ts-menu button { width: 100%; display: flex; align-items: center; gap: 8px; padding: 7px 8px; border: 0; border-radius: 6px; background: transparent; color: var(--qz-text, #111); font-size: 12px; text-align: left; }
.qz-ts-menu button:hover { background: var(--qz-hover, rgba(127,127,127,.08)); }
.qz-ts-menu button.danger { color: var(--qz-err-text, #d70015); }
.qz-ts-menu-sep { height: 1px; margin: 4px 6px; background: var(--qz-border, rgba(127,127,127,.18)); }
.qz-ts-tabbar { display: flex; align-items: center; justify-content: space-between; gap: 12px; margin: 0 0 14px; flex-wrap: wrap; }
.qz-ts-tabbar .cbi-tabmenu { margin-bottom: 0; }
.qz-ts-live { display: inline-flex; align-items: center; gap: 6px; color: var(--qz-text-2, rgba(127,127,127,.8)); font-size: 11px; white-space: nowrap; }
.qz-ts-live-dot { width: 6px; height: 6px; border-radius: 50%; background: var(--qz-ok, #248a3d); }
.qz-ts-live-dot.paused { background: var(--qz-warn, #b25000); }
.qz-ts-grid { display: grid; grid-template-columns: repeat(12, minmax(0, 1fr)); gap: 14px; align-items: stretch; }
.qz-ts-span-7 { grid-column: span 7; min-width: 0; }
.qz-ts-span-5 { grid-column: span 5; min-width: 0; }
.qz-ts-card { min-width: 0; display: flex; flex-direction: column; height: 100%; background: var(--qz-bg-panel, #fff); border: 1px solid var(--qz-border, rgba(127,127,127,.18)); border-radius: var(--qz-radius, 12px); padding: 16px 18px; }
.qz-ts-card-head { display: flex; align-items: flex-start; justify-content: space-between; gap: 14px; padding-bottom: 12px; margin-bottom: 13px; border-bottom: 1px solid var(--qz-border, rgba(127,127,127,.18)); }
.qz-ts-card-title { margin: 0; font-size: 14.5px; font-weight: 600; }
.qz-ts-card-sub { margin-top: 3px; font-size: 12px; color: var(--qz-text-2, rgba(127,127,127,.8)); line-height: 1.5; }
.qz-ts-card-actions { display: flex; align-items: center; gap: 6px; flex: 0 0 auto; }
.qz-ts-card-body { flex: 1; min-width: 0; display: flex; flex-direction: column; }
.qz-ts-chip { display: inline-flex; align-items: center; gap: 5px; min-height: 22px; padding: 1px 8px; border: 1px solid var(--qz-border, rgba(127,127,127,.18)); border-radius: 6px; background: var(--qz-bg-well, #f2f2f7); color: var(--qz-text-2, rgba(127,127,127,.8)); font-size: 11px; font-weight: 500; white-space: nowrap; }
.qz-ts-chip.ok { color: var(--qz-ok, #248a3d); background: var(--qz-ok-soft, rgba(36,138,61,.12)); border-color: transparent; }
.qz-ts-chip.warn { color: var(--qz-warn-text, #9a4d00); background: var(--qz-warn-soft, rgba(178,80,0,.12)); border-color: transparent; }
.qz-ts-chip.err { color: var(--qz-err-text, #c8141f); background: var(--qz-err-soft, rgba(215,0,21,.12)); border-color: transparent; }
.qz-ts-chip.mono { font-family: var(--qz-font-mono, monospace); font-size: 10.5px; }
.qz-ts-chip-dot { width: 5px; height: 5px; border-radius: 50%; background: currentColor; }
.qz-ts-banner { display: flex; align-items: flex-start; gap: 10px; padding: 11px 12px; margin-bottom: 13px; border: 1px solid var(--qz-border, rgba(127,127,127,.18)); border-radius: 10px; background: var(--qz-bg-well, #f2f2f7); }
.qz-ts-banner > .qz-ts-icon { margin-top: 1px; }
.qz-ts-banner strong { display: block; font-size: 12.5px; font-weight: 600; }
.qz-ts-banner p { margin: 2px 0 0; font-size: 11.5px; color: var(--qz-text-2, rgba(127,127,127,.8)); line-height: 1.5; }
.qz-ts-banner > .cbi-button { margin-left: auto; flex: 0 0 auto; }
.qz-ts-banner.warn { background: var(--qz-warn-soft, rgba(178,80,0,.12)); border-color: transparent; color: var(--qz-warn-text, #9a4d00); }
.qz-ts-banner.err { background: var(--qz-err-soft, rgba(215,0,21,.12)); border-color: transparent; color: var(--qz-err-text, #c8141f); }
.qz-ts-banner.info { background: var(--qz-focus, rgba(0,122,255,.12)); border-color: transparent; color: var(--qz-accent-text, #0062cc); }
.qz-ts-banner.warn p, .qz-ts-banner.err p, .qz-ts-banner.info p { color: inherit; opacity: .82; }
.qz-ts-address-list { display: flex; flex-direction: column; }
.qz-ts-address { display: flex; align-items: center; gap: 12px; min-width: 0; padding: 8px 0; border-bottom: 1px solid var(--qz-border, rgba(127,127,127,.18)); }
.qz-ts-address:last-child { border-bottom: 0; }
.qz-ts-address-label { flex: 0 0 94px; font-size: 11px; font-weight: 500; color: var(--qz-text-2, rgba(127,127,127,.8)); }
.qz-ts-address > .qz-ts-mono { flex: 1; min-width: 0; font-size: 12px; overflow-wrap: anywhere; }
.qz-ts-checks { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 1px 18px; margin-top: 8px; }
.qz-ts-check { display: flex; align-items: flex-start; gap: 8px; padding: 7px 0; min-width: 0; border-bottom: 1px solid var(--qz-border, rgba(127,127,127,.18)); }
.qz-ts-check-mark { width: 16px; height: 16px; display: grid; place-items: center; flex: 0 0 auto; margin-top: 1px; border-radius: 50%; background: var(--qz-bg-well, #f2f2f7); color: var(--qz-text-2, rgba(127,127,127,.8)); }
.qz-ts-check.ok .qz-ts-check-mark { color: var(--qz-ok, #248a3d); background: var(--qz-ok-soft, rgba(36,138,61,.12)); }
.qz-ts-check.warn .qz-ts-check-mark { color: var(--qz-warn-text, #9a4d00); background: var(--qz-warn-soft, rgba(178,80,0,.12)); }
.qz-ts-check.err .qz-ts-check-mark { color: var(--qz-err-text, #c8141f); background: var(--qz-err-soft, rgba(215,0,21,.12)); }
.qz-ts-check-copy { min-width: 0; }
.qz-ts-check-copy strong { display: block; font-size: 12px; font-weight: 550; }
.qz-ts-check-copy small { display: block; margin-top: 1px; font-size: 11px; color: var(--qz-text-2, rgba(127,127,127,.8)); line-height: 1.5; overflow-wrap: anywhere; }
.qz-ts-steps-title { margin: 14px 0 8px; font-size: 12px; color: var(--qz-text-2, rgba(127,127,127,.8)); }
.qz-ts-steps { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 8px; }
.qz-ts-step { position: relative; padding-top: 20px; min-width: 0; }
.qz-ts-step::before { content: ""; position: absolute; top: 0; left: 0; right: 0; height: 2px; border-radius: 2px; background: var(--qz-border, rgba(127,127,127,.18)); }
.qz-ts-step-num { position: absolute; z-index: 1; top: -8px; left: 0; width: 18px; height: 18px; display: grid; place-items: center; border-radius: 50%; background: var(--qz-bg-raised, #fff); border: 1px solid var(--qz-border, rgba(127,127,127,.18)); color: var(--qz-text-2, rgba(127,127,127,.8)); font-family: var(--qz-font-mono, monospace); font-size: 10px; font-weight: 600; }
.qz-ts-step.done::before { background: var(--qz-ok, #248a3d); }
.qz-ts-step.done .qz-ts-step-num { background: var(--qz-bg-raised, #fff); background: color-mix(in srgb, var(--qz-ok) 12%, var(--qz-bg-raised, #fff)); border-color: color-mix(in srgb, var(--qz-ok) 35%, transparent); color: var(--qz-ok, #248a3d); }
.qz-ts-step.active::before { background: var(--qz-accent, #007aff); }
.qz-ts-step.active .qz-ts-step-num { background: var(--qz-accent, #007aff); border-color: transparent; color: #fff; z-index: 1; }
.qz-ts-step strong { display: block; font-size: 11.5px; font-weight: 550; }
.qz-ts-step small { display: block; margin-top: 1px; font-size: 10.5px; color: var(--qz-text-2, rgba(127,127,127,.8)); line-height: 1.5; }
.qz-ts-metrics { display: grid; grid-template-columns: 1fr 1fr; gap: 12px; margin-bottom: 12px; }
.qz-ts-metric { padding: 10px 12px; border: 1px solid var(--qz-border, rgba(127,127,127,.18)); border-radius: 9px; background: var(--qz-bg-well, #f2f2f7); min-width: 0; }
.qz-ts-metric-label { display: flex; align-items: center; gap: 5px; font-size: 10.5px; font-weight: 500; color: var(--qz-text-2, rgba(127,127,127,.8)); }
.qz-ts-metric-value { margin-top: 3px; font-family: var(--qz-font-mono, monospace); font-size: 18px; font-weight: 600; letter-spacing: -.02em; }
.qz-ts-kv-grid { display: grid; gap: 0 20px; margin: 0; }
.qz-ts-kv-grid-2 { grid-template-columns: repeat(2, minmax(0, 1fr)); }
.qz-ts-kv { display: flex; align-items: baseline; justify-content: space-between; gap: 10px; padding: 7px 0; border-bottom: 1px solid var(--qz-border, rgba(127,127,127,.18)); min-width: 0; }
.qz-ts-kv dt { font-size: 11.5px; color: var(--qz-text-2, rgba(127,127,127,.8)); white-space: nowrap; }
.qz-ts-kv dd { margin: 0; min-width: 0; font-size: 12px; text-align: right; overflow-wrap: anywhere; }
.qz-ts-kv dd.qz-ts-mono { font-size: 11.5px; }
.qz-ts-routes { margin-top: 12px; }
.qz-ts-chip-row { display: flex; flex-wrap: wrap; gap: 6px; margin-top: 6px; }
.qz-ts-peer-list { display: flex; flex-direction: column; }
.qz-ts-peer { display: flex; align-items: center; gap: 9px; padding: 8px 0; border-bottom: 1px solid var(--qz-border, rgba(127,127,127,.18)); min-width: 0; }
.qz-ts-peer:last-child { border-bottom: 0; }
.qz-ts-peer-icon { width: 26px; height: 26px; display: grid; place-items: center; border-radius: 7px; background: var(--qz-bg-well, #f2f2f7); border: 1px solid var(--qz-border, rgba(127,127,127,.18)); color: var(--qz-text-2, rgba(127,127,127,.8)); flex: 0 0 auto; }
.qz-ts-peer-main { min-width: 0; flex: 1; line-height: 1.4; }
.qz-ts-peer-main strong { display: block; font-size: 12px; font-weight: 550; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.qz-ts-peer-main small { display: block; font-size: 10.5px; color: var(--qz-text-2, rgba(127,127,127,.8)); overflow-wrap: anywhere; }
.qz-ts-peer-state { display: flex; align-items: center; gap: 5px; font-size: 10.5px; color: var(--qz-text-2, rgba(127,127,127,.8)); white-space: nowrap; }
.qz-ts-peer-dot { width: 5px; height: 5px; border-radius: 50%; background: var(--qz-ok, #248a3d); }
.qz-ts-peer-state.off .qz-ts-peer-dot { background: var(--qz-text-3, rgba(127,127,127,.5)); }
.qz-ts-activity { display: flex; flex-direction: column; gap: 2px; font-family: var(--qz-font-mono, monospace); font-size: 10.5px; line-height: 1.6; color: var(--qz-text-2, rgba(127,127,127,.8)); }
.qz-ts-activity-line { display: flex; gap: 8px; min-width: 0; }
.qz-ts-activity-time { flex: 0 0 auto; color: var(--qz-text-3, rgba(127,127,127,.5)); }
.qz-ts-activity-msg { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.qz-ts-activity-msg.ok { color: var(--qz-ok, #248a3d); }
.qz-ts-activity-msg.warn { color: var(--qz-warn-text, #9a4d00); }
.qz-ts-activity-msg.err { color: var(--qz-err-text, #c8141f); }
.qz-ts-empty { display: flex; flex: 1; flex-direction: column; justify-content: center; gap: 4px; padding: 6px 0; }
#qz-ts-iface-body, #qz-ts-activity { display: flex; flex: 1; flex-direction: column; min-width: 0; }
.qz-ts-empty strong { font-size: 12.5px; font-weight: 550; }
.qz-ts-empty p { margin: 0; font-size: 11.5px; color: var(--qz-text-2, rgba(127,127,127,.8)); line-height: 1.5; }
.qz-ts-settings-grid { display: grid; grid-template-columns: minmax(0, 1.55fr) minmax(0, 1fr); gap: 14px; align-items: start; }
.qz-ts-settings-col { display: flex; flex-direction: column; gap: 14px; min-width: 0; }
.qz-ts-settings-col .cbi-map { margin: 0; }
.qz-ts-settings-col .cbi-map > h2, .qz-ts-settings-col .cbi-map-descr { display: none; }
.qz-ts-settings-col .cbi-section { margin-bottom: 14px; }
.qz-ts-settings-col .cbi-section:last-child { margin-bottom: 0; }
.qz-ts-danger-row { display: flex; align-items: center; justify-content: space-between; gap: 12px; padding: 10px 0; border-bottom: 1px solid var(--qz-border, rgba(127,127,127,.18)); }
.qz-ts-danger-row:last-child { border-bottom: 0; }
.qz-ts-danger-row strong { display: block; font-size: 12px; font-weight: 550; }
.qz-ts-danger-row p { margin: 0; font-size: 11.5px; color: var(--qz-text-2, rgba(127,127,127,.8)); line-height: 1.5; }
.qz-ts-danger-row .cbi-button { flex: 0 0 auto; }
.qz-ts-savebar { position: sticky; bottom: 12px; z-index: 50; display: flex; align-items: center; justify-content: space-between; gap: 12px; margin-top: 16px; padding: 10px 12px; background: var(--qz-chrome, rgba(250,250,252,.82)); border: 1px solid var(--qz-border, rgba(127,127,127,.18)); border-radius: 14px; -webkit-backdrop-filter: blur(var(--qz-blur, 20px)) saturate(1.5); backdrop-filter: blur(var(--qz-blur, 20px)) saturate(1.5); }
.qz-ts-savebar-copy { min-width: 0; font-size: 11.5px; color: var(--qz-text-2, rgba(127,127,127,.8)); }
.qz-ts-savebar-copy strong { color: var(--qz-text, #111); font-weight: 550; }
.qz-ts-savebar-actions { display: flex; gap: 8px; flex: 0 0 auto; }
.qz-ts-log-toolbar { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; margin-bottom: 10px; }
.qz-ts-log-search { position: relative; flex: 1; min-width: 180px; }
.qz-ts-log-search .qz-ts-icon { position: absolute; left: 10px; top: 50%; transform: translateY(-50%); color: var(--qz-text-3, rgba(127,127,127,.5)); pointer-events: none; }
.qz-ts-log-search .cbi-input-text { padding-left: 31px; width: 100%; }
.qz-ts-log-status { display: inline-flex; align-items: center; gap: 5px; font-size: 11px; color: var(--qz-text-2, rgba(127,127,127,.8)); white-space: nowrap; }
.qz-ts-log-view { min-height: 260px; max-height: 440px; overflow: auto; padding: 12px 14px; border: 1px solid var(--qz-border, rgba(127,127,127,.18)); border-radius: 10px; background: var(--qz-bg-well, #f2f2f7); font-family: var(--qz-font-mono, monospace); font-size: 11.5px; line-height: 1.65; color: var(--qz-text, #111); }
.qz-ts-log-line { display: flex; gap: 10px; min-width: max-content; }
.qz-ts-log-time { color: var(--qz-text-3, rgba(127,127,127,.5)); flex: 0 0 auto; }
.qz-ts-log-level { flex: 0 0 76px; font-size: 10px; font-weight: 600; }
.qz-ts-log-level.ok { color: var(--qz-ok, #248a3d); }
.qz-ts-log-level.warn { color: var(--qz-warn-text, #9a4d00); }
.qz-ts-log-level.err { color: var(--qz-err-text, #c8141f); }
.qz-ts-log-msg { white-space: pre; }
.qz-ts-log-foot { display: flex; align-items: center; justify-content: space-between; gap: 10px; margin-top: 8px; font-size: 10.5px; color: var(--qz-text-2, rgba(127,127,127,.8)); }
.qz-ts-modal p { margin: 0 0 10px; line-height: 1.5; }
.qz-ts-modal .qz-ts-hint { font-size: 11.5px; color: var(--qz-text-2, rgba(127,127,127,.8)); }
.qz-ts-modal-actions { display: flex; justify-content: flex-end; gap: 8px; margin-top: 14px; }
.qz-ts-modal .cbi-input-text { width: 100%; }
@media (max-width: 1180px) {
	.qz-ts-span-7, .qz-ts-span-5 { grid-column: span 6; }
	.qz-ts-steps { grid-template-columns: repeat(2, minmax(0, 1fr)); }
	.qz-ts-mesh { width: 132px; }
}
@media (max-width: 1000px) {
	.qz-ts-settings-grid { grid-template-columns: minmax(0, 1fr); }
	.qz-ts-span-7, .qz-ts-span-5 { grid-column: span 12; }
	.qz-ts-ribbon { grid-template-columns: minmax(0, 1fr); }
	.qz-ts-ribbon-side { justify-content: space-between; }
}
@media (max-width: 720px) {
	.qz-ts-tabbar { position: sticky; top: calc(var(--qz-topbar-h, 52px) + 24px); z-index: 45; margin: 8px 0; padding: 6px 0; background: var(--qz-bg-base, #ededf0); border-bottom: 1px solid var(--qz-border, rgba(127,127,127,.18)); }
	.qz-ts-checks { grid-template-columns: minmax(0, 1fr); }
	.qz-ts-kv-grid-2 { grid-template-columns: minmax(0, 1fr); }
	.qz-ts-ribbon-side { flex-direction: column; align-items: flex-start; gap: 12px; }
	.qz-ts-ribbon-actions { width: 100%; }
	.qz-ts-ribbon-actions .cbi-button { flex: 1; }
	.qz-ts-savebar { flex-direction: column; align-items: stretch; }
	.qz-ts-savebar-actions .cbi-button { flex: 1; }
	.qz-ts-mesh { width: 100%; max-width: 220px; height: 58px; }
	.qz-ts-address { flex-wrap: wrap; gap: 2px 10px; }
	.qz-ts-address-label { flex: 0 0 100%; }
	.qz-ts-address > .qz-ts-mono { flex: 1; }
}
@media (max-width: 560px) {
	.qz-ts-ribbon { padding: 16px; }
	.qz-ts-card { padding: 16px; }
	.qz-ts-mesh { display: none; }
	.qz-ts-identity { flex-direction: column; align-items: flex-start; gap: 4px; }
	.qz-ts-ip { font-size: 19px; }
	.qz-ts-card-head { flex-wrap: wrap; }
	.qz-ts-card-actions { width: 100%; justify-content: flex-start; }
	.qz-ts-danger-row { flex-direction: column; align-items: flex-start; }
}
`;

return view.extend({
	load: function() {
		return Promise.all([
			uci.load('tailscale'),
			uci.load('network'),
			callStatus().catch(() => null),
			callSelfCheck().catch(() => null),
			callConfigGet().catch(() => null),
			readInterfaces(),
			readLogs(),
			getInterfaceSubnets()
		]).then(function(data) {
			return {
				status: data[2] || { installed: true, enabled: true, running: false, backend_state: '', error: 'status unavailable' },
				checks: data[3]?.items || [],
				config: data[4] || {},
				ifaces: data[5] || [],
				logs: data[6] || { lines: [] },
				subnets: data[7] || []
			};
		});
	},

	render: function(data) {
		STATE.status = data.status;
		STATE.checks = data.checks;
		STATE.lastCheckAt = data.checks.length ? Date.now() : 0;
		STATE.config = data.config;
		STATE.ifaces = data.ifaces;
		STATE.logs = data.logs;

		const page = E('div', { 'class': 'qz-ts-page' }, [
			E('style', {}, STYLE),
			buildRibbon(data.status),
			buildTabs(),
			buildOverview(data.status, data.checks),
			buildSettings(data.status, data.subnets),
			buildLog()
		]);

		updateView(data.status, data.checks);
		renderChecks(data.checks);
		renderPeers(data.status);
		renderIface(data.ifaces);
		renderActivity(data.logs);
		renderLog();

		startPolls();
		// 视图节点在 render() 返回后才挂载；延迟一次绑定事件并填充空态/日志。
		window.setTimeout(function() {
			bindEvents();
			selectTab('overview');
			updateView(STATE.status, STATE.checks);
			renderIface(STATE.ifaces);
			renderActivity(STATE.logs);
			renderLog();
		}, 0);

		return page;
	},

	handleSave: null,
	handleSaveApply: null,
	handleReset: null
});

/* ------------------------------------------------------------------ update */

function updateView(st, checks) {
	if (!st) st = {};
	const prev = STATE.status || {};
	const transient = !!(st.running && !st.ip4 && prev.ip4 && prev.backend_state === 'Running' &&
		(st.backend_state === '' || st.backend_state === 'Starting'));
	if (transient && STATE.transientHold < 6) {
		STATE.transientHold++;
		st = Object.assign({}, prev, st, {
			backend_state: 'Running',
			ip4: prev.ip4,
			ip6: prev.ip6,
			dns_name: prev.dns_name,
			hostname: st.hostname || prev.hostname,
			tailnet_name: st.tailnet_name || prev.tailnet_name,
			version: st.version || prev.version,
			peers: (st.peers && st.peers.length) ? st.peers : prev.peers,
			peers_online: st.peers_online || prev.peers_online,
			exit_nodes: (st.exit_nodes && st.exit_nodes.length) ? st.exit_nodes : prev.exit_nodes,
			subnet_routes: (st.subnet_routes && st.subnet_routes.length) ? st.subnet_routes : prev.subnet_routes
		});
		checks = STATE.checks;
	} else {
		STATE.transientHold = 0;
	}
	STATE.status = st;
	const s = stateOf(st);
	const ribbon = document.getElementById('qz-ts-ribbon');
	if (!ribbon) return;
	ribbon.setAttribute('data-state', s.key);
	const dot = document.getElementById('qz-ts-state-dot');
	if (dot) dot.className = 'qz-ts-dot ' + s.tone;
	const label = document.getElementById('qz-ts-state-label');
	if (label) label.textContent = s.label;
	const node = document.getElementById('qz-ts-node');
	if (node) node.textContent = st.hostname || _('Router');
	const chipEl = document.getElementById('qz-ts-state-chip');
	if (chipEl) {
		chipEl.className = 'qz-ts-chip ' + (s.tone || '');
		chipEl.lastChild.textContent = s.chip;
	}
	const ip = document.getElementById('qz-ts-ip');
	if (ip) ip.textContent = st.ip4 || '—';
	const dns = document.getElementById('qz-ts-dns');
	if (dns) dns.textContent = st.dns_name || _('Not joined');
	const metaPeers = document.getElementById('qz-ts-meta-peers');
	if (metaPeers) metaPeers.textContent = String(st.peers_online ?? 0);
	const metaTailnet = document.getElementById('qz-ts-meta-tailnet');
	if (metaTailnet) metaTailnet.textContent = st.tailnet_name || '—';
	const metaVersion = document.getElementById('qz-ts-meta-version');
	if (metaVersion) metaVersion.textContent = st.version || '—';

	const primary = document.getElementById('qz-ts-primary');
	if (primary) {
		primary.dataset.action = s.action;
		primary.disabled = s.action === 'wait';
		primary.textContent = '';
		primary.appendChild(icon(s.action === 'login' ? 'key' : (s.action === 'enable' ? 'play' : (s.action === 'apply' ? 'refresh' : 'external'))));
		primary.appendChild(E('span', {}, s.primary));
	}

	const copyIp = document.getElementById('qz-ts-copy-ip');
	if (copyIp) copyIp.disabled = !st.ip4;
	const copyDns = document.getElementById('qz-ts-copy-dns');
	if (copyDns) copyDns.disabled = !st.dns_name;
	for (const b of document.querySelectorAll('.qz-ts-address .qz-ts-copy')) {
		const txt = b.getAttribute('aria-label') || '';
		b.disabled = txt.indexOf('IPv4') !== -1 ? !st.ip4 : !st.dns_name;
	}

	const addrIp = document.getElementById('qz-ts-addr-ip');
	if (addrIp) addrIp.textContent = st.ip4 || '—';
	const addrDns = document.getElementById('qz-ts-addr-dns');
	if (addrDns) addrDns.textContent = st.dns_name || _('Not joined');

	const loginBanner = document.getElementById('qz-ts-banner-login');
	if (loginBanner) loginBanner.hidden = s.key !== 'needslogin';
	const errBanner = document.getElementById('qz-ts-banner-error');
	if (errBanner) errBanner.hidden = s.key !== 'error' && s.key !== 'stopped';
	const disBanner = document.getElementById('qz-ts-banner-disabled');
	if (disBanner) disBanner.hidden = s.key !== 'disabled';
	const errDetail = document.getElementById('qz-ts-error-detail');
	if (errDetail) errDetail.textContent = (st.health && st.health.length) ? st.health[0] : (s.key === 'stopped' ? _('tailscaled is not running. Apply again to start it.') : _('Check the service and the logs tab, then apply again.'));

	const badge = document.getElementById('qz-ts-remote-badge');
	if (badge) {
		badge.className = 'qz-ts-chip ' + (s.key === 'running' ? 'ok' : (s.key === 'needslogin' ? 'warn' : (s.key === 'error' ? 'err' : '')));
		badge.lastChild.textContent = s.badge;
	}
	const configChip = document.getElementById('qz-ts-config-chip');
	if (configChip) {
		configChip.className = 'qz-ts-chip ' + (st.enabled ? 'ok' : '');
		configChip.lastChild.textContent = st.enabled ? _('Enabled') : _('Disabled');
	}
	const peersChip = document.getElementById('qz-ts-peers-chip');
	if (peersChip) {
		peersChip.className = 'qz-ts-chip ' + (st.peers_online > 0 ? 'ok' : '');
		peersChip.lastChild.textContent = String(st.peers_online ?? 0) + ' ' + _('online');
	}

	updateSteps(s.key);
	renderChecks(checks || STATE.checks);
	renderPeers(st);
	renderIface(STATE.ifaces);
	renderActivity(STATE.logs);

	if (STATE.pendingApply && st.backend_state === 'Running') {
		STATE.pendingApply = false;
		applyWithNotice();
	}
}

function updateSteps(key) {
	const steps = document.querySelectorAll('#qz-ts-steps .qz-ts-step');
	const map = {
		running: [ 'done', 'done', 'done', 'active' ],
		needslogin: [ 'done', 'active', '', '' ],
		disabled: [ 'active', '', '', '' ],
		error: [ 'done', 'done', 'done', 'active' ],
		starting: [ 'active', '', '', '' ],
		stopped: [ 'active', '', '', '' ]
	};
	const states = map[key] || [];
	steps.forEach(function(el, i) {
		el.className = 'qz-ts-step' + (states[i] ? ' ' + states[i] : '');
	});
}

function renderChecks(checks) {
	const list = document.getElementById('qz-ts-check-list');
	if (!list) return;
	const key = JSON.stringify((checks || []).map(c => [ c.id, c.ok, c.level, c.detail ]));
	if (key === STATE.checksKey) return;
	STATE.checksKey = key;
	list.textContent = '';
	if (!checks || !checks.length) {
		list.appendChild(E('div', { 'class': 'qz-ts-empty' }, [ E('strong', {}, _('Self-check unavailable')), E('p', {}, _('The router did not return status items.')) ]));
		return;
	}
	checks.forEach(function(item) {
		const tone = item.level === 'ok' ? 'ok' : (item.level === 'warn' ? 'warn' : (item.level === 'err' ? 'err' : 'info'));
		const iconName = tone === 'ok' ? 'check' : (tone === 'err' ? 'x' : (tone === 'info' ? 'info' : 'alert'));
		list.appendChild(E('div', { 'class': 'qz-ts-check ' + tone }, [
			E('span', { 'class': 'qz-ts-check-mark' }, icon(iconName, 'qz-ts-icon-sm')),
			E('div', { 'class': 'qz-ts-check-copy' }, [
				E('strong', {}, checkTitle(item.id)),
				E('small', {}, item.detail || '')
			])
		]));
	});
}

function renderPeers(st) {
	const list = document.getElementById('qz-ts-peer-list');
	const empty = document.getElementById('qz-ts-peers-empty');
	if (!list) return;
	const key = JSON.stringify([ st.hostname, st.ip4, st.peers ]);
	if (key === STATE.peersKey) return;
	STATE.peersKey = key;
	list.textContent = '';
	const peers = st.peers || [];
	const hasSelf = !!(st.hostname || st.ip4);
	if (hasSelf) {
		list.appendChild(peerRow('router', st.hostname || _('This router'), (st.ip4 || '') + ' · ' + _('This device'), _('This device'), true));
	}
	peers.forEach(function(p) {
		const os = p.os || '';
		const iconName = /android|ios/i.test(os) ? 'phone' : (/macos|windows|linux/i.test(os) ? 'laptop' : 'router');
		const detail = [ os, p.ip ].filter(Boolean).join(' · ') || p.dns_name || '';
		list.appendChild(peerRow(iconName, p.hostname || p.dns_name || _('Peer'), detail, p.online ? _('Online') : _('Offline'), !!p.online));
	});
	if (empty) empty.hidden = hasSelf || peers.length > 0;
}

function peerRow(iconName, name, detail, state, online) {
	return E('div', { 'class': 'qz-ts-peer' }, [
		E('span', { 'class': 'qz-ts-peer-icon' }, icon(iconName, 'qz-ts-icon-sm')),
		E('div', { 'class': 'qz-ts-peer-main' }, [ E('strong', {}, name), E('small', {}, detail) ]),
		E('span', { 'class': 'qz-ts-peer-state ' + (online ? '' : 'off') }, [ E('span', { 'class': 'qz-ts-peer-dot', 'aria-hidden': 'true' }), state ])
	]);
}

function renderIface(ifaces) {
	const body = document.getElementById('qz-ts-iface-body');
	if (!body) return;
	const key = JSON.stringify([ ifaces, STATE.status?.subnet_routes ]);
	if (key === STATE.ifaceKey) return;
	STATE.ifaceKey = key;
	body.textContent = '';
	if (!ifaces || !ifaces.length) {
		body.appendChild(E('div', { 'class': 'qz-ts-empty' }, [ E('strong', {}, _('No tailscale interface yet') ), E('p', {}, _('Enable and sign in; IPv4/IPv6, MTU and counters will appear here.')) ]));
		return;
	}
	ifaces.forEach(function(iface) {
		body.appendChild(E('div', { 'class': 'qz-ts-iface' }, [
			E('div', { 'class': 'qz-ts-metrics' }, [
				metric(_('Total download'), fmtBytes(iface.rx), 'down'),
				metric(_('Total upload'), fmtBytes(iface.tx), 'up')
			]),
			E('dl', { 'class': 'qz-ts-kv-grid qz-ts-kv-grid-2' }, [
				kv(_('IPv4'), iface.ipv4 || '—', true),
				kv(_('IPv6'), iface.ipv6 || '—', true),
				kv(_('MTU'), iface.mtu || '—', true),
				kv(_('Interface'), _('UP'), true)
			])
		]));
	});
	const routes = STATE.status?.subnet_routes || [];
	if (routes.length) {
		body.appendChild(E('div', { 'class': 'qz-ts-routes' }, [
			E('div', { 'class': 'qz-ts-card-sub' }, _('Installed routes')),
			E('div', { 'class': 'qz-ts-chip-row' }, routes.map(r => E('span', { 'class': 'qz-ts-chip mono' }, r)))
		]));
	}
}

function metric(label, value, dir) {
	return E('div', { 'class': 'qz-ts-metric' }, [
		E('div', { 'class': 'qz-ts-metric-label' }, [ icon(dir, 'qz-ts-icon-sm'), label ]),
		E('div', { 'class': 'qz-ts-metric-value' }, value)
	]);
}

function renderActivity(logs) {
	const el = document.getElementById('qz-ts-activity');
	if (!el) return;
	const key = JSON.stringify((logs?.lines || []).slice(-6));
	if (key === STATE.activityKey) return;
	STATE.activityKey = key;
	el.textContent = '';
	const all = logs?.lines || [];
	const quiet = all.filter(function(line) {
		return !/^(monitor:|ipnext:|ip rule|flushing log|logger closing down)/.test(line.msg || '')
			&& !/^(fwd action=|target=quartz\.tailscale)/.test(line.msg || '');
	});
	const lines = (quiet.length ? quiet : all).slice(-6);
	if (!lines.length) {
		el.appendChild(E('div', { 'class': 'qz-ts-empty' }, [ E('strong', {}, _('Nothing logged yet') ), E('p', {}, _('After enabling, DERP/netmap/MagicDNS events appear here; the full log is on the Logs tab.')) ]));
		return;
	}
	lines.forEach(function(line) {
		el.appendChild(E('div', { 'class': 'qz-ts-activity-line' }, [
			E('span', { 'class': 'qz-ts-mono qz-ts-activity-time' }, line.time || ''),
			E('span', { 'class': 'qz-ts-activity-msg ' + levelClass(line.level) }, (line.msg || '').length > 160 ? (line.msg || '').slice(0, 157) + '…' : (line.msg || ''))
		]));
	});
}

function renderLog() {
	const view = document.getElementById('qz-ts-log');
	if (!view) return;
	view.textContent = '';
	const filter = (document.getElementById('qz-ts-log-filter')?.value || '').trim().toLowerCase();
	const lines = STATE.logs?.lines || [];
	let shown = 0;
	lines.forEach(function(line) {
		const hay = ((line.level || '') + ' ' + (line.msg || '')).toLowerCase();
		if (filter && hay.indexOf(filter) === -1) return;
		shown++;
		view.appendChild(E('div', { 'class': 'qz-ts-log-line' }, [
			E('span', { 'class': 'qz-ts-mono qz-ts-log-time' }, line.time || ''),
			E('span', { 'class': 'qz-ts-log-level ' + levelClass(line.level) }, line.level || ''),
			E('span', { 'class': 'qz-ts-log-msg' }, line.msg || '')
		]));
	});
	if (!shown) {
		view.appendChild(E('div', { 'class': 'qz-ts-empty' }, [ E('strong', {}, _('No matching log lines') ), E('p', {}, _('Clear the filter or refresh the log.')) ]));
	}
	const count = document.getElementById('qz-ts-log-count');
	if (count) count.textContent = _('%d of %d lines').format(shown, lines.length);
}

/* ------------------------------------------------------------------ actions */

function selectTab(name, focus) {
	STATE.currentTab = name;
	for (const id of [ 'overview', 'settings', 'log' ]) {
		const tab = document.getElementById('qz-ts-tab-' + id);
		const panel = document.getElementById('qz-ts-panel-' + id);
		if (!tab || !panel) continue;
		const on = id === name;
		tab.setAttribute('aria-selected', on ? 'true' : 'false');
		tab.tabIndex = on ? 0 : -1;
		tab.parentNode.className = on ? 'cbi-tab' : '';
		panel.hidden = !on;
	}
	const savebar = document.getElementById('qz-ts-savebar');
	if (savebar) savebar.hidden = name !== 'settings';
	if (name === 'log') {
		renderLog();
		if (!STATE.logPaused) refreshLog();
	}
	if (focus) document.getElementById('qz-ts-tab-' + name)?.focus();
}

function openConsole() {
	window.open('https://login.tailscale.com/admin/machines', '_blank', 'noopener');
}

function showModal(title, content) {
	ui.showModal(title, E('div', { 'class': 'qz-ts-modal' }, content));
}

function closeModal() {
	ui.hideModal();
}

function confirmModal(title, message, confirmLabel, danger, onConfirm) {
	const cancel = E('button', { 'class': 'cbi-button', type: 'button' }, _('Cancel'));
	const ok = E('button', { 'class': 'cbi-button ' + (danger ? 'cbi-button-negative' : 'cbi-button-action'), type: 'button' }, confirmLabel);
	cancel.addEventListener('click', closeModal);
	ok.addEventListener('click', function() { closeModal(); onConfirm(); });
	showModal(title, [
		E('p', {}, message),
		E('div', { 'class': 'qz-ts-modal-actions' }, [ cancel, ok ])
	]);
}

function showLoginModal(url) {
	// 用户可能直接在浏览器完成授权而不点“我已登录”；状态轮询到 Running 后
	// 自动 apply 一次（若最终未登录，则 pending 保持无害）。
	STATE.pendingApply = true;
	const input = E('input', { 'class': 'cbi-input-text qz-ts-mono', readonly: 'readonly', value: url, 'aria-label': _('Login URL') });
	const open = E('button', { 'class': 'cbi-button cbi-button-action', type: 'button' }, _('Open login page'));
	const copy = E('button', { 'class': 'cbi-button', type: 'button' }, _('Copy link'));
	const cancel = E('button', { 'class': 'cbi-button', type: 'button' }, _('Cancel'));
	const done = E('button', { 'class': 'cbi-button cbi-button-apply', type: 'button' }, _('I have signed in'));
	cancel.addEventListener('click', closeModal);
	open.addEventListener('click', function() { window.open(url, '_blank', 'noopener'); });
	copy.addEventListener('click', function() { copyText(url, _('Login URL')); });
	done.addEventListener('click', function() {
		closeModal();
		STATE.pendingApply = true;
		refreshState(true);
		ui.addNotification(null, E('p', {}, _('Waiting for sign-in to complete…')), 'info');
	});
	showModal(_('Complete Tailscale sign-in'), [
		E('p', {}, _('Open the link in a browser and authorize this device. The link is valid for about 15 minutes.')),
		input,
		E('p', { 'class': 'qz-ts-hint' }, _('The router will apply the network, firewall and MagicDNS glue after sign-in.')),
		E('div', { 'class': 'qz-ts-modal-actions' }, [ cancel, copy, open, done ])
	]);
}

function doLogin() {
	showModal(_('Tailscale sign-in'), [ E('p', { 'class': 'spinning' }, _('Generating a login link…')) ]);
	callLogin().then(function(res) {
		closeModal();
		if (!res || res.error) {
			ui.addNotification(null, E('p', {}, _('Could not generate a login link: %s').format(res?.error || _('unknown error'))), 'error');
			return;
		}
		if (res.state === 'Running' || res.already) {
			STATE.pendingApply = true;
			refreshState(true);
			return;
		}
		if (res.url) showLoginModal(res.url);
		else ui.addNotification(null, E('p', {}, _('No login URL was returned. Check the logs.')), 'error');
	}).catch(function(err) {
		closeModal();
		ui.addNotification(null, E('p', {}, _('Could not generate a login link: %s').format(err.message || err)), 'error');
	});
}

function doLogout() {
	confirmModal(_('Sign out and unbind?'), _('This device leaves the tailnet and the MagicDNS/network/firewall glue is removed. State is kept, but remote access requires signing in again.'), _('Sign out and clean up'), true, function() {
		callLogout().then(function(res) {
			if (res?.error) throw new Error(res.error);
			ui.addNotification(null, E('p', {}, _('Signed out and cleaned up.')), 'info');
			refreshState(true);
		}).catch(function(err) {
			ui.addNotification(null, E('p', {}, _('Sign-out failed: %s').format(err.message || err)), 'error');
		});
	});
}

function doApply(silent) {
	if (!silent) ui.addNotification(null, E('p', {}, _('Applying Tailscale settings…')), 'info');
	return callApply().then(function(res) {
		if (!res || res.success === false) {
			const detail = res?.output || res?.error || _('unknown error');
			throw new Error(detail);
		}
		if (!silent) ui.addNotification(null, E('p', {}, _('Settings applied.')), 'info');
		return refreshState(true);
	});
}

function applyWithNotice() {
	return doApply().catch(function(err) {
		ui.addNotification(null, E('p', {}, _('Apply failed: %s').format(err.message || err)), 'error');
	});
}

function enableTailscale() {
	callConfigSet({ enabled: '1' }).then(function(res) {
		if (res?.error) throw new Error(res.error);
		return doApply();
	}).then(function() {
		location.reload();
	}).catch(function(err) {
		ui.addNotification(null, E('p', {}, _('Enable failed: %s').format(err.message || err)), 'error');
	});
}

function disableTailscale() {
	confirmModal(_('Disable Tailscale?'), _('The daemon stops and the firewall/network/MagicDNS glue is removed. Identity and state are preserved for the next enable.'), _('Disable'), true, function() {
		callConfigSet({ enabled: '0' }).then(function(res) {
			if (res?.error) throw new Error(res.error);
			return doApply();
		}).then(function() {
			location.reload();
		}).catch(function(err) {
			ui.addNotification(null, E('p', {}, _('Disable failed: %s').format(err.message || err)), 'error');
		});
	});
}

function refreshState(forceChecks) {
	if (STATE.refreshing) return Promise.resolve();
	STATE.refreshing = true;
	const needChecks = !!forceChecks || !STATE.checks.length ||
		(Date.now() - STATE.lastCheckAt > 15000);
	return Promise.all([
		callStatus().catch(err => ({ error: err.message || String(err) })),
		needChecks ? callSelfCheck().catch(() => null) : Promise.resolve(null)
	]).then(function(res) {
		const st = res[0] || {};
		if (res[1]?.items) {
			STATE.checks = res[1].items;
			STATE.lastCheckAt = Date.now();
		}
		if (st.error) {
			if (!STATE.statusError) {
				STATE.statusError = true;
				ui.addNotification(null, E('p', {}, _('Status unavailable: %s').format(st.error)), 'error');
			}
			return;
		}
		STATE.statusError = false;
		updateView(st, STATE.checks);
		const last = document.getElementById('qz-ts-last-refresh');
		if (last) last.textContent = _('now');
	}).finally(function() {
		STATE.refreshing = false;
	});
}

function refreshLog() {
	return readLogs().then(function(logs) {
		STATE.logs = logs;
		renderLog();
		renderActivity(logs);
	});
}

function startPolls() {
	poll.add(function() {
		if (document.hidden) return;
		return refreshState();
	}, 5);
	poll.add(function() {
		if (document.hidden) return;
		return readInterfaces().then(function(ifaces) {
			if (ifaces === null) return; // 读取失败：保留上次有效接口
			STATE.ifaces = ifaces;
			renderIface(ifaces);
		});
	}, 10);
	poll.add(function() {
		if (document.hidden || STATE.currentTab !== 'log' || STATE.logPaused) return;
		return refreshLog();
	}, 5);
	document.addEventListener('visibilitychange', function() {
		if (!document.hidden) { refreshState(); refreshLog(); }
	});
}

/* ------------------------------------------------------------------ events */

function bindEvents() {
	if (STATE.eventsBound) return;
	const primary = document.getElementById('qz-ts-primary');
	if (!primary) return;
	STATE.eventsBound = true;
	primary?.addEventListener('click', function() {
		const action = primary.dataset.action || stateOf(STATE.status).action;
		if (action === 'console') openConsole();
		else if (action === 'login') doLogin();
		else if (action === 'enable') enableTailscale();
		else if (action === 'apply') applyWithNotice();
		else if (action === 'refresh') refreshState(true);
	});

	const more = document.getElementById('qz-ts-more');
	const menu = document.getElementById('qz-ts-menu');
	more?.addEventListener('click', function(ev) {
		ev.stopPropagation();
		const open = menu.hidden;
		menu.hidden = !open;
		more.setAttribute('aria-expanded', open ? 'true' : 'false');
	});
	document.addEventListener('click', function(ev) {
		if (menu && !menu.hidden && !menu.contains(ev.target) && !more.contains(ev.target)) {
			menu.hidden = true;
			more.setAttribute('aria-expanded', 'false');
		}
	});
	document.getElementById('qz-ts-menu-apply')?.addEventListener('click', function() { menu.hidden = true; applyWithNotice(); });
	document.getElementById('qz-ts-menu-copy')?.addEventListener('click', function() {
		menu.hidden = true;
		const st = STATE.status || {};
		copyText('tailscale=' + (st.version || '?') + ' state=' + (st.backend_state || '?') + ' ip=' + (st.ip4 || '-') + ' dns=' + (st.dns_name || '-'), _('Diagnostics'));
	});
	document.getElementById('qz-ts-menu-logout')?.addEventListener('click', function() { menu.hidden = true; doLogout(); });

	document.getElementById('qz-ts-go-login')?.addEventListener('click', doLogin);
	document.getElementById('qz-ts-enable')?.addEventListener('click', enableTailscale);
	document.getElementById('qz-ts-error-apply')?.addEventListener('click', function() { applyWithNotice(); });
	document.getElementById('qz-ts-recheck')?.addEventListener('click', function() {
		refreshState(true).then(function() {
			const ok = STATE.checks.filter(c => c.ok).length;
			ui.addNotification(null, E('p', {}, _('Self-check finished: %d of %d passed.').format(ok, STATE.checks.length)), 'info');
		});
	});
	document.getElementById('qz-ts-refresh')?.addEventListener('click', function() { refreshState(true); });
	document.getElementById('qz-ts-view-log')?.addEventListener('click', function() { selectTab('log', true); });

	document.getElementById('qz-ts-save')?.addEventListener('click', function() {
		const btn = document.getElementById('qz-ts-save');
		const status = document.getElementById('qz-ts-save-status');
		const tasks = [];
		document.querySelectorAll('#maincontent .cbi-map').forEach(function(map) {
			tasks.push(dom.callClassMethod(map, 'save'));
		});
		btn.disabled = true;
		btn.textContent = _('Saving…');
		Promise.all(tasks).then(function() {
			// Map.save() 只把改动写入当前 rpcd 会话的 UCI staging；
			// 必须再 apply 才落盘（本基座实测；不是 form.Map.prototype 的旧坑）。
			return uci.apply(10);
		}).then(function() {
			return doApply(true);
		}).then(function() {
			if (status) status.textContent = _('Applied just now');
			ui.addNotification(null, E('p', {}, _('Tailscale settings saved and applied.')), 'info');
		}).catch(function(err) {
			ui.addNotification(null, E('p', {}, _('Save failed: %s').format(err.message || err)), 'error');
		}).finally(function() {
			btn.disabled = false;
			btn.textContent = _('Save & apply');
		});
	});
	document.getElementById('qz-ts-reset')?.addEventListener('click', function() {
		const tasks = [];
		document.querySelectorAll('#maincontent .cbi-map').forEach(function(map) {
			tasks.push(dom.callClassMethod(map, 'reset'));
		});
		Promise.all(tasks).catch(function(err) {
			ui.addNotification(null, E('p', {}, _('Reset failed: %s').format(err.message || err)), 'error');
		});
	});
	document.getElementById('qz-ts-danger-apply')?.addEventListener('click', function() { applyWithNotice(); });
	document.getElementById('qz-ts-danger-logout')?.addEventListener('click', doLogout);
	document.getElementById('qz-ts-danger-disable')?.addEventListener('click', disableTailscale);

	const filter = document.getElementById('qz-ts-log-filter');
	filter?.addEventListener('input', renderLog);
	document.getElementById('qz-ts-log-clear')?.addEventListener('click', function() { if (filter) { filter.value = ''; renderLog(); } });
	document.getElementById('qz-ts-log-refresh')?.addEventListener('click', refreshLog);
	document.getElementById('qz-ts-log-head')?.addEventListener('click', function() { const v = document.getElementById('qz-ts-log'); if (v) v.scrollTop = 0; });
	document.getElementById('qz-ts-log-tail')?.addEventListener('click', function() { const v = document.getElementById('qz-ts-log'); if (v) v.scrollTop = v.scrollHeight; });
	document.getElementById('qz-ts-log-pause')?.addEventListener('click', function() {
		STATE.logPaused = !STATE.logPaused;
		const btn = document.getElementById('qz-ts-log-pause');
		const status = document.getElementById('qz-ts-log-status');
		if (btn) {
			btn.textContent = '';
			btn.appendChild(icon(STATE.logPaused ? 'play' : 'pause', 'qz-ts-icon-sm'));
			btn.appendChild(E('span', {}, STATE.logPaused ? _('Resume') : _('Pause')));
		}
		if (status) {
			status.textContent = '';
			status.appendChild(E('span', { 'class': 'qz-ts-live-dot' + (STATE.logPaused ? ' paused' : ''), 'aria-hidden': 'true' }));
			status.appendChild(E('span', {}, STATE.logPaused ? _('Paused') : _('Live')));
		}
	});
}

/* ------------------------------------------------------------------ style */

