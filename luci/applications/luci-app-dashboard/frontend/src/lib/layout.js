/* 条件卡与布局谓词（App 与卡片注册表共用，避免两处漂移） */

export const hasDocker = (p) => !!(p && p.docker && p.docker.available !== false);

export const hasBattery = (p) => !!(p && p.battery && p.battery.available === true);

export const hasCellular = (p) => !!(p && p.cellular && p.cellular.available === true
	&& Array.isArray(p.cellular.modems) && p.cellular.modems.length);

/* 默认路由是否由蜂窝模组数据面承载。daemon 已按 qmodem network 选项判定
 * （FM350 走 eth2，不是 wwan*）；旧 daemon 无 cellular 字段时回退前缀判断。 */
export function wanIsCellular(wan) {
	if (!wan)
		return false;
	if (typeof wan.cellular === 'boolean')
		return wan.cellular;
	return !!(wan.ifname && String(wan.ifname).startsWith('wwan'));
}

/* 服务卡：services 开放映射有任一键，或 Docker 卡可用（Docker 行是服务卡的快捷入口）。
 * 只有 quartz-daemon 时服务卡整卡隐藏，采集状态留在页脚。 */
export const hasServices = (p) => !!(p && ((p.services && Object.keys(p.services).length)
	|| hasDocker(p)));

/* 同行配对：缺卡时剩下的卡整行，避免半行留白 */
export function cardSpan(card, p) {
	let span = card.span;
	if (card.id === 'devices' && (!hasServices(p) || !hasDocker(p)))
		span = 12;
	if (card.id === 'services' && !hasDocker(p))
		span = 12;
	if (card.id === 'docker' && !hasBattery(p))
		span = 12;
	if (card.id === 'battery' && !hasDocker(p))
		span = 12;
	return span;
}

/* 该 bandix.top 行是否为路由器自身（上游设备表把 conn=router 的本机也计入，
 * 契约 §3.7 的 devices/online 也因此比 clients 多 1）。
 * daemon 未转发 conn 字段，这里用「LuCI 访问地址 = 设备 IP」或「主机名首段」识别；
 * 识别不到时按普通客户端展示（不误删）。 */
export function isSelfDevice(it, p) {
	if (!it)
		return false;
	const ip = it.ip || '';
	const loc = (typeof window !== 'undefined' && window.location) ? window.location.hostname : '';
	if (ip && loc && ip === loc)
		return true;
	const hn = String((p && p.host && p.host.hostname) || '').toLowerCase();
	const h = String(it.host || '').toLowerCase();
	if (!hn || !h)
		return false;
	return h === hn || h.split('.')[0] === hn;
}

/* 客户端口径的 bandix 活跃数：在线总数 − 路由器自身（仅当自身行在 top 里可见时）。 */
export function bandixActiveCount(p) {
	const b = p && p.bandix;
	if (!b || b.available !== true)
		return null;
	const n = Number(b.online) || 0;
	const top = Array.isArray(b.top) ? b.top : [];
	return top.some((it) => isSelfDevice(it, p)) ? Math.max(0, n - 1) : n;
}
