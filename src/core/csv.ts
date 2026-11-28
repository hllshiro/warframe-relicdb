/** CSV 导出：带 BOM，Excel 打开中文不乱码 */

/** 转义一个单元格 */
export function csvEscape(value: unknown): string {
  const s = value == null ? '' : String(value);
  return /[",\r\n]/.test(s) ? `"${s.replace(/"/g, '""')}"` : s;
}

/** 触发浏览器下载 */
export function downloadCSV(filename: string, header: string[], rows: unknown[][]): void {
  const lines = [header, ...rows].map((row) => row.map(csvEscape).join(','));
  const blob = new Blob(['\ufeff' + lines.join('\r\n')], { type: 'text/csv;charset=utf-8' });
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = filename;
  document.body.appendChild(a);
  a.click();
  a.remove();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}
