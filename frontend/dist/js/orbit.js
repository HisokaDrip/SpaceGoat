// Orbit: a zoomable radial map of a folder. The current folder sits in the
// centre; each ring outwards is one level deeper. Ring segments are sized by
// how much space they take. Moving into a folder zooms the camera into its
// segment; going up zooms back out.
import { hashHue, cat } from './cats.js';
import { bytes, pct, esc } from './fmt.js';
import { reduced, ease, showTip, hideTip } from './ui.js';

const TAU = Math.PI * 2;
const RINGS = 5;

function buildLayout(data) {
  const nodes = [];
  const byId = new Map();
  const visit = (n, a0, a1, d, hue, parent) => {
    const node = { id: n.id, n: n.n, s: n.s, k: n.k, c: n.c, cnt: n.cnt, a0, a1, d, hue, parent };
    nodes.push(node);
    if (n.k === 'd' && n.id >= 0) byId.set(n.id, node);
    if (n.ch && n.s > 0) {
      let a = a0;
      const span = a1 - a0;
      for (const ch of n.ch) {
        const w = (span * ch.s) / n.s;
        visit(ch, a, a + w, d + 1, d === 0 ? hashHue(ch.n) : hue, node);
        a += w;
      }
    }
    return node;
  };
  const root = visit(data, 0, TAU, 0, 0, null);
  return { root, nodes, byId, total: data.s };
}

const lerp = (a, b, t) => a + (b - a) * t;
const clamp = (v, lo, hi) => Math.max(lo, Math.min(hi, v));
const ID = { s: 1, o: 0, dy: 0 };

export class Orbit {
  constructor(wrap, opts = {}) {
    this.o = opts;
    this.wrap = wrap;
    this.canvas = document.createElement('canvas');
    this.canvas.setAttribute('role', 'img');
    this.canvas.setAttribute('aria-label', 'Radial chart');
    wrap.appendChild(this.canvas);
    this.ctx = this.canvas.getContext('2d');
    this.mode = opts.mode || 'folder';
    this.layout = null;
    this.old = null; // { layout, map }
    this.anim = null; // { t0, dur, from, to }
    this.bloom = null; // { t0, dur }
    this.hover = null;
    this.hoverAmt = 0;
    this.prevHover = null;
    this.prevAmt = 0;
    this.centerHover = false;
    this.selectedId = null;
    this.selectedName = null;
    this.drawn = [];
    this.raf = 0;
    this.ro = new ResizeObserver(() => this.resize());
    this.ro.observe(wrap);
    this.onMove = (e) => this.pointer(e);
    this.onLeave = () => { this.setHover(null); this.centerHover = false; hideTip(); this.kick(); };
    this.onClick = (e) => this.click(e);
    this.canvas.addEventListener('pointermove', this.onMove);
    this.canvas.addEventListener('pointerleave', this.onLeave);
    this.canvas.addEventListener('click', this.onClick);
    this.resize();
  }

  destroy() {
    cancelAnimationFrame(this.raf);
    this.ro.disconnect();
    hideTip();
    this.canvas.remove();
  }

  resize() {
    const r = this.wrap.getBoundingClientRect();
    const dpr = window.devicePixelRatio || 1;
    this.w = Math.max(10, r.width);
    this.h = Math.max(10, r.height);
    this.canvas.width = Math.round(this.w * dpr);
    this.canvas.height = Math.round(this.h * dpr);
    this.ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    this.cx = this.w / 2;
    this.cy = this.h / 2;
    this.R = Math.max(40, Math.min(this.w, this.h) / 2 - 14);
    this.r0 = this.R * 0.25;
    this.t = (this.R - this.r0) / RINGS;
    this.kick();
  }

  setMode(mode) { this.mode = mode; this.kick(); }

  // Show new data. `how` describes the relation to what is on screen:
  // { into: childId } zooms in, { outOf: oldRootId } zooms out, else bloom.
  show(data, how = {}) {
    const next = buildLayout(data);
    const prev = this.layout;
    this.layout = next;
    this.setHover(null);
    hideTip();
    const now = performance.now();
    if (!prev || reduced()) {
      this.old = null;
      this.anim = null;
      this.bloom = reduced() ? null : { t0: now, dur: 1100 };
      this.kick();
      return;
    }
    if (how.into != null && prev.byId.has(how.into)) {
      const x = prev.byId.get(how.into);
      const span = Math.max(1e-6, x.a1 - x.a0);
      const ma = TAU / span;
      this.old = { layout: prev, map: { s: ma, o: -x.a0 * ma, dy: -x.d } };
      this.anim = { t0: now, dur: 750, from: { s: span / TAU, o: x.a0, dy: -x.d }, to: ID };
      this.bloom = null;
    } else if (how.outOf != null && next.byId.has(how.outOf)) {
      const x = next.byId.get(how.outOf);
      const span = Math.max(1e-6, x.a1 - x.a0);
      const s0 = TAU / span;
      this.old = { layout: prev, map: { s: span / TAU, o: x.a0, dy: x.d } };
      this.anim = { t0: now, dur: 750, from: { s: s0, o: -x.a0 * s0, dy: x.d }, to: ID };
      this.bloom = null;
    } else {
      this.old = { layout: prev, map: { s: 1, o: 0, dy: 0 }, fadeOnly: true };
      this.anim = { t0: now, dur: 500, from: ID, to: ID };
      this.bloom = { t0: now, dur: 1000 };
    }
    this.kick();
  }

  select(id, name) {
    this.selectedId = id;
    this.selectedName = name;
    this.kick();
  }

  setLabel(text) { this.canvas.setAttribute('aria-label', text); }

  setHover(node) {
    if (node === this.hover) return;
    if (this.hover) { this.prevHover = this.hover; this.prevAmt = this.hoverAmt; }
    this.hover = node;
    this.hoverAmt = 0;
    this.canvas.style.cursor = node && node.k === 'd' && node !== this.layout?.root ? 'pointer' : 'default';
    this.o.onHover?.(node);
  }

  // Highlight the segment for a list row the user is pointing at.
  hoverByName(name) {
    if (!this.layout) return;
    const n = name == null ? null : this.layout.nodes.find((x) => x.d === 1 && x.n === name);
    this.setHover(n || null);
    this.kick();
  }

  kick() {
    if (this.raf) return;
    this.raf = requestAnimationFrame((t) => { this.raf = 0; this.frame(t); });
  }

  frame(now) {
    let busy = false;
    let cam = ID;
    let p = 1;
    if (this.anim) {
      p = clamp((now - this.anim.t0) / this.anim.dur, 0, 1);
      const e = ease.inOutCubic(p);
      const f = this.anim.from, to = this.anim.to;
      cam = { s: lerp(f.s, to.s, e), o: lerp(f.o, to.o, e), dy: lerp(f.dy, to.dy, e) };
      if (p < 1) busy = true; else { this.anim = null; this.old = null; }
    }
    let bloom = 1;
    if (this.bloom) {
      bloom = clamp((now - this.bloom.t0) / this.bloom.dur, 0, 1);
      if (bloom < 1) busy = true; else this.bloom = null;
    }
    if (this.hover && this.hoverAmt < 1) { this.hoverAmt = Math.min(1, this.hoverAmt + 0.16); busy = true; }
    if (this.prevHover && this.prevAmt > 0) { this.prevAmt = Math.max(0, this.prevAmt - 0.16); busy = true; if (!this.prevAmt) this.prevHover = null; }

    const c = this.ctx;
    c.clearRect(0, 0, this.w, this.h);
    this.drawBackdrop();
    if (!this.layout) return;
    this.drawn = [];
    if (this.old) {
      const m = this.old.map;
      const eff = { s: cam.s * m.s, o: cam.s * m.o + cam.o, dy: cam.dy - m.dy };
      const fade = this.old.fadeOnly ? 1 - ease.outCubic(p) : 1 - ease.outCubic(clamp(p * 1.6, 0, 1));
      this.drawLayout(this.old.layout, eff, fade, 1, false);
    }
    const alphaNew = this.old ? (this.old.fadeOnly ? ease.outCubic(p) : clamp(p * 2.2, 0, 1)) : 1;
    this.drawLayout(this.layout, cam, alphaNew, bloom, true);
    this.drawCenter(cam, bloom);
    if (busy) this.kick();
  }

  drawBackdrop() {
    const c = this.ctx;
    const g = c.createRadialGradient(this.cx, this.cy, this.r0 * 0.6, this.cx, this.cy, this.R + 10);
    g.addColorStop(0, 'rgba(139,123,255,0.10)');
    g.addColorStop(0.55, 'rgba(34,211,238,0.035)');
    g.addColorStop(1, 'rgba(0,0,0,0)');
    c.fillStyle = g;
    c.beginPath();
    c.arc(this.cx, this.cy, this.R + 10, 0, TAU);
    c.fill();
    c.strokeStyle = 'rgba(255,255,255,0.045)';
    c.lineWidth = 1;
    for (let i = 1; i <= RINGS; i++) {
      c.beginPath();
      c.arc(this.cx, this.cy, this.r0 + i * this.t, 0, TAU);
      c.stroke();
    }
  }

  color(node, D) {
    const lvl = Math.max(0, D - 1);
    if (node.k === 'o') return `rgba(148,163,184,${0.16 + 0.04 * Math.max(0, 3 - lvl)})`;
    if (this.mode === 'type') {
      if (node.k === 'f') return cat(node.c).color;
      return `hsl(245, 14%, ${24 + lvl * 3}%)`;
    }
    const hue = node.hue;
    if (node.k === 'f') return `hsl(${hue}, ${38 - lvl * 4}%, ${50 - lvl * 3}%)`;
    return `hsl(${hue}, ${82 - lvl * 9}%, ${64 - lvl * 6}%)`;
  }

  drawLayout(L, cam, alpha, bloom, interactive) {
    if (alpha <= 0.002) return;
    const c = this.ctx;
    const { cx, cy, r0, t } = this;
    const segs = [];
    for (const n of L.nodes) {
      if (n.d === 0) continue;
      const D = n.d - cam.dy;
      if (D <= 0.02 || D > RINGS + 0.98) continue;
      let A0 = cam.s * n.a0 + cam.o;
      let A1 = cam.s * n.a1 + cam.o;
      if (A1 <= 0 || A0 >= TAU) continue;
      A0 = Math.max(0, A0);
      A1 = Math.min(TAU, A1);
      let a = alpha * clamp(RINGS + 1 - D, 0, 1);
      if (bloom < 1) {
        const q = ease.outCubic(clamp((bloom - (n.d - 1) * 0.08) / 0.68, 0, 1));
        A0 *= q; A1 *= q; a *= Math.sqrt(q);
      }
      if (A1 - A0 < 0.0015 || a <= 0.01) continue;
      let inner = r0 + (D - 1) * t;
      let outer = r0 + D * t;
      if (outer <= r0 + 0.5) continue;
      inner = Math.max(r0 + 1, inner);
      segs.push({ n, A0, A1, inner, outer, a, D });
    }
    // Fill
    for (const s of segs) {
      let pop = 0, light = 0;
      if (interactive && s.n === this.hover) { pop = 5 * ease.outBack(this.hoverAmt); light = this.hoverAmt; }
      else if (interactive && s.n === this.prevHover) { pop = 5 * this.prevAmt; light = this.prevAmt; }
      const sel = interactive && s.D < 1.5 && (this.selectedId != null ? s.n.id === this.selectedId && s.n.k === 'd' : s.n.n === this.selectedName && this.selectedName != null);
      c.globalAlpha = s.a;
      c.fillStyle = this.color(s.n, s.D);
      c.beginPath();
      c.arc(cx, cy, s.outer + pop, s.A0 - Math.PI / 2, s.A1 - Math.PI / 2);
      c.arc(cx, cy, s.inner + pop * 0.4, s.A1 - Math.PI / 2, s.A0 - Math.PI / 2, true);
      c.closePath();
      c.fill();
      if (light > 0) {
        c.globalAlpha = s.a * 0.28 * light;
        c.fillStyle = '#fff';
        c.fill();
      }
      if (sel) {
        c.globalAlpha = s.a;
        c.strokeStyle = 'rgba(255,255,255,0.95)';
        c.lineWidth = 2;
        c.stroke();
      }
      if (interactive) this.drawn.push(s);
    }
    // Cut thin gaps between segments so they read as separate pieces.
    c.globalAlpha = 1;
    c.globalCompositeOperation = 'destination-out';
    c.strokeStyle = 'rgba(0,0,0,1)';
    c.lineWidth = 1.6;
    for (const s of segs) {
      if (s.A1 - s.A0 > 0.004) {
        c.beginPath();
        c.arc(cx, cy, s.outer, s.A0 - Math.PI / 2, s.A1 - Math.PI / 2);
        c.arc(cx, cy, s.inner, s.A1 - Math.PI / 2, s.A0 - Math.PI / 2, true);
        c.closePath();
        c.stroke();
      }
    }
    c.globalCompositeOperation = 'source-over';
    // Labels on wide segments of the first two rings.
    if (interactive && bloom >= 1) {
      c.font = '600 11.5px "Segoe UI Variable Text","Segoe UI",system-ui,sans-serif';
      c.textAlign = 'center';
      c.textBaseline = 'middle';
      for (const s of segs) {
        if (s.D > 2.2 || s.n.k === 'o' || t < 20) continue;
        const rm = (s.inner + s.outer) / 2;
        const arcLen = (s.A1 - s.A0) * rm;
        if (arcLen < 54) continue;
        let label = s.n.n;
        const max = arcLen - 14;
        if (c.measureText(label).width > max) {
          while (label.length > 2 && c.measureText(label + '…').width > max) label = label.slice(0, -1);
          label += '…';
          if (label.length < 4) continue;
        }
        const m = (s.A0 + s.A1) / 2;
        const x = cx + rm * Math.sin(m);
        const y = cy - rm * Math.cos(m);
        c.save();
        c.translate(x, y);
        c.rotate(m > Math.PI / 2 && m < Math.PI * 1.5 ? m + Math.PI : m);
        c.globalAlpha = s.a * 0.92;
        c.fillStyle = this.mode === 'type' && s.n.k === 'd' ? 'rgba(236,238,246,0.85)' : 'rgba(10,11,18,0.88)';
        c.fillText(label, 0, 0.5);
        c.restore();
      }
    }
    c.globalAlpha = 1;
  }

  drawCenter(cam, bloom) {
    const c = this.ctx;
    const L = this.layout;
    const { cx, cy } = this;
    const r = (this.r0 - 7) * (bloom < 1 ? ease.outBack(clamp(bloom * 1.6, 0, 1)) : 1);
    if (r <= 1) return;
    const g = c.createRadialGradient(cx - r * 0.3, cy - r * 0.35, r * 0.1, cx, cy, r);
    g.addColorStop(0, this.centerHover ? '#2a2550' : '#1f1d38');
    g.addColorStop(1, this.centerHover ? '#151426' : '#0f0f1a');
    c.fillStyle = g;
    c.beginPath();
    c.arc(cx, cy, r, 0, TAU);
    c.fill();
    c.lineWidth = 1.5;
    c.strokeStyle = this.centerHover ? 'rgba(196,181,253,0.6)' : 'rgba(255,255,255,0.09)';
    c.stroke();
    if (bloom < 0.5) return;
    c.globalAlpha = clamp((bloom - 0.5) * 2, 0, 1);
    c.textAlign = 'center';
    c.textBaseline = 'middle';
    let name = L.root.n;
    c.font = '600 12px "Segoe UI Variable Text","Segoe UI",system-ui,sans-serif';
    const max = r * 1.6;
    if (c.measureText(name).width > max) {
      while (name.length > 2 && c.measureText(name + '…').width > max) name = name.slice(0, -1);
      name += '…';
    }
    c.fillStyle = 'rgba(180,184,204,0.95)';
    c.fillText(name, cx, cy - r * 0.3);
    c.font = `700 ${Math.round(clamp(r * 0.3, 14, 26))}px "Segoe UI Variable Display","Segoe UI",system-ui,sans-serif`;
    c.fillStyle = '#fff';
    c.fillText(bytes(L.root.s), cx, cy + r * 0.05);
    if (this.o.canGoUp?.()) {
      c.font = '600 11px "Segoe UI Variable Text","Segoe UI",system-ui,sans-serif';
      c.fillStyle = this.centerHover ? '#c4b5fd' : 'rgba(138,143,166,0.95)';
      c.fillText('↑ up one level', cx, cy + r * 0.42);
    }
    c.globalAlpha = 1;
  }

  hit(e) {
    const r = this.canvas.getBoundingClientRect();
    const x = e.clientX - r.left - this.cx;
    const y = e.clientY - r.top - this.cy;
    const dist = Math.hypot(x, y);
    if (dist < this.r0 - 6) return 'center';
    let A = Math.atan2(x, -y);
    if (A < 0) A += TAU;
    for (let i = this.drawn.length - 1; i >= 0; i--) {
      const s = this.drawn[i];
      if (dist >= s.inner && dist <= s.outer + 5 && A >= s.A0 && A <= s.A1) return s.n;
    }
    return null;
  }

  pointer(e) {
    if (!this.layout || this.anim) return;
    const n = this.hit(e);
    const ch = n === 'center';
    if (ch !== this.centerHover) { this.centerHover = ch; this.canvas.style.cursor = ch && this.o.canGoUp?.() ? 'pointer' : 'default'; }
    const node = ch ? null : n;
    this.setHover(node);
    if (ch && this.o.canGoUp?.()) this.canvas.style.cursor = 'pointer';
    if (node) {
      const total = this.layout.root.s;
      const kind = node.k === 'd' ? 'Folder' : node.k === 'o' ? `${node.cnt} small items` : cat(node.c).label;
      const color = this.color(node, node.d);
      showTip(`<b>${esc(node.n)}</b>
        <div class="tt-row"><span><i class="dot" style="background:${color}"></i>${esc(kind)}</span><span>${bytes(node.s)}</span></div>
        <div class="tt-row"><span>of this folder</span><span>${pct(node.s, total)}</span></div>
        ${node.k === 'd' ? '<div class="tt-row" style="color:#a5b4fc"><span>Click to open</span></div>' : ''}`, e.clientX, e.clientY);
    } else {
      hideTip();
    }
    this.kick();
  }

  click(e) {
    if (!this.layout) return;
    const n = this.hit(e);
    if (n === 'center') { this.o.onUp?.(); return; }
    if (!n) return;
    hideTip();
    if (n.k === 'd' && n.id >= 0) this.o.onOpen?.(n.id, n);
    else this.o.onPick?.(n);
  }
}
