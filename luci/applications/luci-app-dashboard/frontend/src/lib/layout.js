/* 条件卡与布局谓词（App 与卡片注册表共用，避免两处漂移） */

export const hasDocker = (p) => !!(p && p.docker && p.docker.available !== false);

export const hasBattery = (p) => !!(p && p.battery && p.battery.available === true);

export const hasCellular = (p) => !!(p && p.cellular && p.cellular.available === true
	&& Array.isArray(p.cellular.modems) && p.cellular.modems.length);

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
