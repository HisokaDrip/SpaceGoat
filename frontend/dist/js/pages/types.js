import { api, errText } from '../api.js';
import { state, go } from '../state.js';
import { icon } from '../icons.js';
import { bytes, bytesSpoken, num, pct, pctSpoken, esc } from '../fmt.js';
import { cat } from '../cats.js';
import { toast, countTo, reduced } from '../ui.js';

export async function mount(view) {
  if (!state.summary) {
    view.innerHTML = `<div class="empty">${icon('shapes')}<h1>Scan something first</h1><p>See which kinds of files take the most space.</p><button class="btn primary" id="goHome">Choose a drive</button></div>`;
    view.querySelector('#goHome').addEventListener('click', () => go('home'));
    return;
  }
  let ts;
  try { ts = await api.GetFileTypes(); } catch (e) { toast(errText(e), 'err'); return; }
  const cats = ts.cats.filter((c) => c.size > 0);
  const total = ts.total || 1;
  const R = 100;
  const C = 2 * Math.PI * R;
  let acc = 0;
  const arcs = cats.map((c, i) => {
    const len = (c.size / total) * C;
    const gap = len > 6 ? 3 : 0;
    const a = `<circle cx="130" cy="130" r="${R}" fill="none" stroke="${cat(c.cat).color}" stroke-width="24"
      stroke-dasharray="0 ${C}" data-len="${Math.max(0, len - gap)}" data-off="${-acc}" style="transition: stroke-dasharray 1.1s var(--ease) ${i * 70}ms, stroke-width .3s var(--spring)"
      data-cat="${c.cat}"><title>${esc(cat(c.cat).label)}: ${bytes(c.size)}</title></circle>`;
    acc += len;
    return a;
  }).join('');

  view.innerHTML = `
    <header class="page-head">
      <div><p class="eyebrow">File types</p><h1>What kind of stuff is it?</h1>
      <p>Everything in <b>${esc(state.summary.root)}</b>, grouped by kind. Pick a kind to see its biggest files.</p></div>
    </header>
    <div class="types-grid">
      <div class="card donut-card">
        <div class="donut" role="img" aria-label="${esc(`Donut chart. ${cats.slice(0, 6).map((c) => `${cat(c.cat).label} ${pctSpoken(c.size, total)}`).join(', ')}`)}">
          <svg viewBox="0 0 260 260"><circle cx="130" cy="130" r="${R}" fill="none" stroke="rgba(255,255,255,.05)" stroke-width="24"/>${arcs}</svg>
          <div class="center"><b id="tTotal">0 B</b><span>in ${num(cats.reduce((a, c) => a + c.count, 0))} files</span></div>
        </div>
        <div class="catlist" role="list">
          ${cats.map((c, i) => {
            const k = cat(c.cat);
            return `<button class="cat" role="listitem" style="--i:${i};--c:${k.color}" data-cat="${c.cat}"
              aria-label="${esc(`${k.label}: ${bytesSpoken(c.size)}, ${pctSpoken(c.size, total)}, ${num(c.count)} files. Show biggest.`)}">
              <span class="ico">${icon(k.icon)}</span>
              <span class="lbl"><b>${esc(k.label)}</b><small>${num(c.count)} files</small><span class="pbar"><i style="width:${Math.max(1, (c.size / cats[0].size) * 100).toFixed(1)}%"></i></span></span>
              <span class="v">${bytes(c.size)}<small>${pct(c.size, total)}</small></span>
            </button>`;
          }).join('')}
        </div>
      </div>
      <div class="card table-card">
        <table class="ext">
          <caption class="sr-only">Top file extensions by size</caption>
          <thead><tr><th scope="col">Extension</th><th scope="col">Kind</th><th scope="col" class="r">Files</th><th scope="col" class="r">Size</th><th scope="col"><span class="sr-only">Share</span></th></tr></thead>
          <tbody>
            ${ts.exts.map((e, i) => {
              const k = cat(e.cat);
              return `<tr style="--i:${Math.min(i, 40)}"><td><span class="ext-name"><i style="background:${k.color}"></i>${e.ext ? `.${esc(e.ext)}` : '<span class="muted">no extension</span>'}</span></td>
                <td class="muted">${esc(k.label)}</td><td class="r">${num(e.count)}</td><td class="r">${bytes(e.size)}</td>
                <td><span class="bar"><i style="width:${Math.max(1, (e.size / ts.exts[0].size) * 100).toFixed(1)}%;background:${k.color}"></i></span> <span class="muted">${pct(e.size, total)}</span></td></tr>`;
            }).join('')}
          </tbody>
        </table>
      </div>
    </div>`;
  countTo(view.querySelector('#tTotal'), ts.total, bytes, 1100);
  const circles = view.querySelectorAll('.donut circle[data-len]');
  const apply = () => circles.forEach((c) => {
    c.setAttribute('stroke-dasharray', `${c.dataset.len} ${C}`);
    c.setAttribute('stroke-dashoffset', c.dataset.off);
  });
  if (reduced()) apply(); else requestAnimationFrame(() => requestAnimationFrame(apply));
  const openCat = (k) => go('big', { cat: k });
  view.querySelectorAll('[data-cat]').forEach((el) => el.addEventListener('click', () => openCat(el.dataset.cat)));
}
