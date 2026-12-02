/* 运营商 PLMN → 名称（与 QModemCard 的 logo 映射同源；仅取名称给上行链路摘要用） */

export const PLMN_NAMES = {
	'46000': '中国移动', '46002': '中国移动', '46004': '中国移动',
	'46007': '中国移动', '46008': '中国移动',
	'46001': '中国联通', '46006': '中国联通', '46009': '中国联通',
	'46003': '中国电信', '46005': '中国电信', '46011': '中国电信'
};

export function operatorName(plmn) {
	return (plmn && PLMN_NAMES[plmn]) || plmn || '';
}
