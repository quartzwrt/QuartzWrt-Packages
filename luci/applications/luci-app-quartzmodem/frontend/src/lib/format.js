export function qualityOf(rsrp) {
  if (rsrp == null || !Number.isFinite(Number(rsrp)))
    return { key: 'err', text: '无信号', bars: 0 };
  const v = Number(rsrp);
  if (v >= -80) return { key: 'ok', text: '优秀', bars: 5 };
  if (v >= -90) return { key: 'ok', text: '良好', bars: 4 };
  if (v >= -100) return { key: 'warn', text: '一般', bars: 3 };
  if (v >= -110) return { key: 'warn', text: '较弱', bars: 2 };
  return { key: 'err', text: '差', bars: 1 };
}

export function fmt(value, digits = 1) {
  if (value == null || value === '' || !Number.isFinite(Number(value)))
    return '—';
  const n = Number(value);
  return n.toFixed(digits).replace(/\.0$/, '');
}

export function fmtRate(bps) {
  const bytes = Number(bps);
  if (!Number.isFinite(bytes) || bytes <= 0)
    return '—';
  const bits = bytes * 8;
  if (bits < 1e6)
    return `${fmt(bits / 1e3, bits < 1e4 ? 1 : 0)} Kbps`;
  const mbps = bits / 1e6;
  return `${fmt(mbps, mbps >= 100 ? 0 : 1)} Mbps`;
}

export function fmtBytes(value) {
  if (value == null || !Number.isFinite(Number(value)) || Number(value) <= 0)
    return { value: '—', unit: '' };
  const n = Number(value);
  if (n >= 1024 ** 4) return { value: fmt(n / 1024 ** 4, 2), unit: 'TB' };
  if (n >= 1024 ** 3) return { value: fmt(n / 1024 ** 3, 1), unit: 'GB' };
  if (n >= 1024 ** 2) return { value: fmt(n / 1024 ** 2, 1), unit: 'MB' };
  return { value: fmt(n / 1024, 1), unit: 'KB' };
}

export function shortBand(value) {
  return String(value || '—').replace(/^(NR|LTE|UMTS|WCDMA)\s+/i, '');
}

export function firstBand(modem) {
  const cell = modem?.serving_cells?.[0];
  return shortBand(cell?.band || modem?.cell_info?.band || '—');
}

export function firstChannel(modem) {
  const cell = modem?.serving_cells?.[0];
  return cell?.channel || modem?.cell_info?.arfcn || '—';
}

export function firstPCI(modem) {
  const cell = modem?.serving_cells?.[0];
  return cell?.pci || modem?.cell_info?.pci || '—';
}

export function bandwidth(modem, direction = 'dl') {
  const cell = modem?.serving_cells?.[0];
  const fromCell = direction === 'dl' ? cell?.dl_bandwidth : cell?.ul_bandwidth;
  const fromInfo = direction === 'dl' ? modem?.cell_info?.dl_bandwidth : modem?.cell_info?.ul_bandwidth;
  const v = fromCell || fromInfo;
  return v ? `${v} MHz` : '—';
}

export function networkLabel(modem) {
  return modem?.network_mode || modem?.network_type || '—';
}

export function operatorLabel(modem) {
  return modem?.operator || modem?.sim?.isp || '—';
}

export function ageOf(updated, now = Date.now()) {
  if (!updated)
    return null;
  return Math.max(0, Math.round(now / 1000 - Number(updated)));
}

export function ageText(age) {
  if (age == null)
    return '尚未更新';
  if (age <= 1)
    return '刚刚更新';
  return `更新于 ${age}s 前`;
}

export function ageClass(age) {
  if (age == null) return '';
  if (age > 60) return 'qzm-updated-err';
  if (age > 30) return 'qzm-updated-warn';
  return '';
}

export function mask(value, head = 3, tail = 4) {
  if (!value)
    return '—';
  const s = String(value);
  if (s.length <= head + tail)
    return s;
  return s.slice(0, head) + '•'.repeat(Math.max(4, s.length - head - tail)) + s.slice(-tail);
}

export function simStatusText(status) {
  const s = String(status || '').toLowerCase();
  if (!s || s === '—') return '—';
  if (s.includes('ready')) return '就绪';
  if (s.includes('absent') || s.includes('missing')) return '未插入';
  if (s.includes('pin')) return '需要 PIN';
  if (s.includes('block')) return '已锁卡';
  return String(status);
}

export function sparkMeta(series) {
  const values = Array.isArray(series) ? series.filter(v => Number.isFinite(Number(v))) : [];
  if (!values.length)
    return '采集中 0/60';
  return values.length < 60 ? `采集中 ${values.length}/60` : '60/60';
}
