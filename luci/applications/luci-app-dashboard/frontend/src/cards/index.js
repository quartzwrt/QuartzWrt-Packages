/*
 * 卡片注册表（DESIGN.md §5.3）——新增卡 = 加一个模块 + 这里加一行
 * 字段：id（锚点/基线）/ title（msgid）/ span（12 列宽屏占位）
 *      link + linkLabel（深链，壳层做存在性判定）/ linkVisible(payload)（可选）
 *      visible(payload)（可选，false 则整卡不渲染）
 * 硬规则：卡片不得自行取数；需要新数据先扩契约（§6.2）
 */
import UplinkCard from '../components/cards/UplinkCard.vue';
import SystemCard from '../components/cards/SystemCard.vue';
import QModemCard from '../components/cards/QModemCard.vue';
import FanCard from '../components/cards/FanCard.vue';
import DevicesCard from '../components/cards/DevicesCard.vue';
import ServicesCard from '../components/cards/ServicesCard.vue';
import DockerCard from '../components/cards/DockerCard.vue';
import BatteryCard from '../components/cards/BatteryCard.vue';
import { hasServices } from '../lib/layout.js';

export default [
	{
		id: 'uplink', title: 'Uplink path', span: 8, component: UplinkCard,
		link: 'admin/status/realtime', linkLabel: 'Realtime traffic'
	},
	{
		id: 'system', title: 'System', span: 4, component: SystemCard,
		link: 'admin/status/overview', linkLabel: 'System overview'
	},
	{
		id: 'cellular', title: 'Cellular', span: 12, component: QModemCard,
		link: 'admin/modem/qmodem', linkLabel: 'QuartzModem',
		/* 契约 §3.9：available!==true / 无模组 → 整卡隐藏 */
		visible: (p) => !!(p.cellular && p.cellular.available === true
			&& Array.isArray(p.cellular.modems) && p.cellular.modems.length)
	},
	{
		id: 'fan', title: 'Thermal & fan', span: 12, component: FanCard,
		link: 'admin/services/fancontrol', linkLabel: 'Fan Control',
		/* 契约 §3.11：fan 节仅在 fancontrol 已安装时存在（available=true） */
		visible: (p) => !!(p.fan && p.fan.available === true)
	},
	{
		id: 'devices', title: 'Devices & traffic', span: 8, component: DevicesCard,
		link: 'admin/network/bandix', linkLabel: 'Bandix',
		/* Bandix 不可用时不显示入口（页面不存在/未启用都不产生死链） */
		linkVisible: (p) => !!(p.bandix && p.bandix.available === true)
	},
	{
		id: 'services', title: 'Services & cores', span: 4, component: ServicesCard,
		/* 服务开放映射为空且无 Docker 时不渲染；daemon 状态在页脚 */
		visible: (p) => hasServices(p)
	},
	{
		id: 'docker', title: 'Docker', span: 8, component: DockerCard,
		link: 'admin/services/dockerman/containers', linkLabel: 'Containers',
		visible: (p) => !(p.docker && p.docker.available === false)
	},
	{
		id: 'battery', title: 'Battery', span: 4, component: BatteryCard,
		visible: (p) => !!(p.battery && p.battery.available === true)
	}
];
