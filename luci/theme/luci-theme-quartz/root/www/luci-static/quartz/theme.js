'use strict';
/*
 * luci-theme-quartz — 主题运行时交互
 *
 * 职责:
 *   1) 顶栏三态外观切换（跟随系统 / 深色 / 浅色），手动选择存入 localStorage('qz-theme')
 *   2) 自备壁纸探测: /quartz-wallpaper/wallpaper.jpg 存在时启用壁纸层与 scrim
 *   3) 侧边栏开合: 窄屏(≤900px)抽屉式开合(html.qz-nav-open)；桌面(>900px)收起切换
 *      (html.qz-nav-collapsed, 选择存入 localStorage('qz-nav-collapsed'))
 *
 * 注意: 首绘前的外观（data-darkmode / data-qz-mode）与桌面侧边栏收起态由 header
 * 模板中的内联脚本设置，避免闪烁；本文件只接管交互，不做首绘。
 */
(function () {
	var root = document.documentElement;
	var KEY = 'qz-theme';
	var NAV_KEY = 'qz-nav-collapsed';
	var MODES = ['auto', 'dark', 'light'];

	function mq() {
		return window.matchMedia('(prefers-color-scheme: dark)');
	}

	function currentMode() {
		var m = root.getAttribute('data-qz-mode');
		return MODES.indexOf(m) >= 0 ? m : 'auto';
	}

	function applyMode(mode) {
		root.setAttribute('data-qz-mode', mode);
		root.setAttribute('data-darkmode',
			(mode === 'dark' || (mode === 'auto' && mq().matches)) ? 'true' : 'false');

		try {
			if (mode === 'auto')
				localStorage.removeItem(KEY);
			else
				localStorage.setItem(KEY, mode);
		} catch (e) { /* 隐私模式下忽略 */ }

		updateToggle(mode);
	}

	function updateToggle(mode) {
		var btn = document.getElementById('qz-theme-toggle');
		if (!btn)
			return;

		btn.setAttribute('data-mode', mode);
		btn.title = (mode === 'auto') ? 'Appearance: Auto'
			: (mode === 'dark') ? 'Appearance: Dark'
			: 'Appearance: Light';
	}

	function initToggle() {
		var btn = document.getElementById('qz-theme-toggle');
		if (!btn)
			return;

		updateToggle(currentMode());

		btn.addEventListener('click', function () {
			applyMode(MODES[(MODES.indexOf(currentMode()) + 1) % MODES.length]);
		});

		var m = mq();
		var onChange = function () {
			if (currentMode() === 'auto')
				applyMode('auto');
		};

		if (m.addEventListener)
			m.addEventListener('change', onChange);
		else if (m.addListener)
			m.addListener(onChange);
	}

	function syncCollapseButton() {
		var btn = document.getElementById('qz-sidebar-collapse');
		if (!btn)
			return;

		var collapsed = root.classList.contains('qz-nav-collapsed');
		var label = btn.querySelector('span');
		var text = btn.getAttribute(collapsed ? 'data-expand-label' : 'data-collapse-label');

		btn.setAttribute('aria-expanded', collapsed ? 'false' : 'true');
		btn.title = collapsed ? 'Expand sidebar' : 'Collapse sidebar';
		if (label && text)
			label.textContent = text;
	}

	function setCollapsed(on) {
		root.classList.toggle('qz-nav-collapsed', on);

		try {
			if (on)
				localStorage.setItem(NAV_KEY, '1');
			else
				localStorage.removeItem(NAV_KEY);
		} catch (e) { /* 隐私模式下忽略 */ }

		syncCollapseButton();
	}

	/* 侧栏内收起按钮：桌面切换图标窄栏；移动端关闭抽屉 */
	function initSidebarCollapse() {
		var btn = document.getElementById('qz-sidebar-collapse');
		if (!btn)
			return;

		var bp = window.matchMedia('(max-width: 900px)');

		btn.addEventListener('click', function () {
			if (bp.matches)
				root.classList.remove('qz-nav-open');
			else
				setCollapsed(!root.classList.contains('qz-nav-collapsed'));
			syncCollapseButton();
		});

		syncCollapseButton();
	}

	function initNavToggle() {
		var btn = document.getElementById('qz-nav-toggle');
		var bp = window.matchMedia('(max-width: 900px)');

		if (btn)
			btn.addEventListener('click', function () {
				if (bp.matches)
					root.classList.toggle('qz-nav-open');
				else
					setCollapsed(!root.classList.contains('qz-nav-collapsed'));
			});

		/* 跨断点清理互斥状态（桌面收起态 / 窄屏抽屉态） */
		var onBp = function () {
			root.classList.remove(bp.matches ? 'qz-nav-collapsed' : 'qz-nav-open');
		};

		if (bp.addEventListener)
			bp.addEventListener('change', onBp);
		else if (bp.addListener)
			bp.addListener(onBp);

		var veil = document.getElementById('qz-nav-veil');
		if (veil)
			veil.addEventListener('click', function () {
				root.classList.remove('qz-nav-open');
			});

		var nav = document.getElementById('qz-nav');
		if (nav)
			nav.addEventListener('click', function (ev) {
				if (ev.target.closest('a'))
					root.classList.remove('qz-nav-open');
			});
	}

	function detectWallpaper() {
		var img = new Image();
		img.onload = function () {
			root.setAttribute('data-qz-wallpaper', '');
		};
		img.src = '/quartz-wallpaper/wallpaper.jpg';
	}

	/* 侧边栏页面过滤（纯客户端）+ Ctrl/Cmd+K 聚焦 */
	function initNavFilter() {
		var input = document.getElementById('qz-nav-filter');
		if (!input)
			return;

		function apply() {
			var q = input.value.trim().toLowerCase();
			var items = document.querySelectorAll('.qz-nav-item');
			var i;

			for (i = 0; i < items.length; i++) {
				var text = (items[i].textContent || '').trim().toLowerCase();
				items[i].classList.toggle('qz-nav-hidden', q !== '' && text.indexOf(q) < 0);
			}

			var groups = document.querySelectorAll('.qz-nav-group');
			for (i = 0; i < groups.length; i++) {
				var visible = groups[i].querySelectorAll('.qz-nav-item:not(.qz-nav-hidden)').length;
				groups[i].style.display = visible ? '' : 'none';
			}
		}

		input.addEventListener('input', apply);

		document.addEventListener('keydown', function (ev) {
			if ((ev.metaKey || ev.ctrlKey) && (ev.key === 'k' || ev.key === 'K')) {
				ev.preventDefault();
				input.focus();
				input.select();
			}
			else if (ev.key === 'Escape' && document.activeElement === input) {
				input.value = '';
				apply();
				input.blur();
			}
		});
	}

	function init() {
		initToggle();
		initNavToggle();
		initNavFilter();
		initSidebarCollapse();
		detectWallpaper();
	}

	if (document.readyState === 'loading')
		document.addEventListener('DOMContentLoaded', init);
	else
		init();
})();
