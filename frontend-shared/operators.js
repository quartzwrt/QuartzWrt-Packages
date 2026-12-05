/* 运营商元数据：PLMN → 显示名 / 官方 logo 符号（dashboard 与 quartzmodem 共源）。
 * logo 为裁剪后的官方符号，商标权归各运营商；来源与修剪说明见 operators/README.md。
 * 唯一事实源：两 app 一律经 vite alias `@shared` 引用，禁止各自再留副本。 */
import chinaMobileLogo from './operators/china-mobile.svg?raw';
import chinaUnicomLogo from './operators/china-unicom.svg?raw';
import chinaTelecomLogo from './operators/china-telecom.svg?raw';

const PLMN = {
  '46000': { name: '中国移动', logo: chinaMobileLogo },
  '46002': { name: '中国移动', logo: chinaMobileLogo },
  '46004': { name: '中国移动', logo: chinaMobileLogo },
  '46007': { name: '中国移动', logo: chinaMobileLogo },
  '46008': { name: '中国移动', logo: chinaMobileLogo },
  '46001': { name: '中国联通', logo: chinaUnicomLogo },
  '46006': { name: '中国联通', logo: chinaUnicomLogo },
  '46009': { name: '中国联通', logo: chinaUnicomLogo },
  '46003': { name: '中国电信', logo: chinaTelecomLogo },
  '46005': { name: '中国电信', logo: chinaTelecomLogo },
  '46011': { name: '中国电信', logo: chinaTelecomLogo }
};

/* 便捷视图：仅取名称（上行链路摘要等不需要 logo 的场合） */
export const PLMN_NAMES = Object.fromEntries(
  Object.entries(PLMN).map(([k, v]) => [k, v.name])
);

export function operatorMeta(plmn, fallback = '') {
  const key = String(plmn || '').trim();
  const meta = PLMN[key];
  if (meta)
    return { name: meta.name, logo: meta.logo, plmn: key };
  return { name: fallback || key || '—', logo: '', plmn: key };
}

/* 便捷视图：PLMN 查名，非 PLMN/未知值原样透传（上行链路摘要等仅取名字的场合） */
export function operatorName(plmn) {
  return (plmn && PLMN_NAMES[plmn]) || plmn || '';
}
