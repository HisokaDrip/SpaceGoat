// Formatting helpers. Visual text uses short units ("GB"); text meant for
// screen readers uses spoken units ("gigabytes").
const UNITS = ['B', 'KB', 'MB', 'GB', 'TB', 'PB'];
const SPOKEN = ['bytes', 'kilobytes', 'megabytes', 'gigabytes', 'terabytes', 'petabytes'];

function split(n) {
  n = Math.max(0, Number(n) || 0);
  let i = 0;
  while (n >= 1024 && i < UNITS.length - 1) { n /= 1024; i++; }
  return [n, i];
}

export function bytes(n) {
  const [v, i] = split(n);
  if (i === 0) return `${Math.round(v)} B`;
  const d = v < 10 ? 2 : v < 100 ? 1 : 0;
  return `${v.toFixed(d)} ${UNITS[i]}`;
}

export function bytesParts(n) {
  const [v, i] = split(n);
  if (i === 0) return [String(Math.round(v)), 'B'];
  const d = v < 10 ? 2 : v < 100 ? 1 : 0;
  return [v.toFixed(d), UNITS[i]];
}

export function bytesSpoken(n) {
  const [v, i] = split(n);
  if (i === 0) return `${Math.round(v)} bytes`;
  const d = v < 10 ? 1 : 0;
  return `${Number(v.toFixed(d))} ${SPOKEN[i]}`;
}

const nf = new Intl.NumberFormat();
export const num = (n) => nf.format(Math.round(Number(n) || 0));
export const plural = (n, one, many = `${one}s`) => `${num(n)} ${Math.round(n) === 1 ? one : many}`;

export function pct(part, whole) {
  if (!whole || part <= 0) return '0%';
  const p = (part / whole) * 100;
  if (p < 0.1) return '<0.1%';
  if (p < 10) return `${p.toFixed(1)}%`;
  return `${Math.round(p)}%`;
}

export function pctSpoken(part, whole) {
  if (!whole || part <= 0) return '0 percent';
  const p = (part / whole) * 100;
  if (p < 1) return 'less than 1 percent';
  return `${Math.round(p)} percent`;
}

const df = new Intl.DateTimeFormat(undefined, { day: 'numeric', month: 'short', year: 'numeric' });
const dfLong = new Intl.DateTimeFormat(undefined, { day: 'numeric', month: 'long', year: 'numeric' });
export function date(unix) {
  if (!unix) return '—';
  return df.format(new Date(unix * 1000));
}
export function dateSpoken(unix) {
  if (!unix) return 'unknown date';
  return dfLong.format(new Date(unix * 1000));
}

export function ago(unix) {
  if (!unix) return '—';
  const s = Date.now() / 1000 - unix;
  if (s < 90) return 'just now';
  if (s < 3600) return `${Math.round(s / 60)} min ago`;
  if (s < 86400) return `${Math.round(s / 3600)} h ago`;
  if (s < 86400 * 45) return `${Math.round(s / 86400)} days ago`;
  if (s < 86400 * 365) return `${Math.round(s / 86400 / 30)} months ago`;
  return `${(s / 86400 / 365).toFixed(1)} years ago`;
}

export function duration(ms) {
  if (ms < 1000) return `${ms} ms`;
  const s = ms / 1000;
  if (s < 60) return `${s.toFixed(1)} s`;
  return `${Math.floor(s / 60)} min ${Math.round(s % 60)} s`;
}

export function esc(s) {
  return String(s ?? '').replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
}

export function parentOf(path) {
  const i = Math.max(path.lastIndexOf('\\'), path.lastIndexOf('/'));
  return i > 0 ? path.slice(0, i) : path;
}

// Keep the end of a long path, which is the part that tells you most.
export function shortPath(p, max = 80) {
  p = String(p || '');
  if (p.length <= max) return p;
  const sep = p.includes('\\') ? '\\' : '/';
  const parts = p.split(sep);
  const head = parts[0] + sep;
  let tail = '';
  for (let i = parts.length - 1; i > 0; i--) {
    const next = sep + parts[i] + tail;
    if (head.length + 1 + next.length > max) break;
    tail = next;
  }
  return tail ? `${head}…${tail}` : `…${p.slice(-max + 1)}`;
}
