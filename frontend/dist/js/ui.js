import { icon } from './icons.js';
import { esc } from './fmt.js';

// ---- motion -----------------------------------------------------------------
const mq = window.matchMedia('(prefers-reduced-motion: reduce)');
let userReduce = false;
try { userReduce = localStorage.getItem('sg.reduceMotion') === '1'; } catch { /* storage unavailable */ }

export function reduced() { return userReduce || mq.matches; }
export function setReduced(v) {
  userReduce = v;
  try { localStorage.setItem('sg.reduceMotion', v ? '1' : '0'); } catch { /* ignore */ }
  document.documentElement.classList.toggle('reduce-motion', reduced());
}
document.documentElement.classList.toggle('reduce-motion', reduced());
mq.addEventListener?.('change', () => document.documentElement.classList.toggle('reduce-motion', reduced()));

export const ease = {
  outCubic: (t) => 1 - Math.pow(1 - t, 3),
  outQuint: (t) => 1 - Math.pow(1 - t, 5),
  inOutCubic: (t) => (t < 0.5 ? 4 * t * t * t : 1 - Math.pow(-2 * t + 2, 3) / 2),
  outBack: (t) => { const c1 = 1.70158, c3 = c1 + 1; return 1 + c3 * Math.pow(t - 1, 3) + c1 * Math.pow(t - 1, 2); },
};

// Animate a number from `from` to `to`, calling onUpdate each frame.
export function tween(from, to, ms, onUpdate, easing = ease.outCubic) {
  let raf = 0;
  const p = new Promise((resolve) => {
    if (reduced() || ms <= 0) { onUpdate(to, 1); resolve(); return; }
    const t0 = performance.now();
    const step = (now) => {
      const t = Math.min(1, (now - t0) / ms);
      onUpdate(from + (to - from) * easing(t), t);
      if (t < 1) raf = requestAnimationFrame(step); else resolve();
    };
    raf = requestAnimationFrame(step);
  });
  p.cancel = () => cancelAnimationFrame(raf);
  return p;
}

// Smoothly count an element's text up/down to a new value.
const counters = new WeakMap();
export function countTo(el, value, format, ms = 700) {
  if (!el) return;
  const prev = counters.get(el);
  const from = prev ? prev.value : 0;
  if (prev && prev.anim) prev.anim.cancel();
  const state = { value: from, anim: null };
  counters.set(el, state);
  state.anim = tween(from, value, ms, (v) => { state.value = v; el.textContent = format(v); });
  state.anim.then(() => { state.value = value; });
}

// ---- screen reader announcements -----------------------------------------
let liveTimer = 0;
export function announce(text, assertive = false) {
  const el = document.getElementById(assertive ? 'alert' : 'live');
  if (!el) return;
  el.textContent = '';
  clearTimeout(liveTimer);
  liveTimer = setTimeout(() => { el.textContent = text; }, 60);
}

// ---- toasts ------------------------------------------------------------------
export function toast(message, type = 'info', ms = 4200) {
  const host = document.getElementById('toasts');
  const el = document.createElement('div');
  el.className = `toast ${type}`;
  el.setAttribute('role', type === 'err' ? 'alert' : 'status');
  el.innerHTML = `${icon(type === 'ok' ? 'check' : type === 'err' ? 'warn' : 'info')}<div>${esc(message)}</div>`;
  host.appendChild(el);
  setTimeout(() => {
    el.classList.add('out');
    el.addEventListener('animationend', () => el.remove(), { once: true });
    setTimeout(() => el.remove(), 600);
  }, ms);
}

// ---- dialogs -----------------------------------------------------------------
// Returns a promise resolving to { ok, checked }.
export function confirmDialog({ title, body = '', confirm = 'OK', cancel = 'Cancel', danger = false, iconName, option, alertOnly = false }) {
  return new Promise((resolve) => {
    const d = document.createElement('dialog');
    d.setAttribute('aria-labelledby', 'dlgTitle');
    d.setAttribute('aria-describedby', 'dlgBody');
    d.innerHTML = `
      <div class="dlg">
        <h2 id="dlgTitle"><span class="di ${danger ? '' : 'info'}">${icon(iconName || (danger ? 'trash' : 'info'))}</span>${esc(title)}</h2>
        <div class="body" id="dlgBody">${body}</div>
        ${option ? `<label class="opt"><input type="checkbox" class="check hot" ${option.checked ? 'checked' : ''}> <span>${esc(option.label)}</span></label>` : ''}
        <div class="acts">
          ${alertOnly ? '' : `<button class="btn ghost" data-act="no">${esc(cancel)}</button>`}
          <button class="btn ${danger ? 'danger' : 'primary'}" data-act="yes">${esc(confirm)}</button>
        </div>
      </div>`;
    document.body.appendChild(d);
    let result = { ok: false, checked: !!option?.checked };
    const close = () => {
      const cb = d.querySelector('input[type=checkbox]');
      if (cb) result.checked = cb.checked;
      d.classList.add('closing');
      setTimeout(() => { d.close(); d.remove(); resolve(result); }, reduced() ? 0 : 200);
    };
    d.addEventListener('cancel', (e) => { e.preventDefault(); result.ok = false; close(); });
    d.querySelector('[data-act=yes]').addEventListener('click', () => { result.ok = true; close(); });
    d.querySelector('[data-act=no]')?.addEventListener('click', () => { result.ok = false; close(); });
    d.showModal();
    // Safer default: focus Cancel for destructive actions.
    (danger && !alertOnly ? d.querySelector('[data-act=no]') : d.querySelector('[data-act=yes]')).focus();
  });
}

// ---- context menu -------------------------------------------------------------
// items: [{label, icon, action, danger, disabled}] or 'sep'
export function contextMenu(items, x, y, label = 'Actions') {
  document.querySelectorAll('.menu').forEach((m) => m.remove());
  const prevFocus = document.activeElement;
  const m = document.createElement('div');
  m.className = 'menu';
  m.setAttribute('role', 'menu');
  m.setAttribute('aria-label', label);
  m.innerHTML = items.map((it, i) => it === 'sep' ? '<hr role="separator">' :
    `<button role="menuitem" tabindex="-1" data-i="${i}" class="${it.danger ? 'danger' : ''}" ${it.disabled ? 'disabled aria-disabled="true"' : ''}>${icon(it.icon || 'open')}<span>${esc(it.label)}</span></button>`).join('');
  document.body.appendChild(m);
  const r = m.getBoundingClientRect();
  m.style.left = `${Math.min(x, window.innerWidth - r.width - 10)}px`;
  m.style.top = `${Math.min(y, window.innerHeight - r.height - 10)}px`;
  const buttons = [...m.querySelectorAll('button:not([disabled])')];
  let idx = 0;
  buttons[0]?.focus();
  const done = (restore = true) => {
    m.remove();
    document.removeEventListener('pointerdown', outside, true);
    if (restore) prevFocus?.focus?.();
  };
  const outside = (e) => { if (!m.contains(e.target)) done(false); };
  setTimeout(() => document.addEventListener('pointerdown', outside, true), 0);
  m.addEventListener('keydown', (e) => {
    if (e.key === 'ArrowDown') { idx = (idx + 1) % buttons.length; buttons[idx].focus(); e.preventDefault(); }
    else if (e.key === 'ArrowUp') { idx = (idx - 1 + buttons.length) % buttons.length; buttons[idx].focus(); e.preventDefault(); }
    else if (e.key === 'Home') { idx = 0; buttons[0].focus(); e.preventDefault(); }
    else if (e.key === 'End') { idx = buttons.length - 1; buttons[idx].focus(); e.preventDefault(); }
    else if (e.key === 'Escape' || e.key === 'Tab') { done(); e.preventDefault(); }
  });
  m.addEventListener('click', (e) => {
    const b = e.target.closest('button[data-i]');
    if (!b) return;
    const it = items[Number(b.dataset.i)];
    done();
    it.action?.();
  });
}

// ---- tooltip -------------------------------------------------------------------
const tip = () => document.getElementById('tooltip');
export function showTip(html, x, y) {
  const t = tip();
  t.innerHTML = html;
  t.hidden = false;
  const r = t.getBoundingClientRect();
  let left = x + 16, top = y + 16;
  if (left + r.width > window.innerWidth - 8) left = x - r.width - 16;
  if (top + r.height > window.innerHeight - 8) top = y - r.height - 16;
  t.style.left = `${left}px`;
  t.style.top = `${top}px`;
}
export function hideTip() { tip().hidden = true; }

// ---- confetti ------------------------------------------------------------------
export function confetti(host, n = 60) {
  if (reduced()) return;
  const layer = document.createElement('div');
  layer.className = 'confetti';
  const colors = ['#8b7bff', '#22d3ee', '#a3e635', '#f472b6', '#fbbf24'];
  for (let i = 0; i < n; i++) {
    const c = document.createElement('i');
    c.style.left = `${Math.random() * 100}%`;
    c.style.background = colors[i % colors.length];
    c.style.setProperty('--dx', `${(Math.random() - 0.5) * 220}px`);
    c.style.setProperty('--rot', `${(Math.random() - 0.5) * 900}deg`);
    c.style.animationDelay = `${Math.random() * 400}ms`;
    layer.appendChild(c);
  }
  host.appendChild(layer);
  setTimeout(() => layer.remove(), 2600);
}

// Pointer-following glow on cards.
export function glow(el) {
  el.addEventListener('pointermove', (e) => {
    const r = el.getBoundingClientRect();
    el.style.setProperty('--mx', `${e.clientX - r.left}px`);
    el.style.setProperty('--my', `${e.clientY - r.top}px`);
  });
}

export function h(html) {
  const t = document.createElement('template');
  t.innerHTML = html.trim();
  return t.content.firstElementChild;
}
