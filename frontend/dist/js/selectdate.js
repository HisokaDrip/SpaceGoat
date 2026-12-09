// "Select by date": tick every item modified on a chosen day, or everything
// older than a given age. Works on any multi-select VList.
import { contextMenu, announce } from './ui.js';
import { bytes, bytesSpoken, plural } from './fmt.js';

const dayFmt = new Intl.DateTimeFormat(undefined, { weekday: 'short', day: 'numeric', month: 'short', year: 'numeric' });
const daySpoken = new Intl.DateTimeFormat(undefined, { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric' });

const pickable = (it, list) => it.t !== 'g' && it.mod && list.o.canCheck?.(it) !== false;

export function dateGroups(items, list) {
  const m = new Map();
  for (const it of items) {
    if (!pickable(it, list)) continue;
    const d = new Date(it.mod * 1000);
    const key = `${d.getFullYear()}-${d.getMonth()}-${d.getDate()}`;
    let g = m.get(key);
    if (!g) { g = { key, day: new Date(d.getFullYear(), d.getMonth(), d.getDate()), items: [], size: 0 }; m.set(key, g); }
    g.items.push(it);
    g.size += it.size;
  }
  return [...m.values()].sort((a, b) => b.day - a.day);
}

function apply(list, picked, label) {
  const keys = picked.map(list.o.key);
  const all = keys.length && keys.every((k) => list.checked.has(k));
  const next = new Set(list.checked);
  keys.forEach((k) => (all ? next.delete(k) : next.add(k)));
  list.setChecked([...next]);
  const size = picked.reduce((a, it) => a + it.size, 0);
  announce(all
    ? `Unticked ${plural(picked.length, 'item')} from ${label}. ${list.checked.size} still ticked.`
    : `Ticked ${plural(picked.length, 'item')} from ${label}, ${bytesSpoken(size)}. ${list.checked.size} ticked in total. Space unticks one, Delete removes them.`);
}

export function openDateMenu(list, anchor) {
  const items = list.items;
  const groups = dateGroups(items, list);
  const r = anchor.getBoundingClientRect();
  if (!groups.length) {
    contextMenu([{ label: 'Nothing here can be ticked', icon: 'info', disabled: true }], r.left, r.bottom + 6, 'Select by date');
    return;
  }
  const now = Date.now() / 1000;
  const entries = groups.slice(0, 20).map((g) => {
    const allOn = g.items.every((it) => list.checked.has(list.o.key(it)));
    return {
      label: `${allOn ? 'Untick' : 'Tick'} ${dayFmt.format(g.day)} · ${plural(g.items.length, 'item')} · ${bytes(g.size)}`,
      icon: allOn ? 'x' : 'calendar',
      action: () => apply(list, g.items, daySpoken.format(g.day)),
    };
  });
  const ages = [[7, 'a week'], [30, 'a month'], [182, '6 months'], [365, 'a year']]
    .map(([days, label]) => {
      const sel = items.filter((it) => pickable(it, list) && now - it.mod > days * 86400);
      return sel.length ? { label: `Tick everything older than ${label} · ${plural(sel.length, 'item')} · ${bytes(sel.reduce((a, it) => a + it.size, 0))}`, icon: 'clock', action: () => apply(list, sel, `more than ${label} ago`) } : null;
    })
    .filter(Boolean);
  const menu = [...entries];
  if (groups.length > 20) menu.push({ label: `${groups.length - 20} older days not shown, use the “older than” options`, icon: 'info', disabled: true });
  if (ages.length) menu.push('sep', ...ages);
  menu.push('sep',
    { label: 'Tick everything', icon: 'check', action: () => { list.setChecked(items.filter((it) => it.t !== 'g' && list.o.canCheck?.(it) !== false).map(list.o.key)); announce(`${list.checked.size} items ticked`); } },
    { label: 'Clear all ticks', icon: 'x', disabled: !list.checked.size, action: () => { list.setChecked([]); announce('All ticks cleared'); } });
  contextMenu(menu, r.left, r.bottom + 6, 'Select by date');
}
