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
