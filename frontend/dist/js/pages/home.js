import { api } from '../api.js';
import { state, go } from '../state.js';
import { icon } from '../icons.js';
import { bytes, bytesSpoken, esc, pct, num, ago } from '../fmt.js';
import { glow } from '../ui.js';
import { startScan, pickAndScan } from '../actions.js';

const KIND_ICON = { fixed: 'drive', removable: 'usb', network: 'cloud', cdrom: 'disk', ram: 'bolt' };
const KIND_NAME = { fixed: 'Local drive', removable: 'Removable drive', network: 'Network drive', cdrom: 'Disc', ram: 'RAM disk' };

export async function mount(view) {
  const drives = await api.GetDrives();
  const s = state.summary;
  view.innerHTML = `
    <section class="home">
      <header class="hero">
        <p class="eyebrow">SpaceGoat</p>
        <h1><span class="grad-text">See what's eating</span><br>your disk space.</h1>
        <p class="sub">Pick a drive. SpaceGoat maps every file, shows where the space went, finds duplicates and sweeps out junk Windows leaves behind.</p>
      </header>
      <h2 class="section-title" id="drivesTitle">Your drives</h2>
      <ul class="drives" role="list" aria-labelledby="drivesTitle" style="list-style:none;margin:0;padding:0"></ul>
      <h2 class="section-title">More</h2>
      <div class="quick">
        <button class="quick-card" id="pickBtn" style="--i:0"><span class="qi">${icon('folderPlus')}</span><span><strong>Scan a folder…</strong><span>Map just one folder instead of a whole drive</span></span></button>
        <button class="quick-card" id="cleanBtn" style="--i:1"><span class="qi">${icon('broom')}</span><span><strong>Clean up junk</strong><span>Temp files, caches, crash dumps, update leftovers</span></span></button>
        ${s ? `<button class="quick-card" id="resumeBtn" style="--i:2"><span class="qi">${icon('orbit')}</span><span><strong>Back to ${esc(s.root)}</strong><span>${bytes(s.size)} · ${num(s.files)} files · scanned ${ago(s.scannedAt)}</span></span></button>` : ''}
      </div>
    </section>`;

  const list = view.querySelector('.drives');
  drives.forEach((d, i) => {
    const used = d.total - d.free;
    const frac = d.total ? used / d.total : 0;
    const C = 2 * Math.PI * 34;
    const hot = frac > 0.9;
    const letter = d.path.replace(/[\\/]+$/, '') || d.path;
    const name = d.label || KIND_NAME[d.kind] || 'Drive';
    const li = document.createElement('li');
    li.innerHTML = `
      <button class="drive${hot ? ' hot' : ''}" style="--i:${i}" data-path="${esc(d.path)}"
        aria-label="Scan ${esc(letter)} ${esc(name)}. ${bytesSpoken(used)} used of ${bytesSpoken(d.total)}, ${bytesSpoken(d.free)} free, ${pct(used, d.total)} full.">
        <div class="gauge" aria-hidden="true">
          <svg viewBox="0 0 80 80">
            <defs><linearGradient id="g${i}" x1="0" y1="0" x2="1" y2="1">
              <stop offset="0" stop-color="${hot ? '#fb7185' : '#8b7bff'}"/><stop offset="1" stop-color="${hot ? '#c084fc' : '#22d3ee'}"/>
            </linearGradient></defs>
            <circle class="track" cx="40" cy="40" r="34" fill="none" stroke-width="8"/>
            <circle class="val" cx="40" cy="40" r="34" fill="none" stroke="url(#g${i})" stroke-width="8" stroke-linecap="round"
              stroke-dasharray="${C}" stroke-dashoffset="${C}" data-target="${C * (1 - frac)}"/>
          </svg>
          <span class="letter">${esc(letter.slice(0, 3))}</span>
        </div>
        <div style="min-width:0">
          <h3>${esc(name)}</h3>
          <div class="meta">${icon(KIND_ICON[d.kind] || 'drive', 'kind')} ${esc(KIND_NAME[d.kind] || '')}${d.fs ? ` · ${esc(d.fs)}` : ''}</div>
          <div class="bar"><i style="width:${(frac * 100).toFixed(1)}%"></i></div>
          <div class="nums"><span>${bytes(d.free)} free</span><span>${bytes(d.total)}</span></div>
        </div>
      </button>`;
    list.appendChild(li);
  });
  list.querySelectorAll('.meta svg').forEach((s) => { s.style.width = '13px'; s.style.height = '13px'; s.style.verticalAlign = '-2px'; });
  requestAnimationFrame(() => requestAnimationFrame(() => {
    list.querySelectorAll('.gauge .val').forEach((c) => { c.style.strokeDashoffset = c.dataset.target; });
  }));
  list.querySelectorAll('.drive').forEach((b) => {
    glow(b);
    b.addEventListener('click', () => startScan(b.dataset.path));
  });
  view.querySelector('#pickBtn').addEventListener('click', pickAndScan);
  view.querySelector('#cleanBtn').addEventListener('click', () => go('clean'));
  view.querySelector('#resumeBtn')?.addEventListener('click', () => go('explore'));
}
