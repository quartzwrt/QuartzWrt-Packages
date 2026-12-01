/* Operator metadata: PLMN → display name / official logo symbol.
 * Logos are the same trimmed symbols used by luci-app-dashboard; trademarks
 * belong to the respective operators. See assets/operators/README.md. */
import chinaMobileLogo from '../assets/operators/china-mobile.svg?raw';
import chinaUnicomLogo from '../assets/operators/china-unicom.svg?raw';
import chinaTelecomLogo from '../assets/operators/china-telecom.svg?raw';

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

export function operatorMeta(plmn, fallback = '') {
  const key = String(plmn || '').trim();
  const meta = PLMN[key];
  if (meta)
    return { name: meta.name, logo: meta.logo, plmn: key };
  return { name: fallback || key || '—', logo: '', plmn: key };
}
