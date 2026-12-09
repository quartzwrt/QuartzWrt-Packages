/* 按 SIM 归属运营商给出 APN 候选与默认值。
 *
 * 优先级：sim.plmn（适配层由 IMSI 推导）→ sim.isp/operator 名称 →
 * sim.isp 里的 PLMN。故意不使用 cell_info 的 MCC/MNC：共享 RAN 下服务
 * 小区 PLMN 可能与 SIM 归属运营商不同（例如联通卡驻留 46011 小区），
 * APN 必须跟随 SIM 而不是服务小区。
 */

const CARRIERS = [
  {
    id: 'mobile',
    name: '中国移动',
    apn: 'cmnet',
    candidates: ['cmnet', 'cmwap'],
    plmns: ['46000', '46002', '46004', '46007', '46008'],
    pattern: /中国移动|China Mobile|\bCMCC\b/i
  },
  {
    id: 'unicom',
    name: '中国联通',
    apn: '3gnet',
    candidates: ['3gnet', '3gwap'],
    plmns: ['46001', '46006', '46009'],
    pattern: /中国联通|China Unicom|\bCUCC\b|CHN-UNICOM/i
  },
  {
    id: 'telecom',
    name: '中国电信',
    apn: 'ctnet',
    candidates: ['ctnet', 'ctwap'],
    plmns: ['46003', '46005', '46011'],
    pattern: /中国电信|China Telecom|CHN-CT/i
  },
  {
    id: 'broadnet',
    name: '中国广电',
    apn: 'cbnet',
    candidates: ['cbnet'],
    plmns: ['46015'],
    pattern: /中国广电|China Broadnet|China Broadcast/i
  }
];

/* FM350 +COPS sometimes returns the operator name as UTF-16BE hex
 * (4E2D56FD8054901A = 中国联通). Decode BMP code points; numeric-only or
 * short values are passed through. Mirrors the adapter/qmodem helpers. */
function decodeHexName(value) {
  const s = String(value || '').trim();
  if (!/^[0-9A-Fa-f]{8,}$/.test(s) || s.length % 4 !== 0 || !/[A-Fa-f]/.test(s))
    return s;
  let out = '';
  for (let i = 0; i < s.length; i += 4)
    out += String.fromCharCode(parseInt(s.slice(i, i + 4), 16));
  return out;
}

export function apnSuggestion(modem) {
  const sim = modem?.sim || {};
  const plmn = String(sim.plmn || '').trim();
  const isp = decodeHexName(sim.isp);
  const operator = decodeHexName(modem?.operator);
  const labels = [isp, operator].filter(Boolean).join(' ');
  const ispDigits = isp.replace(/\D/g, '');

  if (plmn) {
    for (const c of CARRIERS) {
      if (c.plmns.includes(plmn))
        return { ...c };
    }
  }
  if (ispDigits.length >= 5) {
    for (const c of CARRIERS) {
      if (c.plmns.includes(ispDigits.slice(0, 5)))
        return { ...c };
    }
  }
  for (const c of CARRIERS) {
    if (labels && c.pattern.test(labels))
      return { ...c };
  }
  return null;
}
