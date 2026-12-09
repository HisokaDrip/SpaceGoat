// VList: an accessible, virtualised listbox. Only the rows near the
// viewport exist in the DOM, so folders with thousands of entries stay fast.
// Screen readers hear each row's full label plus "N of M".
import { announce } from './ui.js';

export class VList {
  constructor(host, opts) {
    this.o = Object.assign({ rowHeight: 56, multi: false, checkOnClick: true, label: 'Items', cols: '1fr 120px', overscan: 8,
      key: (it) => it.path || it.name, text: (it) => it.name || '' }, opts);
    this.items = [];
    this.active = -1;
    this.checked = new Set();
    this.rows = new Map();
    this.animate = false;
    this.id = `vl${Math.random().toString(36).slice(2, 8)}`;
    this.typed = '';
    this.typedAt = 0;

    const el = (this.el = document.createElement('div'));
    el.className = 'vlist';
    el.setAttribute('role', 'listbox');
    el.tabIndex = 0;
    el.setAttribute('aria-label', this.o.label);
    if (this.o.multi) el.setAttribute('aria-multiselectable', 'true');
    if (this.o.describedBy) el.setAttribute('aria-describedby', this.o.describedBy);
    el.style.setProperty('--cols', this.o.cols);
    this.spacer = document.createElement('div');
    this.spacer.className = 'spacer';
    this.spacer.setAttribute('role', 'presentation');
    el.appendChild(this.spacer);
    host.appendChild(el);

    this.onScroll = () => this.paint();
    el.addEventListener('scroll', this.onScroll, { passive: true });
    el.addEventListener('keydown', (e) => this.key(e));
    el.addEventListener('click', (e) => this.clickRow(e));
    // Double-click is detected by hand: rows are re-rendered when they become
    // active, which can swallow the browser's own dblclick event.
    this.lastClick = { i: -1, t: 0 };
    el.addEventListener('contextmenu', (e) => {
      const i = this.rowIndex(e);
      if (i < 0) return;
      e.preventDefault();
      this.setActive(i, { scroll: false });
      this.o.onContext?.(this.items[i], e.clientX, e.clientY);
    });
    el.addEventListener('pointerover', (e) => {
      const i = this.rowIndex(e);
      if (i !== this.hoverIdx) { this.hoverIdx = i; this.o.onHover?.(i >= 0 ? this.items[i] : null); }
    });
    el.addEventListener('pointerleave', () => { this.hoverIdx = -1; this.o.onHover?.(null); });
    el.addEventListener('focus', () => {
      if (this.active < 0 && this.items.length) this.setActive(0);
    });
    this.ro = new ResizeObserver(() => this.paint());
    this.ro.observe(el);
  }

  destroy() { this.ro.disconnect(); this.el.remove(); }
  focus() { this.el.focus({ preventScroll: true }); }
  get activeItem() { return this.items[this.active] || null; }
  get rh() { return this.o.rowHeight; }

  setItems(items, { animate = true, keepKey = null, resetScroll = true } = {}) {
    this.items = items;
    const keys = new Set(items.map(this.o.key));
    for (const k of [...this.checked]) if (!keys.has(k)) this.checked.delete(k);
    this.spacer.style.height = `${items.length * this.rh}px`;
    this.rows.forEach((r) => r.remove());
    this.rows.clear();
    let idx = items.length ? 0 : -1;
    if (keepKey != null) {
      const k = items.findIndex((it) => this.o.key(it) === keepKey);
      if (k >= 0) idx = k;
    }
    this.active = idx;
    this.animate = animate;
    if (resetScroll) this.el.scrollTop = 0;
    if (idx >= 0) this.ensureVisible(idx);
    this.paint();
    this.animate = false;
    this.syncActive();
    if (idx >= 0) this.o.onActive?.(this.items[idx], idx);
  }

  range() {
    const st = this.el.scrollTop;
    const h = this.el.clientHeight || 600;
    const first = Math.max(0, Math.floor(st / this.rh) - this.o.overscan);
    const last = Math.min(this.items.length - 1, Math.ceil((st + h) / this.rh) + this.o.overscan);
    return [first, last];
  }

  paint() {
    const [first, last] = this.range();
    for (const [i, row] of this.rows) {
      if ((i < first || i > last) && i !== this.active) { row.remove(); this.rows.delete(i); }
    }
    const viewFirst = Math.floor(this.el.scrollTop / this.rh);
    for (let i = first; i <= last; i++) {
      if (!this.rows.has(i)) {
        const row = this.makeRow(i, i - viewFirst);
        this.spacer.appendChild(row);
        this.rows.set(i, row);
      }
    }
    if (this.active >= 0 && !this.rows.has(this.active) && this.items[this.active]) {
      const row = this.makeRow(this.active, 0);
      this.spacer.appendChild(row);
      this.rows.set(this.active, row);
    }
  }

  isChecked(it) { return this.checked.has(this.o.key(it)); }

  makeRow(i, vi) {
    const it = this.items[i];
    const row = document.createElement('div');
    const checked = this.o.multi && this.isChecked(it);
    row.className = `vrow${i === this.active ? ' active' : ''}${checked ? ' checked' : ''}${this.animate && vi >= 0 && vi < 26 ? ' enter' : ''}`;
    row.id = `${this.id}-${i}`;
    row.setAttribute('role', 'option');
    row.setAttribute('aria-selected', String(this.o.multi ? checked : i === this.active));
    row.setAttribute('aria-setsize', String(this.items.length));
    row.setAttribute('aria-posinset', String(i + 1));
    row.setAttribute('aria-label', this.o.aria(it, i));
    row.dataset.i = i;
    row.style.height = `${this.rh}px`;
    row.style.setProperty('--y', `${i * this.rh}px`);
    row.style.setProperty('--i', String(Math.max(0, vi)));
    row.innerHTML = this.o.render(it, i, this);
    const tip = this.o.title?.(it);
    if (tip) row.title = tip;
    return row;
  }

  refresh(i) {
    const old = this.rows.get(i);
    if (!old) return;
    const row = this.makeRow(i, -1);
    old.replaceWith(row);
    this.rows.set(i, row);
  }

  refreshAll() {
    for (const i of [...this.rows.keys()]) this.refresh(i);
    this.syncActive();
  }

  syncActive() {
    if (this.active >= 0 && this.rows.has(this.active)) this.el.setAttribute('aria-activedescendant', `${this.id}-${this.active}`);
    else this.el.removeAttribute('aria-activedescendant');
  }

  ensureVisible(i) {
    const top = i * this.rh;
    const st = this.el.scrollTop;
    const h = this.el.clientHeight || 600;
    if (top < st) this.el.scrollTop = Math.max(0, top - 6);
    else if (top + this.rh > st + h) this.el.scrollTop = top + this.rh - h + 6;
  }

  setActive(i, { scroll = true } = {}) {
    const n = this.items.length;
    if (!n) return;
    i = Math.max(0, Math.min(n - 1, i));
    const prev = this.active;
    this.active = i;
    if (scroll) this.ensureVisible(i);
    this.paint();
    if (prev !== i) this.markActive(prev, false);
    this.markActive(i, true);
    this.syncActive();
    if (prev !== i) this.o.onActive?.(this.items[i], i);
  }

  // Update a row's active state in place, without rebuilding it.
  markActive(i, on) {
    const row = this.rows.get(i);
    if (!row) return;
    row.classList.toggle('active', on);
    if (!this.o.multi) row.setAttribute('aria-selected', String(on));
  }

  toggle(i) {
    const it = this.items[i];
    if (!it || this.o.canCheck?.(it) === false) return;
    const k = this.o.key(it);
    if (this.checked.has(k)) this.checked.delete(k); else this.checked.add(k);
    this.refresh(i);
    this.syncActive();
    announce(`${this.o.text(it)} ${this.checked.has(k) ? 'ticked' : 'unticked'}. ${this.checked.size} ticked.`);
    this.o.onCheck?.(this.checked);
  }

  setChecked(keys) {
    this.checked = new Set(keys);
    this.refreshAll();
    this.o.onCheck?.(this.checked);
  }

  selection() {
    if (this.o.multi && this.checked.size) return this.items.filter((it) => this.checked.has(this.o.key(it)));
    return this.activeItem ? [this.activeItem] : [];
  }

  rowIndex(e) {
    const row = e.target.closest?.('.vrow');
    return row ? Number(row.dataset.i) : -1;
  }

  clickRow(e) {
    const i = this.rowIndex(e);
    if (i < 0) return;
    const now = performance.now();
    const isDouble = this.lastClick.i === i && now - this.lastClick.t < 450;
    const onBox = !!e.target.closest('.chk');
    const wantsToggle = this.o.multi && (onBox || this.o.checkOnClick || e.ctrlKey);
    this.focus();
    this.setActive(i, { scroll: false });
    if (isDouble && !onBox) {
      // If the first click ticked the row, undo that, then open.
      if (this.lastClick.toggled) this.toggle(i);
      this.lastClick = { i: -1, t: 0, toggled: false };
      const it = this.items[i];
      if (it) (this.o.onDouble || this.o.onOpen)?.(it, i);
      return;
    }
    this.lastClick = { i, t: now, toggled: wantsToggle };
    if (wantsToggle) this.toggle(i);
  }

  key(e) {
    const n = this.items.length;
    if (!n) return;
    const page = Math.max(1, Math.floor(this.el.clientHeight / this.rh) - 1);
    const it = this.activeItem;
    let handled = true;
    switch (e.key) {
      case 'ArrowDown': this.setActive(this.active + 1); break;
      case 'ArrowUp': this.setActive(this.active - 1); break;
      case 'Home': this.setActive(0); break;
      case 'End': this.setActive(n - 1); break;
      case 'PageDown': this.setActive(this.active + page); break;
      case 'PageUp': this.setActive(this.active - page); break;
      case 'Enter': if (it) this.o.onOpen?.(it, this.active); break;
      case 'ArrowRight': if (it && this.o.onRight) this.o.onRight(it); else handled = false; break;
      case 'ArrowLeft':
      case 'Backspace': if (this.o.onBack) this.o.onBack(); else handled = false; break;
      case 'Delete': this.o.onDelete?.(this.selection(), e.shiftKey); break;
      case ' ': if (this.o.multi) this.toggle(this.active); else if (it) this.o.onSpace?.(it); break;
      case 'ContextMenu': this.openContext(); break;
      case 'F10': if (e.shiftKey) this.openContext(); else handled = false; break;
      default:
        if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'a' && this.o.multi) {
          this.setChecked(this.items.filter((x) => this.o.canCheck?.(x) !== false).map(this.o.key));
          announce(`${this.checked.size} items ticked`);
        } else if (e.key.length === 1 && !e.ctrlKey && !e.altKey && !e.metaKey) {
          this.typeahead(e.key);
        } else handled = false;
    }
    if (handled) { e.preventDefault(); e.stopPropagation(); }
  }

  openContext() {
    const row = this.rows.get(this.active);
    if (!row || !this.activeItem) return;
    const r = row.getBoundingClientRect();
    this.o.onContext?.(this.activeItem, r.left + 40, r.top + r.height - 4);
  }

  typeahead(ch) {
    const now = performance.now();
    this.typed = now - this.typedAt > 800 ? ch.toLowerCase() : this.typed + ch.toLowerCase();
    this.typedAt = now;
    const n = this.items.length;
    const start = this.typed.length > 1 ? this.active : this.active + 1;
    for (let k = 0; k < n; k++) {
      const i = (start + k) % n;
      if (this.o.text(this.items[i]).toLowerCase().startsWith(this.typed)) { this.setActive(i); return; }
    }
  }
}
