/* SPDX-License-Identifier: Apache-2.0
 *
 * luci-app-quartz-update — QuartzWrt 更新中心（WP-19）
 *
 * 数据流：
 *   /usr/libexec/quartz-update check  → meta JSON（本机 + GitHub 缓存状态 + 官方 OTA 状态）
 *   /tmp/quartz-update/release.json   → GitHub Release 原文
 *   /usr/libexec/quartz-update apply  → 复用签名 OTA 的后台任务
 *   /usr/libexec/quartz-update status → 升级阶段（前端轮询）
 *
 * 本页只做“检测 + 展示 + 触发官方 OTA”，不实现镜像下载/验签/刷写。
 */

'use strict';
'require view';
'require fs';
'require uci';
'require ui';

var CSS = '\
#qz-update-page .qz-up-section{background:var(--qz-bg-panel,#fff);border:1px solid var(--qz-border,rgba(127,127,127,.18));border-radius:var(--qz-radius,14px);padding:18px 20px;margin-bottom:14px;min-width:0}\
#qz-update-page .qz-up-hero{display:flex;align-items:flex-start;justify-content:space-between;gap:24px;flex-wrap:wrap}\
#qz-update-page .qz-up-kicker{font-size:12px;letter-spacing:.08em;text-transform:uppercase;color:var(--qz-text-2,#737373);margin-bottom:4px}\
#qz-update-page .qz-up-version{font-size:30px;font-weight:750;line-height:1.15;color:var(--qz-text,#1c1c1e);display:flex;align-items:center;gap:10px;flex-wrap:wrap}\
#qz-update-page .qz-up-desc{color:var(--qz-text-2,#737373);margin-top:6px;font-size:13px}\
#qz-update-page .qz-up-meta{display:grid;grid-template-columns:repeat(2,minmax(160px,1fr));gap:4px 28px;min-width:280px}\
#qz-update-page .qz-up-kv{display:flex;justify-content:space-between;gap:16px;padding:5px 0;border-bottom:1px solid var(--qz-border,rgba(127,127,127,.14));font-size:13px}\
#qz-update-page .qz-up-kv>span:first-child{color:var(--qz-text-2,#737373);white-space:nowrap;flex:0 0 auto}\
#qz-update-page .qz-up-kv>span:last-child{color:var(--qz-text,#1c1c1e);font-family:var(--qz-font-mono,monospace);text-align:right;word-break:break-all;min-width:0}\
#qz-update-page .qz-up-grid{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:14px;margin-bottom:14px}\
#qz-update-page .qz-up-card{min-width:0}\
#qz-update-page .qz-up-card h4{margin:0 0 10px;font-size:15px;display:flex;align-items:center;gap:8px;flex-wrap:wrap}\
#qz-update-page .qz-up-badge{display:inline-flex;align-items:center;border-radius:999px;padding:2px 9px;font-size:12px;font-weight:600;line-height:1.5;border:1px solid transparent}\
#qz-update-page .qz-up-badge.ok{background:rgba(52,199,89,.12);color:var(--qz-ok,#248a3d);border-color:rgba(52,199,89,.25)}\
#qz-update-page .qz-up-badge.info{background:rgba(0,122,255,.10);color:var(--qz-accent,#0a58ca);border-color:rgba(0,122,255,.22)}\
#qz-update-page .qz-up-badge.warn{background:rgba(255,159,10,.13);color:var(--qz-warn,#9a5b00);border-color:rgba(255,159,10,.28)}\
#qz-update-page .qz-up-badge.err{background:rgba(255,59,48,.10);color:var(--qz-err,#c00);border-color:rgba(255,59,48,.24)}\
#qz-update-page .qz-up-badge.muted{background:var(--qz-bg-well,#f2f2f7);color:var(--qz-text-2,#737373);border-color:var(--qz-border,rgba(127,127,127,.18))}\
#qz-update-page .qz-up-notes{max-height:260px;max-width:100%;overflow:auto;overflow-wrap:anywhere;word-break:break-word;font-size:13px;line-height:1.55;color:var(--qz-text,#1c1c1e);background:var(--qz-bg-well,#f7f7fa);border:1px solid var(--qz-border,rgba(127,127,127,.14));border-radius:10px;padding:10px 12px;margin-top:8px}\
#qz-update-page .qz-up-notes h1,#qz-update-page .qz-up-notes h2,#qz-update-page .qz-up-notes h3,#qz-update-page .qz-up-notes h4,#qz-update-page .qz-up-notes h5,#qz-update-page .qz-up-notes h6{margin:10px 0 6px;line-height:1.35;color:var(--qz-text,#1c1c1e)}\
#qz-update-page .qz-up-notes h1{font-size:18px}\
#qz-update-page .qz-up-notes h2{font-size:16px}\
#qz-update-page .qz-up-notes h3{font-size:14px}\
#qz-update-page .qz-up-notes p{margin:0 0 8px}\
#qz-update-page .qz-up-notes ul,#qz-update-page .qz-up-notes ol{margin:0 0 8px;padding-left:20px}\
#qz-update-page .qz-up-notes li{margin:2px 0}\
#qz-update-page .qz-up-notes code{font-family:var(--qz-font-mono,monospace);font-size:12px;background:rgba(127,127,127,.14);padding:1px 4px;border-radius:4px}\
#qz-update-page .qz-up-notes pre{background:rgba(127,127,127,.10);border:1px solid var(--qz-border,rgba(127,127,127,.18));border-radius:8px;padding:10px 12px;overflow:auto;margin:6px 0 8px}\
#qz-update-page .qz-up-notes pre code{background:none;padding:0;font-size:12px}\
#qz-update-page .qz-up-notes blockquote{margin:8px 0;padding:2px 10px;border-left:3px solid var(--qz-accent,#0a58ca);color:var(--qz-text-2,#737373)}\
#qz-update-page .qz-up-notes a{color:var(--qz-accent,#0a58ca);text-decoration:none}\
#qz-update-page .qz-up-notes a:hover{text-decoration:underline}\
#qz-update-page .qz-up-notes img{max-width:100%;height:auto;border-radius:6px;margin:4px 0}\
#qz-update-page .qz-up-notes hr{border:0;border-top:1px solid var(--qz-border,rgba(127,127,127,.18));margin:10px 0}\
#qz-update-page .qz-up-notes strong{font-weight:700}\
#qz-update-page .qz-up-log{max-height:220px;max-width:100%;overflow:auto;overflow-wrap:anywhere;white-space:pre-wrap;word-break:break-word;font-family:var(--qz-font-mono,monospace);font-size:12px;line-height:1.45;color:var(--qz-text,#1c1c1e);background:var(--qz-bg-well,#f7f7fa);border:1px solid var(--qz-border,rgba(127,127,127,.14));border-radius:10px;padding:10px 12px;margin-top:8px}\
#qz-update-page .qz-up-hint{color:var(--qz-text-2,#737373);font-size:12.5px;line-height:1.5;margin:8px 0 0}\
#qz-update-page .qz-up-error{color:var(--qz-err-text,#b00020);background:rgba(255,59,48,.07);border:1px solid rgba(255,59,48,.2);border-radius:10px;padding:10px 12px;font-size:13px;white-space:pre-wrap;word-break:break-word}\
#qz-update-page .qz-up-warn{background:rgba(255,159,10,.10);border-color:rgba(255,159,10,.35)}\
#qz-update-page .qz-up-warn h4{margin:0 0 4px;color:var(--qz-warn,#9a5b00);font-size:14px}\
#qz-update-page .qz-up-warn p{margin:0;color:var(--qz-text,#1c1c1e);font-size:13px;line-height:1.55}\
#qz-update-page .qz-up-actions{display:flex;align-items:center;gap:10px;flex-wrap:wrap;margin:4px 0 16px}\
#qz-update-page .qz-up-actions .spacer{flex:1}\
#qz-update-page .qz-up-progress .qz-up-stage{font-weight:650;margin-bottom:4px}\
#qz-update-page .qz-up-advanced summary{cursor:pointer;font-weight:600;color:var(--qz-text,#1c1c1e)}\
#qz-update-page .qz-up-form{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:12px 20px;margin-top:12px}\
#qz-update-page .qz-up-field{display:flex;flex-direction:column;gap:4px;font-size:13px}\
#qz-update-page .qz-up-field span{color:var(--qz-text-2,#737373)}\
#qz-update-page .qz-up-field input{width:100%;box-sizing:border-box}\
#qz-update-page .qz-up-keep{display:flex;align-items:center;gap:8px;margin:10px 0 4px;font-size:13px}\
#qz-update-page .qz-up-keep.qz-up-disabled{opacity:.55}\
#qz-update-page .qz-up-restore{margin-top:12px;padding-top:10px;border-top:1px solid var(--qz-border,rgba(127,127,127,.14))}\
#qz-update-page .qz-up-restore h5{margin:0 0 6px;font-size:13px;display:flex;align-items:center;gap:8px;flex-wrap:wrap}\
#qz-update-page .qz-up-restore .qz-up-hint{margin-top:4px}\
#qz-update-page .qz-up-keep + .qz-up-hint{margin-top:0}\
#qz-update-page .qz-up-link{color:var(--qz-accent,#0a58ca);text-decoration:none}\
#qz-update-page .qz-up-link:hover{text-decoration:underline}\
#qz-update-page details>summary{list-style:none}\
#qz-update-page details>summary::-webkit-details-marker{display:none}\
#qz-update-page details>summary:before{content:"▸ ";color:var(--qz-text-2,#737373)}\
#qz-update-page details[open]>summary:before{content:"▾ "}\
@media (max-width:760px){#qz-update-page .qz-up-grid{grid-template-columns:1fr}#qz-update-page .qz-up-meta{grid-template-columns:1fr;min-width:0}#qz-update-page .qz-up-form{grid-template-columns:1fr}}';

function jparse(res) {
	if (!res || res.code !== 0 || !res.stdout)
		return null;
	try {
		return JSON.parse(res.stdout);
	} catch (e) {
		return null;
	}
}

function readJson(path) {
	if (!path)
		return Promise.resolve(null);
	return fs.read(path).then(function(text) {
		try { return JSON.parse(text); } catch (e) { return null; }
	}).catch(function() { return null; });
}

function parseSemver(s) {
	if (s == null)
		return null;
	s = String(s).trim().replace(/^v/i, '');
	var m = s.match(/^(\d+)\.(\d+)\.(\d+)(?:-([0-9A-Za-z.-]+))?$/);
	if (!m)
		return null;
	return { nums: [ +m[1], +m[2], +m[3] ], pre: m[4] || '' };
}

function cmpSemver(a, b) {
	for (var i = 0; i < 3; i++) {
		if (a.nums[i] !== b.nums[i])
			return a.nums[i] < b.nums[i] ? -1 : 1;
	}
	if (a.pre === b.pre)
		return 0;
	if (a.pre === '')
		return 1;
	if (b.pre === '')
		return -1;
	return a.pre < b.pre ? -1 : 1;
}

function fmtDate(s) {
	if (!s)
		return '—';
	var d = new Date(s);
	if (isNaN(d.getTime()))
		return s;
	return d.toLocaleString();
}

function fmtSize(n) {
	if (n == null || isNaN(n))
		return '—';
	if (n >= 1024 * 1024)
		return (n / 1024 / 1024).toFixed(1) + ' MB';
	if (n >= 1024)
		return Math.round(n / 1024) + ' KB';
	return n + ' B';
}

function targetDash(t) {
	return String(t || '').replace(/\//g, '-');
}

/* ---- GitHub Release notes 的安全 Markdown 子集渲染 ----
 * 先转义 HTML，再生成受控标签；链接/图片只允许 http(s)/mailto，
 * 不执行 raw HTML（release body 来自 GitHub，仍按不可信输入处理）。 */

function mdEscape(s) {
	return String(s)
		.replace(/&/g, '&amp;')
		.replace(/</g, '&lt;')
		.replace(/>/g, '&gt;')
		.replace(/"/g, '&quot;');
}

function mdUrl(url) {
	var u = String(url || '').trim();
	return /^(https?:|mailto:)/i.test(u) ? u : '';
}

function mdInline(text) {
	var codes = [];
	text = text.replace(/`([^`]+)`/g, function(_, code) {
		codes.push('<code>' + code + '</code>');
		return '\u0000' + (codes.length - 1) + '\u0000';
	});
	text = text.replace(/!\[([^\]]*)\]\(([^)\s]+)(?:\s+"[^"]*")?\)/g, function(_, alt, url) {
		var u = mdUrl(url);
		if (!u)
			return alt;
		return '<img src="' + u + '" alt="' + alt + '" loading="lazy">';
	});
	text = text.replace(/\[([^\]]+)\]\(([^)\s]+)(?:\s+"[^"]*")?\)/g, function(_, label, url) {
		var u = mdUrl(url);
		if (!u)
			return label;
		return '<a href="' + u + '" target="_blank" rel="noopener noreferrer">' + label + '</a>';
	});
	text = text.replace(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>');
	text = text.replace(/__([^_]+)__/g, '<strong>$1</strong>');
	text = text.replace(/(^|[^*])\*([^*\n]+)\*/g, '$1<em>$2</em>');
	text = text.replace(/~~([^~]+)~~/g, '<del>$1</del>');
	return text.replace(/\u0000(\d+)\u0000/g, function(_, idx) {
		return codes[+idx] || '';
	});
}

function mdBlock(src) {
	var lines = String(src || '').replace(/\r\n?/g, '\n').split('\n');
	var out = [];
	var i = 0;

	function blank(line) { return /^\s*$/.test(line); }
	function fence(line) { return /^\s*```/.test(line); }
	function heading(line) { return /^\s*#{1,6}\s+/.test(line); }
	function listItem(line) { return /^(\s*)([-*+]|\d+\.)\s+/.test(line); }

	while (i < lines.length) {
		var line = lines[i];

		if (blank(line)) {
			i++;
			continue;
		}

		if (fence(line)) {
			i++;
			var code = [];
			while (i < lines.length && !fence(lines[i])) {
				code.push(lines[i]);
				i++;
			}
			if (i < lines.length)
				i++;
			out.push('<pre><code>' + mdEscape(code.join('\n')) + '</code></pre>');
			continue;
		}

		var h = line.match(/^\s*(#{1,6})\s+(.*)$/);
		if (h) {
			var level = h[1].length;
			out.push('<h' + level + '>' + mdInline(mdEscape(h[2].trim())) + '</h' + level + '>');
			i++;
			continue;
		}

		if (/^\s*(?:---+|\*\*\*+|___+)\s*$/.test(line)) {
			out.push('<hr>');
			i++;
			continue;
		}

		if (/^\s*>\s?/.test(line)) {
			var quote = [];
			while (i < lines.length && /^\s*>\s?/.test(lines[i])) {
				quote.push(lines[i].replace(/^\s*>\s?/, ''));
				i++;
			}
			out.push('<blockquote>' + mdBlock(quote.join('\n')) + '</blockquote>');
			continue;
		}

		var lm = line.match(/^(\s*)([-*+]|\d+\.)\s+(.*)$/);
		if (lm) {
			var ordered = /\d+\./.test(lm[2]);
			var items = [];
			while (i < lines.length) {
				var m = lines[i].match(/^(\s*)([-*+]|\d+\.)\s+(.*)$/);
				if (!m)
					break;
				var item = [ m[3] ];
				i++;
				while (i < lines.length && !blank(lines[i]) &&
				       !listItem(lines[i]) && !heading(lines[i]) && !fence(lines[i]) &&
				       /^\s+/.test(lines[i])) {
					item.push(lines[i].replace(/^\s+/, ''));
					i++;
				}
				items.push('<li>' + mdInline(mdEscape(item.join(' '))) + '</li>');
			}
			var tag = ordered ? 'ol' : 'ul';
			out.push('<' + tag + '>' + items.join('') + '</' + tag + '>');
			continue;
		}

		var para = [ line ];
		i++;
		while (i < lines.length && !blank(lines[i]) &&
		       !heading(lines[i]) && !fence(lines[i]) && !listItem(lines[i]) &&
		       !/^\s*>\s?/.test(lines[i]) &&
		       !/^\s*(?:---+|\*\*\*+|___+)\s*$/.test(lines[i])) {
			para.push(lines[i]);
			i++;
		}
		out.push('<p>' + mdInline(mdEscape(para.join('\n'))).replace(/\n/g, '<br>') + '</p>');
	}

	return out.join('\n');
}

function compatOf(meta, release) {
	var t = targetDash(meta && meta.local ? meta.local.target : '');
	var d = meta && meta.local ? (meta.local.device || '') : '';
	var names = [];
	if (d)
		names.push('ota-' + t + '-' + d + '.json');
	names.push('ota-' + t + '.json');
	var assets = (release && release.assets) || [];
	for (var i = 0; i < names.length; i++) {
		for (var j = 0; j < assets.length; j++) {
			if (assets[j].name === names[i])
				return { ok: true, name: names[i] };
		}
	}
	return { ok: false, name: names[0] };
}

function linkUrl(meta, url) {
	var m = meta && meta.config ? (meta.config.github_mirror || '') : '';
	if (!m || !url)
		return url;
	if (m.indexOf('%s') >= 0)
		return m.replace('%s', url);
	return m + url;
}

function kv(label, value) {
	return E('div', { 'class': 'qz-up-kv' }, [
		E('span', {}, label),
		E('span', {}, (value == null || value === '') ? '—' : value)
	]);
}

function badge(kind, text) {
	return E('span', { 'class': 'qz-up-badge ' + kind }, text);
}

function statusBadge(st) {
	var kind = st.kind === 'error' ? 'err'
		: (st.kind === 'update' || st.kind === 'warn') ? 'warn'
		: (st.kind === 'unknown') ? 'muted' : 'ok';
	return badge(kind, st.label);
}

function stageLabel(stage) {
	var map = {
		starting: _('Starting'),
		checking: _('Checking OTA source'),
		downloading: _('Downloading image'),
		verifying: _('Verifying image'),
		flashing: _('Preparing sysupgrade'),
		done: _('Done'),
		rebooting: _('Rebooting'),
		error: _('Failed'),
		no_update: _('No update on OTA source')
	};
	return map[stage] || stage || '—';
}

var STATUS_LABEL = {
	running: _('Running'),
	success: _('Started'),
	error: _('Failed'),
	no_update: _('No update'),
	idle: _('Idle')
};

return view.extend({
	load: function() {
		return Promise.all([
			uci.load('quartz').catch(function() {}).then(function() {
				return fs.exec('/usr/libexec/quartz-update', [ 'check' ]).catch(function() {
					return null;
				});
			}),
			readJson('/etc/quartz-package-restore.json')
		]).then(function(res) {
			var meta = jparse(res[0]);
			var restore = res[1];
			if (!meta)
				return { meta: null, release: null, restore: restore };
			var rel = (meta.github && meta.github.ok)
				? readJson(meta.github.release_file)
				: Promise.resolve(null);
			return rel.then(function(release) {
				return { meta: meta, release: release, restore: restore };
			});
		});
	},

	handleSave: null,
	handleSaveApply: null,
	handleReset: null,

	render: function(data) {
		var self = this;
		self.meta = data ? data.meta : null;
		self.release = data ? data.release : null;
		self.restoreResult = data ? data.restore : null;
		self.status = null;
		self.logText = '';
		self.pollTimer = null;
		self.pollFails = 0;
		self.rebootTicks = 0;

		self.warn = E('div', { 'class': 'qz-up-section qz-up-warn', style: 'display:none' });
		self.hero = E('div', { 'class': 'qz-up-section qz-up-hero' });
		self.githubCard = E('div', { 'class': 'qz-up-section qz-up-card' });
		self.otaCard = E('div', { 'class': 'qz-up-section qz-up-card' });
		self.progressCard = E('div', { 'class': 'qz-up-section qz-up-progress', style: 'display:none' });
		self.actions = E('div', { 'class': 'qz-up-actions' });

		self.btnCheck = E('button', {
			'class': 'cbi-button cbi-button-action',
			'click': ui.createHandlerFn(this, function() { return self.doCheck(false); })
		}, _('Check for updates'));
		self.btnForce = E('button', {
			'class': 'cbi-button',
			'click': ui.createHandlerFn(this, function() { return self.doCheck(true); })
		}, _('Force refresh'));
		self.btnApply = E('button', {
			'class': 'cbi-button cbi-button-negative',
			'click': ui.createHandlerFn(this, function() { return self.confirmApply(); })
		}, _('Upgrade with signed OTA'));

		self.actions.appendChild(self.btnCheck);
		self.actions.appendChild(self.btnForce);
		self.actions.appendChild(E('span', { 'class': 'spacer' }));
		self.actions.appendChild(self.btnApply);

		var advanced = self.buildAdvanced();
		var root = E('div', { 'id': 'qz-update-page' }, [
			E('style', {}, CSS),
			self.warn,
			self.hero,
			E('div', { 'class': 'qz-up-grid' }, [ self.githubCard, self.otaCard ]),
			self.actions,
			self.progressCard,
			advanced
		]);

		self.refresh();
		self.loadStatus().then(function() {
			if (self.status && self.status.state === 'running')
				self.startPoll();
		});
		return root;
	},

	buildAdvanced: function() {
		var self = this;
		var cfg = (self.meta && self.meta.config) || {};
		var api = E('input', { 'class': 'cbi-input-text', 'value': cfg.github_api || 'https://api.github.com' });
		var mirror = E('input', { 'class': 'cbi-input-text', 'value': cfg.github_mirror || '', 'placeholder': 'https://gh-proxy.example/' });
		var repo = E('input', { 'class': 'cbi-input-text', 'value': cfg.github_repo || 'quartzwrt/QuartzWrt-Builder' });
		var ttl = E('input', { 'class': 'cbi-input-text', 'value': String(cfg.check_ttl || 21600) });
		var save = E('button', {
			'class': 'cbi-button cbi-button-apply',
			'click': ui.createHandlerFn(this, function() {
				var apiVal = (api.value || '').trim() || 'https://api.github.com';
				var mirrorVal = (mirror.value || '').trim();
				var repoVal = (repo.value || '').trim() || 'quartzwrt/QuartzWrt-Builder';
				var ttlVal = parseInt(ttl.value, 10);
				if (!/^\d+$/.test(String(ttlVal)) || ttlVal < 300)
					ttlVal = 21600;
				uci.set('quartz', 'ota', 'github_api', apiVal.replace(/\/+$/, ''));
				uci.set('quartz', 'ota', 'github_mirror', mirrorVal);
				uci.set('quartz', 'ota', 'github_repo', repoVal);
				uci.set('quartz', 'ota', 'check_ttl', String(ttlVal));
				return uci.save().then(function() {
					return uci.apply().catch(function() {});
				}).then(function() {
					ui.addNotification(null, E('p', {}, _('Settings saved.')), 'info');
					return self.doCheck(true);
				}).catch(function(err) {
					ui.addNotification(null, E('p', {}, _('Failed to save settings: %s').format(err.message || err)), 'error');
				});
			})
		}, _('Save settings'));

		return E('div', { 'class': 'qz-up-section qz-up-advanced' }, [
			E('details', {}, [
				E('summary', {}, _('Advanced GitHub settings')),
				E('p', { 'class': 'qz-up-hint' },
					_('Used only for release checks and links. Firmware upgrades always use the signed OTA source configured on the device.')),
				E('div', { 'class': 'qz-up-form' }, [
					E('label', { 'class': 'qz-up-field' }, [
						E('span', {}, _('GitHub API base')),
						api
					]),
					E('label', { 'class': 'qz-up-field' }, [
						E('span', {}, _('Download/link mirror prefix (optional)')),
						mirror
					]),
					E('label', { 'class': 'qz-up-field' }, [
						E('span', {}, _('Repository (owner/name)')),
						repo
					]),
					E('label', { 'class': 'qz-up-field' }, [
						E('span', {}, _('Check cache TTL (seconds)')),
						ttl
					])
				]),
				E('div', { style: 'margin-top:12px' }, [ save ])
			])
		]);
	},

	refresh: function() {
		var self = this;
		var meta = self.meta;
		var release = self.release;

		/* ---- 本机版本 ---- */
		self.hero.innerHTML = '';
		if (!meta) {
			self.hero.appendChild(E('div', {}, [ E('h4', {}, _('QuartzWrt Update')), E('p', { 'class': 'qz-up-error' }, _('Update helper is unavailable. Reinstall luci-app-quartz-update.')) ]));
			self.githubCard.innerHTML = '';
			self.otaCard.innerHTML = '';
			self.btnApply.disabled = true;
			return;
		}

		var local = meta.local || {};
		var gh = meta.github || {};
		var ota = meta.ota || {};
		var isQuartz = local.quartz !== 0 && local.quartz !== false;
		var st = self.releaseStatus();
		if (!isQuartz)
			st = { kind: 'warn', label: _('Not a QuartzWrt firmware') };

		self.warn.innerHTML = '';
		if (!isQuartz) {
			self.warn.style.display = '';
			self.warn.appendChild(E('h4', {}, _('Not a QuartzWrt firmware')));
			self.warn.appendChild(E('p', {}, _('Please upgrade from LuCI System → Backup / Flash Firmware, and do not check "Keep configuration". The signed OTA upgrade on this page is unavailable.')));
		} else {
			self.warn.style.display = 'none';
		}

		self.hero.appendChild(E('div', { 'class': 'qz-up-hero-main' }, [
			E('div', { 'class': 'qz-up-kicker' }, _('Current version')),
			E('div', { 'class': 'qz-up-version' }, [
				E('span', {}, local.build_id || '—'),
				statusBadge(st)
			]),
			E('div', { 'class': 'qz-up-desc' }, local.description || _('Firmware'))
		]));
		self.hero.appendChild(E('div', { 'class': 'qz-up-meta' }, [
			kv(_('Target'), local.target || '—'),
			kv(_('Device'), local.device || '—'),
			kv(_('Architecture'), local.arch || '—'),
			kv(_('OTA source'), (meta.config && meta.config.ota_url) || '—')
		]));

		/* ---- GitHub ---- */
		self.githubCard.innerHTML = '';
		self.githubCard.appendChild(E('h4', {}, [
			_('GitHub Release'),
			gh.ok ? statusBadge(st) : badge('err', _('Check failed'))
		]));
		if (!gh.ok) {
			self.githubCard.appendChild(E('div', { 'class': 'qz-up-error' },
				gh.error || _('Unable to reach GitHub API.')));
			self.githubCard.appendChild(E('p', { 'class': 'qz-up-hint' },
				isQuartz ? _('Firmware upgrades can still use the official signed OTA source; see the right card.') : _('Use LuCI System → Backup / Flash Firmware for this firmware.')));
		} else if (!release) {
			self.githubCard.appendChild(E('div', { 'class': 'qz-up-error' }, _('Release data is unavailable.')));
		} else {
			var compat = compatOf(meta, release);
			self.githubCard.appendChild(E('div', { 'class': 'qz-up-kv' }, [
				E('span', {}, _('Latest')),
				E('span', {}, (release.tag_name || '—') + (release.name ? ' · ' + release.name : ''))
			]));
			self.githubCard.appendChild(kv(_('Published'), fmtDate(release.published_at)));
			self.githubCard.appendChild(E('div', { 'class': 'qz-up-kv' }, [
				E('span', {}, _('Device image')),
				E('span', {}, compat.ok ? compat.name : _('Not found in this release'))
			]));
			if (gh.stale)
				self.githubCard.appendChild(E('p', { 'class': 'qz-up-hint' }, _('GitHub is unreachable; showing the cached result.')));
			else if (gh.cached)
				self.githubCard.appendChild(E('p', { 'class': 'qz-up-hint' }, _('Cached result from %s.').format(fmtDate(new Date((gh.fetched_at || 0) * 1000).toISOString()))));
			if (release.body) {
				var notes = E('div', { 'class': 'qz-up-notes' });
				notes.innerHTML = mdBlock(release.body);
				self.githubCard.appendChild(E('details', {}, [
					E('summary', {}, _('Release notes')),
					notes
				]));
			}
			if (release.html_url) {
				self.githubCard.appendChild(E('p', { style: 'margin:10px 0 0' }, [
					E('a', {
						'class': 'qz-up-link',
						'href': linkUrl(meta, release.html_url),
						'target': '_blank',
						'rel': 'noopener'
					}, _('Open on GitHub'))
				]));
			}
		}

		/* ---- 官方 OTA ---- */
		self.otaCard.innerHTML = '';
		var otaBadge = !isQuartz ? badge('muted', _('Not applicable'))
			: ota.state === 'available' ? badge('warn', _('Upgrade available'))
			: ota.state === 'current' ? badge('ok', _('Up to date'))
			: ota.state === 'error' ? badge('err', _('Check failed'))
			: badge('muted', _('Unavailable'));
		self.otaCard.appendChild(E('h4', {}, [ _('Official signed OTA'), otaBadge ]));
		self.otaCard.appendChild(kv(_('Source'), (meta.config && meta.config.ota_url) || '—'));
		self.otaCard.appendChild(kv(_('Helper'), ota.helper ? _('Available') : _('Not installed')));
		if (!isQuartz)
			self.otaCard.appendChild(E('p', { 'class': 'qz-up-hint' }, _('Not applicable to non-QuartzWrt firmware.')));
		else if (ota.state === 'available')
			self.otaCard.appendChild(E('p', { 'class': 'qz-up-hint' }, _('A newer signed image is available from the official OTA source. The upgrade downloads, verifies and flashes it, then reboots.')));
		else if (ota.state === 'current')
			self.otaCard.appendChild(E('p', { 'class': 'qz-up-hint' }, _('The official OTA source reports the installed build is current. If GitHub shows a newer release, the source may not be synchronized yet.')));
		else if (ota.state === 'error')
			self.otaCard.appendChild(E('p', { 'class': 'qz-up-error' }, _('The official OTA source check failed. See the log below.')));
		else
			self.otaCard.appendChild(E('p', { 'class': 'qz-up-hint' }, _('Configure the OTA source in /etc/quartz-ota.url or uci quartz.ota.url to enable upgrades.')));

		if (ota.log) {
			self.otaCard.appendChild(E('details', {}, [
				E('summary', {}, _('OTA check log')),
				E('div', { 'class': 'qz-up-log', 'id': 'qz-up-ota-log' }, '…')
			]));
			fs.read(ota.log).then(function(text) {
				var el = document.getElementById('qz-up-ota-log');
				if (el) el.textContent = text || '—';
			}).catch(function() {
				var el = document.getElementById('qz-up-ota-log');
				if (el) el.textContent = _('Unable to read the log.');
			});
		}

		self.renderRestore();

		self.btnApply.disabled = !isQuartz || !ota.available;
		self.btnApply.title = !isQuartz ? _('Not a QuartzWrt firmware') : (ota.available ? '' : _('No upgrade is available from the official OTA source.'));
	},

	renderRestore: function() {
		var self = this;
		var r = self.restoreResult;
		if (!r || typeof r !== 'object' || !r.state)
			return;
		var meta = self.meta || {};
		var local = meta.local || {};
		if (local.quartz === 0 || local.quartz === false)
			return;
		var labels = {
			running: _('Restoring'),
			waiting: _('Waiting for network'),
			success: _('Restored'),
			partial: _('Partly restored'),
			failed: _('Restore failed')
		};
		var kind = r.state === 'success' ? 'ok'
			: (r.state === 'partial' || r.state === 'waiting' || r.state === 'running') ? 'warn' : 'err';
		var failed = Array.isArray(r.failed) ? r.failed : [];
		var box = E('div', { 'class': 'qz-up-restore' }, [
			E('h5', {}, [
				_('Packages after last upgrade'),
				badge(kind, labels[r.state] || r.state)
			]),
			E('p', { 'class': 'qz-up-hint' },
				_('Total %s · reinstalled %s · skipped %s · failed %s').format(
					r.total || 0, r.installed || 0, r.skipped || 0, failed.length))
		]);
		if (r.message)
			box.appendChild(E('p', { 'class': 'qz-up-hint' }, r.message));
		if (failed.length)
			box.appendChild(E('div', { 'class': 'qz-up-log' }, failed.join('\n')));
		self.otaCard.appendChild(box);
	},

	releaseStatus: function() {
		var self = this;
		var meta = self.meta, release = self.release;
		if (!meta || !meta.github || !meta.github.ok)
			return { kind: 'error', label: _('Check failed') };
		if (!release || !release.tag_name)
			return { kind: 'unknown', label: _('Unknown') };
		var local = parseSemver(meta.local && meta.local.build_id);
		var latest = parseSemver(release.tag_name);
		if (!latest)
			return { kind: 'unknown', label: _('Unknown release') };
		if (!local)
			return { kind: 'dev', label: _('Development build') };
		var c = cmpSemver(local, latest);
		if (c < 0)
			return { kind: 'update', label: _('Update available') };
		if (c === 0)
			return { kind: 'current', label: _('Up to date') };
		return { kind: 'ahead', label: _('Local build is newer') };
	},

	doCheck: function(force) {
		var self = this;
		self.btnCheck.disabled = true;
		self.btnForce.disabled = true;
		self.btnCheck.textContent = _('Checking…');
		var args = force ? [ 'check', '--force' ] : [ 'check' ];
		return fs.exec('/usr/libexec/quartz-update', args).then(function(res) {
			var meta = jparse(res);
			if (!meta) {
				ui.addNotification(null, E('p', {}, _('Update check failed.')), 'error');
				return;
			}
			self.meta = meta;
			if (meta.github && meta.github.ok)
				return readJson(meta.github.release_file).then(function(rel) {
					self.release = rel;
					self.refresh();
				});
			self.release = null;
			self.refresh();
		}).catch(function(err) {
			ui.addNotification(null, E('p', {}, _('Update check failed: %s').format(err.message || err)), 'error');
		}).then(function() {
			self.btnCheck.disabled = false;
			self.btnForce.disabled = false;
			self.btnCheck.textContent = _('Check for updates');
		});
	},

	confirmApply: function() {
		var self = this;
		var keep = E('input', { 'type': 'checkbox', 'checked': 'checked' });
		var restore = E('input', { 'type': 'checkbox', 'checked': 'checked' });
		var userPkgs = (self.meta && self.meta.packages && self.meta.packages.user_installed) || 0;
		var restoreLabel = userPkgs > 0
			? _('Reinstall user-installed packages after upgrade (%s)').format(userPkgs)
			: _('Reinstall user-installed packages after upgrade');
		var restoreRow = E('label', { 'class': 'qz-up-keep' }, [ restore, E('span', {}, restoreLabel) ]);
		var restoreHint = E('p', { 'class': 'qz-up-hint' },
			_('After reboot the device reinstalls previously added packages from the signed software source. Requires network access.'));
		var syncRestore = function() {
			restore.disabled = !keep.checked;
			restoreRow.className = 'qz-up-keep' + (keep.checked ? '' : ' qz-up-disabled');
			restoreHint.textContent = keep.checked
				? _('After reboot the device reinstalls previously added packages from the signed software source. Requires network access.')
				: _('Not available without keeping configuration.');
		};
		keep.addEventListener('change', syncRestore);
		ui.showModal(_('Upgrade firmware'), [
			E('p', {}, _('The device will download the signed image from the official OTA source, verify it and reboot. Do not power off during the upgrade.')),
			E('label', { 'class': 'qz-up-keep' }, [ keep, E('span', {}, _('Keep configuration')) ]),
			E('p', { 'class': 'qz-up-hint' }, _('Unchecking wipes the current configuration (sysupgrade -n). Keeping it is recommended.')),
			restoreRow,
			restoreHint,
			E('div', { 'class': 'right' }, [
				E('button', { 'class': 'btn', 'click': ui.hideModal }, _('Cancel')),
				' ',
				E('button', {
					'class': 'btn cbi-button cbi-button-negative',
					'click': ui.createHandlerFn(this, function() {
						ui.hideModal();
						return self.startApply(keep.checked, keep.checked && restore.checked);
					})
				}, _('Upgrade'))
			])
		]);
	},

	startApply: function(keep, restore) {
		var self = this;
		var now = Math.floor(Date.now() / 1000);
		var args = [ 'apply', keep ? '--keep-config' : '--no-keep-config' ];
		if (keep && !restore)
			args.push('--no-restore-packages');
		var restoreFlag = (keep && restore) ? 1 : 0;

		/* 先乐观显示进度：rpcd 的 file exec 会等子进程的 stdout/stderr 管道 EOF，
		 * 后台 runner 可能让它等很久；不能把“开始升级”的 UI 绑在这个响应上。 */
		self.applyStartedAt = now;
		self.applyTicks = 0;
		self.status = {
			state: 'running',
			stage: 'starting',
			keep_config: keep ? 1 : 0,
			restore_packages: restoreFlag,
			started_at: now,
			updated_at: now,
			message: ''
		};
		self.renderProgress();
		self.startPoll();

		window.setTimeout(function() {
			if (self.status && self.status.state === 'running' &&
			    self.status.stage === 'starting' &&
			    (Math.floor(Date.now() / 1000) - (self.status.updated_at || 0)) > 20) {
				self.status = {
					state: 'error',
					stage: 'error',
					message: _('Unable to start the upgrade. Check the OTA source and log.'),
					keep_config: keep ? 1 : 0,
					restore_packages: restoreFlag,
					started_at: now,
					updated_at: Math.floor(Date.now() / 1000)
				};
				self.renderProgress();
				self.stopPoll();
			}
		}, 22000);

		return fs.exec('/usr/libexec/quartz-update', args).then(function(res) {
			var r = jparse(res);
			if (!r || !r.ok) {
				ui.addNotification(null, E('p', {}, (r && r.message) || _('Unable to start the upgrade.')), 'error');
			}
		}).catch(function(err) {
			/* rpcd 可能在后台 runner 仍运行时超时；最终以 status 轮询为准。 */
			ui.addNotification(null, E('p', {}, _('Unable to start the upgrade: %s').format(err.message || err)), 'error');
		});
	},

	loadStatus: function() {
		var self = this;
		return fs.exec('/usr/libexec/quartz-update', [ 'status' ]).then(function(res) {
			var st = jparse(res);
			if (st)
				self.status = st;
			return fs.read('/tmp/quartz-update/apply.log').then(function(text) {
				self.logText = text || '';
			}).catch(function() {});
		}).then(function() {
			self.renderProgress();
		}).catch(function() {});
	},

	startPoll: function() {
		var self = this;
		if (self.pollTimer)
			return;
		self.pollFails = 0;
		self.rebootTicks = 0;
		self.pollTimer = window.setInterval(function() {
			fs.exec('/usr/libexec/quartz-update', [ 'status' ]).then(function(res) {
				self.pollFails = 0;
				var st = jparse(res);
				self.applyTicks = (self.applyTicks || 0) + 1;
				if (st) {
					/* 刚点升级时，status 文件可能还是上一次的 success/error；
					 * 先忽略前 3 次非 running 结果，避免进度卡被立刻收起。 */
					var stale = self.applyStartedAt && self.status &&
						self.status.state === 'running' && st.state !== 'running' &&
						self.applyTicks <= 3;
					if (!stale)
						self.status = st;
				}
				return fs.read('/tmp/quartz-update/apply.log').then(function(text) {
					self.logText = text || '';
				}).catch(function() {});
			}).then(function() {
				self.renderProgress();
				var state = self.status && self.status.state;
				if (state && state !== 'running') {
					if (state === 'success' && self.status.stage === 'rebooting') {
						self.rebootTicks++;
						if (self.rebootTicks < 3)
							return;
					}
					self.stopPoll();
				}
			}).catch(function() {
				self.pollFails++;
				if (self.pollFails >= 3) {
					self.status = {
						state: 'error',
						stage: 'error',
						message: _('Connection lost. The device may be rebooting; reload after 2–3 minutes.'),
						keep_config: self.status ? self.status.keep_config : 0,
						restore_packages: self.status ? self.status.restore_packages : 0,
						started_at: self.status ? self.status.started_at : 0,
						updated_at: Math.floor(Date.now() / 1000)
					};
					self.renderProgress();
					self.stopPoll();
				}
			});
		}, 2000);
	},

	stopPoll: function() {
		if (this.pollTimer) {
			window.clearInterval(this.pollTimer);
			this.pollTimer = null;
		}
	},

	renderProgress: function() {
		var self = this;
		var st = self.status;
		self.progressCard.innerHTML = '';
		if (!st || st.state === 'idle') {
			self.progressCard.style.display = 'none';
			return;
		}
		self.progressCard.style.display = '';
		var kind = st.state === 'success' ? 'ok' : (st.state === 'error' ? 'err' : (st.state === 'no_update' ? 'warn' : 'info'));
		self.progressCard.appendChild(E('h4', {}, [
			_('Upgrade progress'),
			badge(kind, STATUS_LABEL[st.state] || st.state)
		]));
		self.progressCard.appendChild(E('div', { 'class': 'qz-up-stage' }, stageLabel(st.stage)));
		if (st.message)
			self.progressCard.appendChild(E('p', { 'class': 'qz-up-hint' }, st.message));
		if (st.stage === 'rebooting' || st.state === 'success')
			self.progressCard.appendChild(E('p', { 'class': 'qz-up-hint' }, _('The device is rebooting. Wait 2–3 minutes, then reload this page.')));
		var log = E('div', { 'class': 'qz-up-log' });
		log.textContent = self.logText ? self.logText.split('\n').slice(-24).join('\n') : '…';
		self.progressCard.appendChild(log);
		if (st.state !== 'running')
			self.progressCard.appendChild(E('div', { style: 'margin-top:10px' }, [
				E('button', { 'class': 'cbi-button', 'click': function() { window.location.reload(); } }, _('Reload'))
			]));
	}
});
