#!/usr/bin/env ucode
// SPDX-License-Identifier: GPL-3.0-only
//
// quartz.tailscale — Tailscale 路由器端契约（WP-20）
//
// 设计目标：
//   - LuCI 页面与 App 共用同一份状态/动作/配置面；
//   - 只暴露固定方法，不提供任意命令/任意 flag 透传；
//   - 配置写面只接受白名单键，authkey 只写不回显；
//   - 所有副作用收敛到 tailscale_helper apply / cleanup。

'use strict';

import { access, popen } from 'fs';
import { cursor } from 'uci';

const TS = '/usr/sbin/tailscale';
const TS_SOCK = '/var/run/tailscale/tailscaled.sock';
const HELPER = '/usr/sbin/tailscale_helper';
const LOGIN_LOG = '/tmp/quartz-tailscale-login.log';

const RE_HOST = /^[A-Za-z0-9][A-Za-z0-9.-]{0,62}$/;
const RE_TOKEN = /^[A-Za-z0-9._@:+-]{1,128}$/;
const RE_PORT = /^[0-9]{1,5}$/;
const RE_CIDR4 = /^[0-9]{1,3}(\.[0-9]{1,3}){3}\/[0-9]{1,2}$/;
const RE_CIDR6 = /^[0-9a-fA-F:]+\/[0-9]{1,3}$/;
const RE_URL = /^https?:\/\/[A-Za-z0-9._:\/-]+$/;

const BOOL_KEYS = [
	'enabled', 'log_stdout', 'log_stderr', 'accept_routes', 'accept_dns',
	'advertise_exit_node', 'disable_snat_subnet_routes', 'ssh', 'shields_up'
];

const ACCESS_KEYS = {
	access_ts_ac_lan: 'ts_ac_lan',
	access_ts_ac_wan: 'ts_ac_wan',
	access_lan_ac_ts: 'lan_ac_ts',
	access_wan_ac_ts: 'wan_ac_ts'
};

const ACCESS_VALUES = [ 'ts_ac_lan', 'ts_ac_wan', 'lan_ac_ts', 'wan_ac_ts' ];

const uci = cursor();

function shell_quote(s) {
	if (s == null || s == '') return "''";
	return "'" + replace(s, "'", "'\\''") + "'";
}

function run(cmd) {
	let p = popen(cmd, 'r');
	if (p == null)
		return { code: -1, out: '' };
	let out = '';
	for (let line = p.read('line'); length(line); line = p.read('line'))
		out += line + '\n';
	let code = p.close();
	return { code: code, out: rtrim(out) };
}

function run_json(cmd) {
	let r = run(cmd);
	if (r.code != 0 || r.out == '')
		return null;
	try {
		return json(r.out);
	} catch (e) {
		return null;
	}
}

function truncate(s, n) {
	s = s ?? '';
	n = n ?? 2048;
	return length(s) > n ? substr(s, 0, n) + '…' : s;
}

function setting(key, def) {
	let v = uci.get('tailscale', 'settings', key);
	return v == null ? def : v;
}

function uci_bool(key, def) {
	let v = uci.get('tailscale', 'settings', key);
	if (v == null) return def;
	return v == '1' || v == 1 || v == true;
}

function uci_list(key) {
	let v = uci.get('tailscale', 'settings', key);
	if (v == null) return [];
	if (type(v) == 'array') return v;
	if (type(v) == 'string') return length(v) ? split(v, ' ') : [];
	return [];
}

function norm_bool(v) {
	v = trim('' + (v ?? ''));
	if (v == '1' || v == 'true' || v == 'on' || v == 'yes') return '1';
	if (v == '0' || v == 'false' || v == 'off' || v == 'no' || v == '') return '0';
	return null;
}

function strip_dot(s) {
	s = s ?? '';
	if (length(s) && substr(s, length(s) - 1) == '.')
		return substr(s, 0, length(s) - 1);
	return s;
}

function uniq(arr) {
	let seen = {}, out = [];
	for (let v in arr) {
		v = '' + v;
		if (v == '' || seen[v]) continue;
		seen[v] = true;
		push(out, v);
	}
	return out;
}

function remove_val(arr, val) {
	let out = [];
	for (let v in arr)
		if (v != val) push(out, v);
	return out;
}

function in_list(arr, val) {
	for (let v in arr)
		if (v == val) return true;
	return false;
}

function load_uci() {
	uci.load('tailscale');
}

function collect_status() {
	load_uci();

	let installed = access(TS) == true;
	let enabled = uci_bool('enabled', false);
	// 注意：pidof tailscaled 会把 tailscale CLI（同一二进制）也算进去；
	// 以 daemon 的 unix socket 作为运行判据（socket 随 daemon 退出删除）。
	let running = installed && access(TS_SOCK) == true;
	let state = null;
	if (installed && running) {
		// tailscaled localapi 偶尔会在高负载/DERP 重连时短暂返回非零；
		// 重试 3 次，避免 UI 把一次空响应当成“正在启动”。
		for (let i = 0; i < 3; i++) {
			state = run_json(TS + ' status --json 2>/dev/null');
			if (state != null)
				break;
			if (i < 2)
				sleep(100);
		}
	}

	let self = state?.Self ?? {};
	let ips = self?.TailscaleIPs ?? [];
	let ip4 = '', ip6 = '';
	for (let ip in ips) {
		if (index(ip, ':') == -1) {
			if (ip4 == '') ip4 = ip;
		} else if (ip6 == '') {
			ip6 = ip;
		}
	}

	let peer_obj = state?.Peer ?? {};
	let peers = [], exit_nodes = [], subnet_routes = [];
	let peers_online = 0;

	for (let k in peer_obj) {
		let p = peer_obj[k];
		let host = p?.HostName ?? strip_dot(p?.DNSName) ?? p?.ID ?? '';
		let online = !!p?.Online;
		if (online) peers_online++;
		if (online && p?.ExitNodeOption) push(exit_nodes, host);
		for (let r in p?.PrimaryRoutes ?? []) push(subnet_routes, r);
		push(peers, {
			hostname: host,
			os: p?.OS ?? '',
			online: online,
			ip: p?.TailscaleIPs?.[0] ?? '',
			dns_name: strip_dot(p?.DNSName),
			relay: p?.Relay ?? '',
			cur_addr: p?.CurAddr ?? ''
		});
	}

	let health = [];
	for (let h in state?.Health ?? [])
		push(health, type(h) == 'string' ? h : sprintf('%J', h));

	return {
		installed: installed,
		running: running,
		enabled: enabled,
		backend_state: state?.BackendState ?? '',
		ip4: ip4,
		ip6: ip6,
		dns_name: strip_dot(self?.DNSName),
		hostname: self?.HostName ?? '',
		tailnet_name: state?.CurrentTailnet?.Name ?? state?.MagicDNSSuffix ?? '',
		version: state?.Version ?? '',
		peers_online: peers_online,
		peers: peers,
		exit_nodes: uniq(exit_nodes),
		subnet_routes: uniq(subnet_routes),
		auth_url: state?.AuthURL ?? '',
		health: health
	};
}

function check_app_api() {
	uci.load('uhttpd');
	let https = uci.get('uhttpd', 'app', 'listen_https');
	let has443 = false;
	if (type(https) == 'array') {
		for (let v in https)
			if (index(v, '443') != -1) has443 = true;
	} else if (https != null && index('' + https, '443') != -1) {
		has443 = true;
	}
	let running = run('pidof uhttpd >/dev/null 2>&1').code == 0;
	if (has443 && running)
		return { ok: true, level: 'ok', detail: 'uhttpd app :443' };
	if (!has443)
		return { ok: false, level: 'warn', detail: 'uhttpd app instance / 443 not found' };
	return { ok: false, level: 'warn', detail: 'uhttpd not running' };
}

function check_firewall() {
	uci.load('firewall');
	let access_list = uci_list('access');
	let input = uci.get('firewall', 'tszone', 'input');
	if (length(access_list) == 0)
		return { ok: false, level: 'warn', detail: 'access list empty; tszone not created' };
	if (input != 'ACCEPT')
		return { ok: false, level: 'warn', detail: 'firewall.tszone input != ACCEPT' };
	return { ok: true, level: 'ok', detail: 'tszone input ACCEPT' };
}

function check_magicdns() {
	let accept_dns = uci_bool('accept_dns', true);
	if (!accept_dns)
		return { ok: true, level: 'ok', detail: 'accept_dns disabled' };
	let suffix = uci.get('tailscale', 'settings', '_ts_dns_suffix');
	if (suffix != null && suffix != '')
		return { ok: true, level: 'ok', detail: 'dnsmasq /' + suffix + '/...' };
	return { ok: false, level: 'warn', detail: 'waiting for apply/login' };
}

function collect_checks() {
	let st = collect_status();
	let items = [];

	items = [ ...items, {
		id: 'daemon',
		ok: st.running,
		level: st.running ? 'ok' : (st.enabled ? 'err' : 'warn'),
		detail: st.running ? 'tailscaled running' : (st.enabled ? 'tailscaled not running' : 'disabled')
	} ];

	let login_ok = st.backend_state == 'Running';
	items = [ ...items, {
		id: 'login',
		ok: login_ok,
		level: login_ok ? 'ok' : (st.backend_state == 'NeedsLogin' ? 'warn' : (st.enabled ? 'err' : 'warn')),
		detail: login_ok ? 'backend Running' : (st.backend_state != '' ? 'backend ' + st.backend_state : 'no backend state')
	} ];

	items = [ ...items, {
		id: 'tailnet_ip',
		ok: st.ip4 != '',
		level: st.ip4 != '' ? 'ok' : 'err',
		detail: st.ip4 != '' ? st.ip4 : 'no tailnet IPv4'
	} ];

	let app_api = check_app_api();
	items = [ ...items, { id: 'app_api', ok: app_api.ok, level: app_api.level, detail: app_api.detail } ];

	let fw = check_firewall();
	items = [ ...items, { id: 'firewall', ok: fw.ok, level: fw.level, detail: fw.detail } ];

	let dns = check_magicdns();
	items = [ ...items, { id: 'magicdns', ok: dns.ok, level: dns.level, detail: dns.detail } ];

	// 路由器无法验证 App 的证书固定；保留一条信息项，避免造成“已代验”的错觉。
	items = [ ...items, {
		id: 'app_pin',
		ok: true,
		level: 'info',
		detail: 'TOFU by App; router cannot verify'
	} ];

	return items;
}

function do_login() {
	load_uci();

	let st = collect_status();
	if (!st.installed)
		return { error: 'tailscale is not installed' };
	if (!st.enabled)
		return { error: 'tailscale is disabled' };
	if (st.backend_state == 'Running')
		return { url: '', state: 'Running', already: true };
	if (st.auth_url != '')
		return { url: st.auth_url, state: st.backend_state };

	let server = setting('login_server', '');
	let cmd = TS + ' login';
	if (server != '') {
		if (!match(server, RE_URL))
			return { error: 'invalid login_server' };
		cmd += ' --login-server=' + shell_quote(server);
	}

	let bg = '/bin/sh -c ' + shell_quote(cmd + ' >' + LOGIN_LOG + ' 2>&1 &');
	let p = popen(bg, 'r');
	if (p != null) p.close();

	// AuthURL 通常在几秒内由 tailscale status --json 给出；最多等 15s。
	for (let i = 0; i < 15; i++) {
		sleep(1000);
		let s = collect_status();
		if (s.auth_url != '')
			return { url: s.auth_url, state: s.backend_state };
		if (s.backend_state == 'Running')
			return { url: '', state: 'Running', already: true };
	}

	return { error: 'login_url_timeout' };
}

function do_logout() {
	let lo = run(TS + ' logout 2>&1');
	let cl = run(HELPER + ' cleanup 2>&1');
	if (lo.code != 0)
		return { error: 'logout failed: ' + truncate(lo.out), cleanup: cl.code == 0 };
	return { success: true, cleanup: cl.code == 0 };
}

function do_apply() {
	let r = run(HELPER + ' apply 2>&1');
	return { success: r.code == 0, code: r.code, output: truncate(r.out) };
}

function config_get() {
	load_uci();
	return {
		enabled: uci_bool('enabled', false),
		hostname: setting('hostname', ''),
		port: '' + setting('port', '41641'),
		fw_mode: setting('fw_mode', 'nftables'),
		log_stdout: uci_bool('log_stdout', true),
		log_stderr: uci_bool('log_stderr', true),
		accept_routes: uci_bool('accept_routes', false),
		accept_dns: uci_bool('accept_dns', true),
		advertise_exit_node: uci_bool('advertise_exit_node', false),
		exit_node: setting('exit_node', ''),
		advertise_routes: uci_list('advertise_routes'),
		disable_snat_subnet_routes: uci_bool('disable_snat_subnet_routes', false),
		subnet_routes: uci_list('subnet_routes'),
		access: uci_list('access'),
		ssh: uci_bool('ssh', false),
		shields_up: uci_bool('shields_up', false),
		login_server: setting('login_server', '')
	};
}

function cidr_network_ok(s) {
	let m = match(s, /^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})\/(\d{1,2})$/);
	if (!m)
		return true; // IPv6/other: Tailscale will validate
	let cidr = int(m[5]);
	if (cidr < 0 || cidr > 32)
		return false;
	for (let i = 1; i <= 4; i++) {
		let part = int(m[i]);
		if (part < 0 || part > 255)
			return false;
		let bits = cidr - (i - 1) * 8;
		bits = bits < 0 ? 0 : (bits > 8 ? 8 : bits);
		let mask = bits == 0 ? 0 : (0xFF << (8 - bits)) & 0xFF;
		if ((part & mask) != part)
			return false;
	}
	return true;
}

function parse_cidr_list(v) {
	v = trim('' + (v ?? ''));
	if (v == '') return [];
	v = replace(v, ',', ' ');
	let out = [];
	for (let p in split(v, ' ')) {
		p = trim(p);
		if (p == '') continue;
		if (!match(p, RE_CIDR4) && !match(p, RE_CIDR6))
			return null;
		if (!cidr_network_ok(p))
			return null;
		push(out, p);
	}
	return out;
}

function config_set(data) {
	load_uci();

	if (type(data) != 'object')
		return { error: 'invalid data object' };

	let changed = [];
	let access_wanted = {};
	let has_access = false;

	for (let key in data) {
		let raw = data[key];
		let val = type(raw) == 'array' ? join(' ', raw) : '' + (raw ?? '');

		if (in_list(BOOL_KEYS, key)) {
			let b = norm_bool(val);
			if (b == null) return { error: 'invalid boolean: ' + key };
			uci.set('tailscale', 'settings', key, b);
			push(changed, key);
		} else if (key == 'hostname' || key == 'exit_node') {
			val = trim(val);
			if (val != '' && !match(val, RE_HOST))
				return { error: 'invalid ' + key };
			uci.set('tailscale', 'settings', key, val);
			push(changed, key);
		} else if (key == 'port') {
			if (!match(val, RE_PORT)) return { error: 'invalid port' };
			let n = int(val);
			if (n < 1 || n > 65535) return { error: 'port out of range' };
			uci.set('tailscale', 'settings', key, '' + n);
			push(changed, key);
		} else if (key == 'fw_mode') {
			if (val != 'nftables' && val != 'iptables')
				return { error: 'invalid fw_mode' };
			uci.set('tailscale', 'settings', key, val);
			push(changed, key);
		} else if (key == 'advertise_routes' || key == 'subnet_routes') {
			let routes = parse_cidr_list(val);
			if (routes == null) return { error: 'invalid CIDR list: ' + key };
			if (length(routes)) uci.set('tailscale', 'settings', key, routes);
			else uci.delete('tailscale', 'settings', key);
			push(changed, key);
		} else if (key in ACCESS_KEYS) {
			let b = norm_bool(val);
			if (b == null) return { error: 'invalid boolean: ' + key };
			access_wanted[ACCESS_KEYS[key]] = b;
			has_access = true;
		} else if (key == 'login_server') {
			val = trim(val);
			if (val != '' && !match(val, RE_URL))
				return { error: 'invalid login_server' };
			uci.set('tailscale', 'settings', key, val);
			push(changed, key);
		} else if (key == 'authkey') {
			if (val == '') {
				uci.delete('tailscale', 'settings', 'authkey');
			} else {
				if (!match(val, RE_TOKEN)) return { error: 'invalid authkey' };
				uci.set('tailscale', 'settings', 'authkey', val);
			}
			push(changed, key);
		} else {
			return { error: 'option not allowed: ' + key };
		}
	}

	if (has_access) {
		let access = uci_list('access');
		for (let i in ACCESS_VALUES) {
			let v = ACCESS_VALUES[i];
			if (!(v in access_wanted)) continue;
			if (access_wanted[v] == '1') {
				if (!in_list(access, v)) push(access, v);
			} else {
				access = remove_val(access, v);
			}
		}
		access = uniq(access);
		if (length(access)) uci.set('tailscale', 'settings', 'access', access);
		else uci.delete('tailscale', 'settings', 'access');
		push(changed, 'access');
	}

	if (length(changed))
		uci.commit('tailscale');

	return { success: true, changed: changed };
}

const methods = {
	status: {
		call: function() {
			return collect_status();
		}
	},

	self_check: {
		call: function() {
			return { items: collect_checks() };
		}
	},

	login: {
		call: function() {
			return do_login();
		}
	},

	logout: {
		call: function() {
			return do_logout();
		}
	},

	apply: {
		call: function() {
			return do_apply();
		}
	},

	config_get: {
		call: function() {
			return config_get();
		}
	},

	config_set: {
		args: { data: {} },
		call: function(request) {
			return config_set(request?.args?.data ?? {});
		}
	}
};

return { 'quartz.tailscale': methods };
