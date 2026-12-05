/* 格式化原子（dashboard 与 quartzmodem 共源）。
 * 单位口径约定：daemon 契约的 `net.wan.rx_bps`、`cellular.*.rate` 均为 **Byte/s**——
 * fmtRate 入参按 Byte/s 命名（旧代码里的参数名 bps 曾引起误读，此处正名）。
 * 展示语义的薄包装（'—' 兜底、i18n、app 专属字段）留在各 app 的 lib/format.js。 */
/* 通用数值格式化：非法/缺失 → '—'；定长小数并去掉末尾 .0 */
export function fmtNum(value, digits = 1) {
  if (value == null || value === '' || !Number.isFinite(Number(value)))
    return '—';
  const n = Number(value);
  return n.toFixed(digits).replace(/\.0$/, '');
}

/* 速率：Byte/s → Kbps/Mbps。<1 Mbps 显示 0.0 Mbps 会误导，Kbps 更诚实
 * （<10 Kbps 保留 1 位小数；≥100 Mbps 取整）。0/非法值返回 '0 Kbps'，
 * 需要 '—' 语义的场合由 app 侧包装。 */
export function fmtRate(bytesPerSec) {
  const bytes = Number(bytesPerSec) || 0;
  const bits = bytes * 8;
  if (bits < 1e6)
    return `${fmtNum(bits / 1e3, bits < 1e4 ? 1 : 0)} Kbps`;
  const mbps = bits / 1e6;
  return `${fmtNum(mbps, mbps >= 100 ? 0 : 1)} Mbps`;
}

/* 字节量（字符串形态，dashboard 口径 + TB 档）：整数落整档，小数两位/一位 */
export function fmtBytes(n) {
  if (n == null) return '—';
  const v = Number(n);
  if (!Number.isFinite(v)) return '—';
  if (v >= 1073741824000) return fmtNum(v / 1073741824000, v % 1073741824000 ? 2 : 0) + ' TB';
  if (v >= 1073741824) return fmtNum(v / 1073741824, v % 1073741824 ? 2 : 0) + ' GB';
  if (v >= 1048576) return fmtNum(v / 1048576, v % 1048576 ? 1 : 0) + ' MB';
  if (v >= 1024) return Math.round(v / 1024) + ' KB';
  return v + ' B';
}

/* 字节量（拆分形态，quartzmodem 口径）：{ value, unit }，供分色/大号排版用 */
export function bytesParts(n) {
  if (n == null || !Number.isFinite(Number(n)) || Number(n) <= 0)
    return { value: '—', unit: '' };
  const v = Number(n);
  if (v >= 1024 ** 4) return { value: fmtNum(v / 1024 ** 4, 2), unit: 'TB' };
  if (v >= 1024 ** 3) return { value: fmtNum(v / 1024 ** 3, 1), unit: 'GB' };
  if (v >= 1024 ** 2) return { value: fmtNum(v / 1024 ** 2, 1), unit: 'MB' };
  return { value: fmtNum(v / 1024, 1), unit: 'KB' };
}
