'use strict';
/*
 * luci-theme-quartz — 侧边栏菜单渲染（v2 Quiet Glass）
 * 结构参考 luci-theme-bootstrap 的 menu-bootstrap.js，适配为 macOS 式侧边栏：
 *   - 主菜单: 当前模式（admin 等）的类别 → 分组标题 + 图标 + 页面条目
 *   - 页头: 在 #view 顶部注入 .qz-page-head（类别 → 页面标题）
 *   - 面包屑: 填充顶栏 #qz-crumbs
 *   - 表格: 为有表头的表回填 td[data-title]，供 ≤600px 一行一卡
 *   - 页签: 仍渲染到 #tabmenu（内容区顶部）
 *   - 模式菜单: 渲染到侧边栏底部 #modemenu
 */
'require baseclass';
'require ui';

/* 菜单名 → sprite 图标。未知项回退类别图标，再回退圆点。 */
var QZ_ICONS = {
	overview: 'grid', dashboard: 'grid', status: 'grid',
	routes: 'route', routing: 'route', routesj: 'route', staticroutes: 'route',
	firewall: 'shield', nftables: 'shield', iptables: 'shield',
	logs: 'file', syslog: 'file', dmesg: 'file',
	processes: 'cpu',
	realtime: 'activity', load: 'activity', bandwidth: 'activity', connections: 'activity',
	channel_analysis: 'wifi',
	system: 'sliders',
	package: 'package', software: 'package', 'package-manager': 'package',
	'quartz-config': 'palette', theme: 'palette',
	admin: 'lock', password: 'lock', dropbear: 'lock', sshkeys: 'lock', uhttpd: 'lock', repokeys: 'lock',
	startup: 'power',
	crontab: 'clock',
	mounts: 'database',
	flash: 'upload', backup: 'upload',
	reboot: 'refresh',
	terminal: 'terminal', ttyd: 'terminal',
	ddns: 'globe',
	tailscale: 'link',
	'usb-tether': 'smartphone',
	network: 'server', interfaces: 'server',
	wireless: 'wifi',
	dhcp: 'database', dns: 'database', hostname: 'tag',
	diagnostics: 'wrench',
	switch: 'layers',
	modem: 'signal', qmodem: 'signal', sim: 'smartphone', sms: 'message', at: 'terminal',
	openclash: 'shield', vpn: 'shield', easytier: 'globe', lucky: 'globe',
	docker: 'box', containers: 'layers', dockerman: 'box',
	bandix: 'activity', homebox: 'activity', fancontrol: 'refresh'
};

var QZ_CAT_ICONS = {
	status: 'activity',
	system: 'sliders',
	services: 'globe',
	network: 'server',
	modem: 'signal',
	vpn: 'shield',
	nas: 'database',
	docker: 'box'
};

function qzIconName(item, cat) {
	var names = [item && item.name, cat && cat.name];
	for (var i = 0; i < names.length; i++) {
		var n = names[i];
		if (n && QZ_ICONS[n])
			return QZ_ICONS[n];
	}
	return (cat && QZ_CAT_ICONS[cat.name]) || 'dot';
}

function qzIconEl(name) {
	var span = E('span', { 'class': 'qz-nav-icon', 'aria-hidden': 'true' });
	span.innerHTML = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" ' +
		'stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round">' +
		'<use href="#qz-i-' + name + '"/></svg>';
	return span;
}

/* ---- status/overview 仪表盘化：从 LuCI 原生长表读数据，重排成 v2 草稿的
 * KPI + 系统信息 + 网络接口；原表保留为隐藏数据源，轮询仍会更新。 ---- */

function qzSecTitle(sec) {
	const h = sec.querySelector('.cbi-title h3, .cbi-title h2, h3, h2');
	if (!h)
		return '';
	const clone = h.cloneNode(true);
	const label = clone.querySelector('.label');
	if (label)
		label.remove();
	return (clone.textContent || '').trim();
}

const QZ_SEC_ALIASES = {
	'system': 'system', '系统': 'system',
	'modem info': 'modem', 'modem': 'modem',
	'调制解调器信息': 'modem', '模组信息': 'modem', '调制解调器': 'modem',
	'memory': 'memory', '内存': 'memory',
	'storage': 'storage', '存储': 'storage', '储存': 'storage',
	'port status': 'port', '端口状态': 'port', '端口': 'port',
	'network': 'network', '网络': 'network',
	'dhcp leases': 'dhcp', 'dhcp 租约': 'dhcp', 'dhcp租约': 'dhcp',
	'wireless': 'wireless', '无线': 'wireless',
	'dsl': 'dsl'
};

function qzSecKey(title) {
	const t = (title || '').toLowerCase().replace(/\s+/g, ' ').trim();
	return QZ_SEC_ALIASES[t] || t;
}

function qzRows(sec) {
	const table = sec.querySelector('table');
	if (!table)
		return [];
	return Array.from(table.querySelectorAll('tr')).filter((tr) => tr.closest('table') === table);
}

function qzRowByLabel(sec, re) {
	const rows = qzRows(sec);
	for (let i = 0; i < rows.length; i++) {
		const cells = rows[i].children;
		if (cells.length >= 2 && re.test((cells[0].textContent || '').trim()))
			return rows[i];
	}
	return null;
}

function qzCellText(tr, idx) {
	if (!tr)
		return '';
	const cell = tr.children[idx || 1];
	return cell ? (cell.textContent || '').trim() : '';
}

function qzProgress(tr) {
	if (!tr)
		return null;
	const el = tr.querySelector('.cbi-progressbar');
	if (!el)
		return null;
	const m = (el.getAttribute('title') || '').match(/^(.+?)\s*\/\s*(.+?)\s*\(([\d.]+)%\)$/);
	if (!m)
		return null;
	return { used: m[1].trim(), total: m[2].trim(), pct: parseFloat(m[3]) };
}

function qzNumUnit(s) {
	const m = (s || '').match(/^([\d.]+)\s*(.*)$/);
	if (!m)
		return { num: s || '', unit: '' };
	let num = m[1];
	if (num.indexOf('.') >= 0)
		num = num.replace(/0+$/, '').replace(/\.$/, '');
	return { num: num, unit: m[2] || '' };
}

function qzStatus(text, cls) {
	return E('span', { 'class': 'qz-status ' + (cls || 'ok') }, [ text ]);
}

function qzKpi(key, label, meta, usage) {
	const card = E('div', { 'class': 'qz-kpi', 'data-qz-kpi': key });
	card.appendChild(E('div', { 'class': 'qz-kpi-label' }, [ label ]));
	const value = E('div', { 'class': 'qz-kpi-value' });
	card.appendChild(value);
	card._value = value;

	if (meta)
		card.appendChild(E('div', { 'class': 'qz-kpi-meta' }, [ meta ]));

	if (usage) {
		const bar = E('div', { 'class': 'qz-kpi-bar' });
		const fill = E('i');
		fill.style.width = Math.max(0, Math.min(100, usage.pct || 0)) + '%';
		bar.appendChild(fill);
		card.appendChild(bar);
		card._fill = fill;
	}

	return card;
}

function qzSetKpiUsage(card, usage) {
	if (!card || !usage)
		return;
	const key = usage.used + '|' + usage.total + '|' + usage.pct;
	if (card._usageKey === key)
		return;
	card._usageKey = key;

	const value = card._value;
	const u = qzNumUnit(usage.used);
	value.innerHTML = '';
	value.appendChild(document.createTextNode(u.num));
	value.appendChild(E('small', {}, [ ' ' + [ u.unit, usage.total ].filter(Boolean).join(' / ') ]));
	if (card._fill)
		card._fill.style.width = Math.max(0, Math.min(100, usage.pct || 0)) + '%';
}

const QZ_FIELD_ALIASES = {
	'协议': 'Protocol',
	'地址': 'Address',
	'网关': 'Gateway',
	'已连接': 'Connected',
	'分发前缀': 'Prefix Delegated',
	'设备': 'Device',
	'MAC 地址': 'MAC address'
};

function qzIfacebox(box) {
	const titleEl = box.querySelector('.ifacebox-head strong');
	const body = box.querySelector('.ifacebox-body');
	const fields = {};
	if (body) {
		/* 父区段被隐藏后 innerText 为空，必须直接读 .nowrap 文本节点 */
		Array.from(body.querySelectorAll('.nowrap')).forEach((el) => {
			const line = (el.textContent || '').replace(/\s+/g, ' ').trim();
			const m = line.match(/^([^:]+):\s*(.*)$/);
			if (m) {
				const key = QZ_FIELD_ALIASES[m[1].trim()] || m[1].trim();
				if (!fields[key])
					fields[key] = m[2].trim();
			}
		});
	}
	return {
		title: titleEl ? (titleEl.textContent || '').trim() : '',
		active: !!box.querySelector('.ifacebox-head.active'),
		fields: fields
	};
}

return baseclass.extend({
	__init__() {
		ui.menu.load().then((tree) => this.render(tree));
	},

	render(tree) {
		this.renderModeMenu(tree);
		this.renderSidebar(tree);
		this.renderCrumbs(tree);
		this.renderPageHead(tree);
		this.annotateTables();
		this.renderStatusOverview();

		let node = tree;
		let url = '';

		if (L.env.dispatchpath.length >= 3) {
			for (var i = 0; i < 3 && node; i++) {
				node = node.children[L.env.dispatchpath[i]];
				url = url + (url ? '/' : '') + L.env.dispatchpath[i];
			}

			if (node)
				this.renderTabMenu(node, url);
		}
	},

	/* 当前激活的模式名（requestpath[0]，否则第一个可见模式） */
	activeModeName(tree) {
		const children = ui.menu.getChildren(tree);

		if (!children.length)
			return null;

		if (L.env.requestpath.length) {
			const name = L.env.requestpath[0];
			if (children.some((c) => c.name === name))
				return name;
		}

		return children[0].name;
	},

	/* 当前 dispatchpath 对应的类别 / 页面节点 */
	currentNodes(tree) {
		const modeName = this.activeModeName(tree);
		const modeNode = modeName ? tree.children[modeName] : null;
		const dispatch = L.env.dispatchpath;
		let cat = null, item = null;

		if (!modeNode)
			return { modeName, cat, item };

		const cats = ui.menu.getChildren(modeNode);
		if (dispatch.length >= 2)
			cat = cats.find((c) => c.name === dispatch[1]) || null;

		if (cat && dispatch.length >= 3) {
			const items = ui.menu.getChildren(cat);
			item = items.find((i) => i.name === dispatch[2]) || null;
		}

		return { modeName, cat, item };
	},

	pageTitle(cat, item) {
		if (item && item.title)
			return _(item.title);
		if (cat && cat.title)
			return _(cat.title);
		const t = (document.title || '').split('|').pop();
		return (t || '').trim();
	},

	renderSidebar(tree) {
		const container = document.querySelector('#qz-nav');
		if (!container)
			return;

		const modeName = this.activeModeName(tree);
		const modeNode = modeName ? tree.children[modeName] : null;
		if (!modeNode)
			return;

		const dispatch = L.env.dispatchpath;

		ui.menu.getChildren(modeNode).forEach((cat) => {
			const pages = ui.menu.getChildren(cat);
			const items = pages.length ? pages : [cat];

			const group = E('div', { 'class': 'qz-nav-group' });

			if (pages.length)
				group.appendChild(E('h6', { 'class': 'qz-nav-title' }, [ _(cat.title) ]));

			const ul = E('ul');
			items.forEach((item) => {
				const href = pages.length
					? L.url(modeName, cat.name, item.name)
					: L.url(modeName, cat.name);

				const active = pages.length
					? (dispatch[0] === modeName && dispatch[1] === cat.name && dispatch[2] === item.name)
					: (dispatch[0] === modeName && dispatch[1] === cat.name);

				ul.appendChild(E('li', { 'class': 'qz-nav-item' + (active ? ' active' : '') }, [
					E('a', { href: href, title: _(item.title) }, [
						qzIconEl(qzIconName(item, cat)),
						E('span', {}, [ _(item.title) ])
					])
				]));
			});

			group.appendChild(ul);
			container.appendChild(group);
		});
	},

	renderCrumbs(tree) {
		const el = document.querySelector('#qz-crumbs');
		if (!el)
			return;

		const { cat, item } = this.currentNodes(tree);
		const title = this.pageTitle(cat, item);
		const catTitle = (cat && cat.title) ? _(cat.title) : '';

		el.innerHTML = '';

		if (catTitle && item && catTitle.toLowerCase() !== title.toLowerCase()) {
			el.appendChild(E('span', {}, [ catTitle ]));
			el.insertAdjacentHTML('beforeend',
				'<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" ' +
				'stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">' +
				'<use href="#qz-i-chevron"/></svg>');
		}

		el.appendChild(E('strong', {}, [ title ]));
	},

	renderPageHead(tree) {
		const main = document.querySelector('#maincontent');
		if (!main || document.body.classList.contains('qz-blank'))
			return;

		/* Dashboard 是 Vue 自绘落地页，不注入主题页头 */
		const mode = L.env.dispatchpath[1];
		if (mode === 'dashboard' || mode === 'dashboard-vantage')
			return;

		/* 错误页（404）没有 #view，保留它自己的大标题，不注入主题页头 */
		const outerH2 = main.querySelector(':scope > h2');
		if (!document.querySelector('#view') && outerH2 &&
		    /404|not\s*found/i.test(outerH2.textContent || ''))
			return;

		/* 少数页面没有 #view（直接输出到 #maincontent）：在 #maincontent 顶部注入 */
		const view = document.querySelector('#view');
		if (!view) {
			let head = main.querySelector(':scope > .qz-page-head');
			if (!head) {
				head = E('div', { 'class': 'qz-page-head' });
				main.insertBefore(head, main.firstChild);
			}
			this.updatePageHead(tree, main, head);
			return;
		}

		let head = view.querySelector('.qz-page-head');
		if (!head) {
			head = E('div', { 'class': 'qz-page-head' });
			view.insertBefore(head, view.firstChild);
		}

		this.updatePageHead(tree, view, head);

		if (this._pageHeadObserver || !window.MutationObserver)
			return;

		let timer = null;
		const obs = new MutationObserver(() => {
			clearTimeout(timer);
			timer = setTimeout(() => {
				if (!document.querySelector('#view'))
					return;
				this.renderPageHead(tree);
				this.renderStatusOverview();
			}, 120);
		});
		obs.observe(view, { childList: true, subtree: true });
		this._pageHeadObserver = obs;
	},

	updatePageHead(tree, view, head) {
		const { cat, item } = this.currentNodes(tree);

		/* 少数模板把页面 h2 放在 #view 外（如 status/overview 的 Status），
		 * 页头已经接管标题，这里统一隐藏，避免出现第二个大标题。 */
		const outerH2 = document.querySelector('#maincontent > h2');
		if (outerH2)
			outerH2.classList.add('qz-h2-hidden');

		const h2 = view.querySelector('h2');
		const h2Text = h2 ? h2.textContent.trim() : '';
		const itemTitle = (item && item.title) ? _(item.title) : '';
		const catTitle = (cat && cat.title) ? _(cat.title) : '';

		/* 页面标题来源判定：只有“页面级 h2”才覆盖菜单标题。
		 * 标准 cbi 页的 h2 直接挂在 .cbi-map / #view 下；qmodem 等自绘页的
		 * h2 是 tab 内容里的区段标题（如 Base Information），不能拿来当页名。 */
		const parent = h2 ? h2.parentElement : null;
		const pageLevel = !!(parent && (
			parent.classList.contains('cbi-map') ||
			parent.classList.contains('cbi-map-tabbed') ||
			parent.id === 'view'
		));
		const matchesMenu = h2Text && (
			h2Text.toLowerCase() === itemTitle.toLowerCase() ||
			h2Text.toLowerCase() === catTitle.toLowerCase()
		);
		const startsWithMenu = !!h2Text && !!itemTitle &&
			h2Text.toLowerCase().indexOf(itemTitle.toLowerCase()) === 0;
		const useH2 = !!h2Text && (pageLevel || matchesMenu || startsWithMenu || !itemTitle);

		const title = useH2 ? h2Text : (itemTitle || catTitle);
		if (!title)
			return;

		if (useH2 && h2)
			h2.classList.add('qz-h2-hidden');

		/* 页头左列包一层，避免 eyebrow 与 h1 在 flex 的 space-between 下被推到两端 */
		let main = head.querySelector('.qz-page-head-main');
		if (!main) {
			main = E('div', { 'class': 'qz-page-head-main' });
			head.insertBefore(main, head.firstChild);
		}

		let eyebrow = catTitle;
		if (eyebrow.toLowerCase() === title.toLowerCase())
			eyebrow = '';

		let eb = main.querySelector('.qz-eyebrow');
		if (eyebrow) {
			if (!eb) {
				eb = E('div', { 'class': 'qz-eyebrow' });
				main.insertBefore(eb, main.firstChild);
			}
			if (eb.textContent !== eyebrow)
				eb.textContent = eyebrow;
		} else if (eb) {
			eb.remove();
		}

		let h1 = main.querySelector('h1');
		if (!h1) {
			h1 = E('h1', {});
			main.appendChild(h1);
		}
		if (h1.textContent !== title)
			h1.textContent = title;
	},

	/* 为真实表格回填 data-title，供手机端一行一卡；动态内容用 MutationObserver 续标 */
	annotateTables() {
		const view = document.querySelector('#view');
		if (!view || document.body.classList.contains('qz-blank'))
			return;

		const annotateOne = (table) => {
			if (table.classList.contains('qz-kv') || table.closest('.qz-nav'))
				return;

			let headerRow = null, headers = [];
			const thead = table.querySelector('thead');
			if (thead && thead.querySelector('tr')) {
				headerRow = thead.querySelector('tr');
				headers = Array.from(headerRow.children).map((c) => (c.textContent || '').trim());
			} else {
				const first = table.querySelector('tr');
				if (first) {
					const ths = Array.from(first.children).filter((c) => c.tagName === 'TH');
					if (ths.length >= 2) {
						headerRow = first;
						headers = Array.from(first.children).map((c) => (c.textContent || '').trim());
					}
				}
			}

			if (headers.length < 2)
				return;

			let annotated = 0;
			Array.from(table.querySelectorAll('tr')).forEach((tr) => {
				if (tr === headerRow || tr.closest('table') !== table)
					return;
				const cells = Array.from(tr.children).filter((c) => c.tagName === 'TD');
				if (cells.length < 2)
					return;

				cells.forEach((td, i) => {
					const title = headers[i] || '';
					if (td.getAttribute('data-title') !== title)
						td.setAttribute('data-title', title);
				});
				annotated++;
			});

			if (annotated > 0) {
				table.classList.add('qz-cardtable');
				table.classList.remove('qz-emptytable');
				if (headerRow)
					headerRow.classList.add('qz-header-row');
			} else {
				/* 有表头但没有数据行：手机端隐藏表头，让空态文案占满宽度 */
				table.classList.remove('qz-cardtable');
				table.classList.add('qz-emptytable');
				if (headerRow)
					headerRow.classList.add('qz-header-row');
			}
		};

		Array.from(view.querySelectorAll('table')).forEach(annotateOne);

		if (this._tableObserver || !window.MutationObserver)
			return;

		let timer = null;
		const obs = new MutationObserver(() => {
			clearTimeout(timer);
			timer = setTimeout(() => this.annotateTables(), 160);
		});
		obs.observe(view, { childList: true, subtree: true });
		this._tableObserver = obs;
	},

	/* status/overview：v2 仪表盘（KPI + 系统信息 + 网络接口） */
	renderStatusOverview() {
		const view = document.querySelector('#view');
		if (!view || !L.env.dispatchpath ||
		    L.env.dispatchpath[1] !== 'status' || L.env.dispatchpath[2] !== 'overview')
			return;

		if (document.getElementById('qz-overview-summary')) {
			this.syncStatusOverview();
			return;
		}

		const sections = Array.from(view.children).filter((el) =>
			el.classList && el.classList.contains('cbi-section'));
		const byTitle = {};
		sections.forEach((sec) => {
			const key = qzSecKey(qzSecTitle(sec));
			if (key && !byTitle[key])
				byTitle[key] = sec;
		});

		const sys = byTitle.system || sections[0];
		if (!sys)
			return;

		const mem = byTitle.memory, sto = byTitle.storage, net = byTitle.network;
		const sysVal = (re) => qzCellText(qzRowByLabel(sys, re));

		const summary = E('div', { 'id': 'qz-overview-summary' });

		/* KPI 条 */
		const kpis = E('div', { 'class': 'qz-kpi-grid' });

		const uptimeKpi = qzKpi('uptime', _('Uptime'), qzStatus(_('Running')));
		uptimeKpi._value.textContent = sysVal(/^(Uptime|运行时间|已运行时长)$/i) || '—';
		kpis.appendChild(uptimeKpi);

		const loadKpi = qzKpi('load', _('Load') + ' (1 / 5 / 15)',
			qzStatus(_('CPU') + ' ' + (sysVal(/^(CPU usage|CPU 使用率)/i) || '—')));
		loadKpi._value.textContent = sysVal(/^(Load Average|平均负载|负载)$/i) || '—';
		kpis.appendChild(loadKpi);

		const memUsage = mem ? qzProgress(qzRowByLabel(mem, /^(Used|已用|已使用)$/i)) : null;
		if (memUsage) {
			const k = qzKpi('memory', _('Memory'), null, memUsage);
			qzSetKpiUsage(k, memUsage);
			kpis.appendChild(k);
		}

		const stoUsage = sto ? qzProgress(qzRowByLabel(sto, /^(Disk space|磁盘空间)$/i)) : null;
		if (stoUsage) {
			const k = qzKpi('storage', _('Storage'), null, stoUsage);
			qzSetKpiUsage(k, stoUsage);
			kpis.appendChild(k);
		}

		summary.appendChild(kpis);

		/* 系统信息：3 行 × 2 对 KV，长固件串可换行 */
		const sysCard = E('div', { 'class': 'cbi-section qz-overview-card' });
		const sysHead = E('div', { 'class': 'qz-card-head' });
		sysHead.appendChild(E('div', {}, [ E('div', { 'class': 'qz-card-title' }, [ _('System') ]) ]));
		sysHead.appendChild(E('div', { 'class': 'qz-card-actions' }, [ qzStatus(_('Running')) ]));
		sysCard.appendChild(sysHead);

		const kv = E('table', { 'class': 'table qz-kv' });
		const tbody = E('tbody');
		const addKvRow = (pairs) => {
			const tr = E('tr');
			pairs.forEach((p) => {
				tr.appendChild(E('th', {}, [ p[0] ]));
				const td = E('td', {
					'class': p[3] ? 'qz-mono' : '',
					'data-qz-kv': p[2]
				}, [ p[1] || '—' ]);
				if (p[1])
					td.title = p[1];
				tr.appendChild(td);
			});
			tbody.appendChild(tr);
		};

		addKvRow([
			[ _('Hostname'), sysVal(/^(Hostname|主机名)$/i), 'hostname', false ],
			[ _('Model'), sysVal(/^(Model|型号)$/i), 'model', false ]
		]);
		addKvRow([
			[ _('Firmware Version'), sysVal(/^(Firmware Version|固件版本)$/i), 'firmware', true ],
			[ _('Kernel Version'), sysVal(/^(Kernel Version|内核版本|内核)$/i), 'kernel', true ]
		]);
		addKvRow([
			[ _('Architecture'), sysVal(/^(Architecture|架构)$/i), 'architecture', true ],
			[ _('Local Time'), sysVal(/^(Local Time|本地时间)$/i), 'localtime', true ]
		]);

		kv.appendChild(tbody);
		sysCard.appendChild(kv);
		summary.appendChild(sysCard);

		/* 网络接口：把 Network 区的 IPv4/IPv6 Upstream 框转成表格 */
		if (net) {
			const boxes = Array.from(net.querySelectorAll('.network-status-table .ifacebox'));
			const netCard = E('div', { 'class': 'cbi-section qz-overview-card' });

			if (boxes.length) {
				const connRow = qzRowByLabel(net, /^(Active Connections|活动连接|活动连接数)$/i);
				const onlineRow = qzRowByLabel(net, /^(Online Users|在线用户|在线用户数)$/i);
				const conn = qzProgress(connRow);
				const online = qzCellText(onlineRow);

				const netSub = E('div', { 'class': 'qz-card-sub', 'data-qz-net-sub': '1' },
					[ [ conn ? conn.used + ' ' + _('Connections') : null,
					    online ? _('Online Users') + ': ' + online : null
					  ].filter(Boolean).join(' · ') || _('WAN upstream connections') ]);

				const netHead = E('div', { 'class': 'qz-card-head' });
				netHead.appendChild(E('div', {}, [
					E('div', { 'class': 'qz-card-title' }, [ _('Network') ]),
					netSub
				]));
				netHead.appendChild(E('div', { 'class': 'qz-card-actions' }, [
					E('a', {
						'class': 'cbi-button cbi-button-link',
						'href': L.url('admin', 'network', 'network')
					}, [ _('Settings') ])
				]));
				netCard.appendChild(netHead);

				const nt = E('table', { 'class': 'table qz-overview-net' });
				const nthead = E('thead');
				nthead.appendChild(E('tr', {}, [
					E('th', {}, [ _('Interface') ]),
					E('th', {}, [ _('Status') ]),
					E('th', {}, [ _('Address') ]),
					E('th', {}, [ _('Gateway') ]),
					E('th', {}, [ _('Connected') ])
				]));
				nt.appendChild(nthead);

				const ntbody = E('tbody');
				boxes.forEach((box, idx) => {
					const info = qzIfacebox(box);
					const f = info.fields;
					const addr = f.Address || f['Prefix Delegated'] || '';

					const tr = E('tr');
					const iface = E('td');
					iface.appendChild(E('div', {}, [ info.title || ('IPv' + (idx + 1)) ]));
					if (f.Protocol)
						iface.appendChild(E('div', { 'class': 'qz-sub' }, [ f.Protocol ]));
					tr.appendChild(iface);

					const status = qzStatus(info.active ? _('Connected') : _('Disconnected'),
						info.active ? 'ok' : 'idle');
					status.setAttribute('data-qz-net-status', String(idx));
					tr.appendChild(E('td', {}, [ status ]));

					const tdAddr = E('td', {
						'class': 'qz-mono',
						'data-qz-net': idx + '-address'
					}, [ addr || '—' ]);
					if (addr)
						tdAddr.title = addr;
					tr.appendChild(tdAddr);

					const gw = f.Gateway || '';
					const tdGw = E('td', {
						'class': 'qz-mono',
						'data-qz-net': idx + '-gateway'
					}, [ gw || '—' ]);
					if (gw)
						tdGw.title = gw;
					tr.appendChild(tdGw);

					tr.appendChild(E('td', { 'data-qz-net': idx + '-connected' },
						[ f.Connected || '—' ]));

					ntbody.appendChild(tr);
				});
				nt.appendChild(ntbody);
				netCard.appendChild(nt);
				summary.appendChild(netCard);
			}
		}

		const head = view.querySelector('.qz-page-head');
		if (head)
			view.insertBefore(summary, head.nextSibling);
		else
			view.insertBefore(summary, view.firstChild);

		view.classList.add('qz-overview');

		/* 页头刷新按钮（草稿同款） */
		if (head && !head.querySelector('.qz-overview-refresh')) {
			let actions = head.querySelector('.qz-page-head-actions');
			if (!actions) {
				actions = E('div', { 'class': 'qz-page-head-actions' });
				head.appendChild(actions);
			}
			const btn = E('button', {
				'type': 'button',
				'class': 'cbi-button qz-overview-refresh'
			});
			btn.innerHTML = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" ' +
				'stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" ' +
				'aria-hidden="true"><use href="#qz-i-refresh"/></svg>';
			btn.appendChild(E('span', {}, [ _('Refresh') ]));
			btn.addEventListener('click', () => location.reload());
			actions.appendChild(btn);
		}

		/* 原 System / Network 保留为隐藏数据源；空区段（如 DSL）隐藏 */
		[ sys, net ].forEach((sec) => {
			if (sec)
				sec.classList.add('qz-overview-source');
		});

		sections.forEach((sec) => {
			if (sec === sys || sec === net)
				return;
			const key = qzSecKey(qzSecTitle(sec));
			if (/^(modem|dhcp|wireless|port|dsl)$/.test(key))
				sec.classList.add('qz-span-full');
			if (!sec.querySelector('table tr, .ifacebox, .cbi-progressbar'))
				sec.classList.add('qz-overview-source');
		});

		this.annotateTables();

		if (this._overviewTimer)
			clearInterval(this._overviewTimer);
		this._overviewTimer = setInterval(() => this.syncStatusOverview(), 2000);
	},

	/* 轮询/手动刷新后把隐藏源表的新值同步到仪表盘 */
	syncStatusOverview() {
		const view = document.querySelector('#view');
		const summary = document.getElementById('qz-overview-summary');
		if (!view || !summary)
			return;

		const sections = Array.from(view.children).filter((el) =>
			el.classList && el.classList.contains('cbi-section'));
		const byTitle = {};
		sections.forEach((sec) => {
			const key = qzSecKey(qzSecTitle(sec));
			if (key && !byTitle[key])
				byTitle[key] = sec;
		});

		const sys = byTitle.system || sections[0], net = byTitle.network;
		const mem = byTitle.memory, sto = byTitle.storage;
		if (!sys)
			return;

		const sysVal = (re) => qzCellText(qzRowByLabel(sys, re));
		const setText = (sel, value) => {
			const el = summary.querySelector(sel);
			if (el && el.textContent !== value)
				el.textContent = value;
		};

		setText('[data-qz-kpi="uptime"] .qz-kpi-value',
			sysVal(/^(Uptime|运行时间|已运行时长)$/i) || '—');
		setText('[data-qz-kpi="load"] .qz-kpi-value',
			sysVal(/^(Load Average|平均负载|负载)$/i) || '—');
		setText('[data-qz-kpi="load"] .qz-kpi-meta .qz-status',
			_('CPU') + ' ' + (sysVal(/^(CPU usage|CPU 使用率)/i) || '—'));

		if (mem)
			qzSetKpiUsage(summary.querySelector('[data-qz-kpi="memory"]'),
				qzProgress(qzRowByLabel(mem, /^(Used|已用|已使用)$/i)));
		if (sto)
			qzSetKpiUsage(summary.querySelector('[data-qz-kpi="storage"]'),
				qzProgress(qzRowByLabel(sto, /^(Disk space|磁盘空间)$/i)));

		[ [ 'hostname', /^(Hostname|主机名)$/i ], [ 'model', /^(Model|型号)$/i ],
		  [ 'firmware', /^(Firmware Version|固件版本)$/i ], [ 'kernel', /^(Kernel Version|内核版本|内核)$/i ],
		  [ 'architecture', /^(Architecture|架构)$/i ], [ 'localtime', /^(Local Time|本地时间)$/i ]
		].forEach((p) => {
			const td = summary.querySelector('[data-qz-kv="' + p[0] + '"]');
			const val = sysVal(p[1]) || '—';
			if (td && td.textContent !== val) {
				td.textContent = val;
				td.title = val;
			}
		});

		if (!net)
			return;

		const boxes = Array.from(net.querySelectorAll('.network-status-table .ifacebox'));
		boxes.forEach((box, idx) => {
			const info = qzIfacebox(box);
			const f = info.fields;
			const addr = f.Address || f['Prefix Delegated'] || '';
			const gw = f.Gateway || '';

			[ [ idx + '-address', addr ], [ idx + '-gateway', gw ],
			  [ idx + '-connected', f.Connected || '' ]
			].forEach((p) => {
				const el = summary.querySelector('[data-qz-net="' + p[0] + '"]');
				const val = p[1] || '—';
				if (el && el.textContent !== val) {
					el.textContent = val;
					el.title = p[1] || '';
				}
			});

			const st = summary.querySelector('[data-qz-net-status="' + idx + '"]');
			if (st) {
				const stText = info.active ? _('Connected') : _('Disconnected');
				const stCls = 'qz-status ' + (info.active ? 'ok' : 'idle');
				if (st.textContent !== stText)
					st.textContent = stText;
				if (st.className !== stCls)
					st.className = stCls;
			}
		});

		const connRow = qzRowByLabel(net, /^(Active Connections|活动连接|活动连接数)$/i);
		const onlineRow = qzRowByLabel(net, /^(Online Users|在线用户|在线用户数)$/i);
		const conn = qzProgress(connRow);
		const online = qzCellText(onlineRow);
		setText('[data-qz-net-sub]', [ conn ? conn.used + ' ' + _('Connections') : null,
			online ? _('Online Users') + ': ' + online : null
		].filter(Boolean).join(' · ') || _('WAN upstream connections'));
	},

	renderTabMenu(tree, url, level) {
		const container = document.querySelector('#tabmenu');
		if (!container)
			return E([]);

		const ul = E('ul', { 'class': 'tabs' });
		const children = ui.menu.getChildren(tree);
		let activeNode = null;

		children.forEach(child => {
			const isActive = (L.env.dispatchpath[3 + (level || 0)] == child.name);
			const activeClass = isActive ? ' active' : '';

			ul.appendChild(E('li', { 'class': 'tabmenu-item-%s%s'.format(child.name, activeClass) }, [
				E('a', { 'href': L.url(url, child.name) }, [ _(child.title) ])
			]));

			if (isActive)
				activeNode = child;
		});

		if (ul.children.length == 0)
			return E([]);

		container.appendChild(ul);
		container.style.display = '';

		if (activeNode)
			this.renderTabMenu(activeNode, url + '/' + activeNode.name, (level || 0) + 1);

		return ul;
	},

	renderModeMenu(tree) {
		const ul = document.querySelector('#modemenu');
		if (!ul)
			return;

		const children = ui.menu.getChildren(tree);
		if (children.length < 2)
			return;

		children.forEach((child, index) => {
			const isActive = L.env.requestpath.length
				? child.name === L.env.requestpath[0]
				: index === 0;

			ul.appendChild(E('li', { 'class': isActive ? 'active' : '' }, [
				E('a', { 'href': L.url(child.name) }, [ _(child.title) ])
			]));
		});

		ul.style.display = '';
	}
});
