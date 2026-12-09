import { api, on, errText } from '../api.js';
import { state, go, RADAR, subscribe } from '../state.js';
import { icon } from '../icons.js';
import { bytes, bytesSpoken, num, date, dateSpoken, esc, parentOf, shortPath } from '../fmt.js';
import { cat } from '../cats.js';
import { announce, toast, countTo } from '../ui.js';
import { deleteItems, reveal } from '../actions.js';

const SIZES = [[100 * 1024, '100 KB'], [1024 * 1024, '1 MB'], [10 * 1024 * 1024, '10 MB'], [100 * 1024 * 1024, '100 MB']];
const PAGE = 60;

const ext = (name) => { const i = name.lastIndexOf('.'); return i > 0 ? name.slice(i + 1).toLowerCase() : ''; };
const baseName = (p) => p.split(/[\\/]/).pop();

export async function mount(view) {
  if (!state.summary) {
    view.innerHTML = `<div class="empty">${icon('twins')}<h1>Scan something first</h1><p>Duplicates are found inside your latest scan.</p><button class="btn primary" id="goHome">Choose a drive</button></div>`;
    view.querySelector('#goHome').addEventListener('click', () => go('home'));
    return;
  }
  let offs = [];
  let disposed = false;
  const opts = state.dupeOpts || (state.dupeOpts = { min: 1024 * 1024, sys: false });
  const cleanup = () => { offs.forEach((f) => f()); offs = []; };

  view.innerHTML = `
    <header class="page-head">
      <div><p class="eyebrow">Duplicates</p><h1>Same file, saved twice</h1>
      <p>SpaceGoat compares file contents (not just names) inside <b>${esc(state.summary.root)}</b>. System and app folders are left out so nothing breaks.</p></div>
    </header>
    <div class="card opts" role="group" aria-label="Search options">
      <label>Ignore files smaller than
        <select class="select" id="minSize">${SIZES.map(([v, l]) => `<option value="${v}" ${v === opts.min ? 'selected' : ''}>${l}</option>`).join('')}</select>
      </label>
      <label><input type="checkbox" class="check" id="sys" ${opts.sys ? 'checked' : ''}> Also look in system & app folders (advanced)</label>
      <span style="flex:1"></span>
      <button class="btn primary" id="find">${icon('search')}Find duplicates</button>
    </div>
    <div id="out"></div>
    <div class="actionbar" id="bar" role="region" aria-label="Selected duplicates">
      <span><b id="barCount">0</b> files selected · <b id="barSize">0 B</b></span>
      <span class="grow"></span>
      <button class="btn sm ghost" id="clearSel">Clear</button>
      <button class="btn danger" id="delSel">${icon('trash')}Delete selected</button>
    </div>`;
  const out = view.querySelector('#out');
  const bar = view.querySelector('#bar');
  let groups = [];
  let shown = PAGE;
  const sel = new Set();

  view.querySelector('#minSize').addEventListener('change', (e) => { opts.min = Number(e.target.value); });
  view.querySelector('#sys').addEventListener('change', (e) => { opts.sys = e.target.checked; });
  view.querySelector('#find').addEventListener('click', run);
  view.querySelector('#clearSel').addEventListener('click', () => { sel.clear(); paintChecks(); });
  view.querySelector('#delSel').addEventListener('click', async () => {
    const files = [];
    let wholeGroups = 0;
    for (const g of groups) {
      const picked = g.files.filter((f) => sel.has(f.path));
      if (picked.length === g.files.length) wholeGroups++;
      picked.forEach((f) => files.push({ name: baseName(f.path), path: f.path, size: f.size, t: 'f' }));
    }
    if (wholeGroups) {
      toast(`You've ticked every copy in ${wholeGroups} group${wholeGroups > 1 ? 's' : ''}. Leave at least one copy unticked.`, 'err', 6000);
      announce(`Every copy is ticked in ${wholeGroups} groups. Untick one copy in each so you keep the file.`, true);
      return;
    }
    const res = await deleteItems(files);
    if (res && res.deleted) {
      const gone = new Set(files.map((f) => f.path).filter((p) => !(res.failed || []).some((x) => x.path === p)));
      groups = groups.map((g) => ({ ...g, files: g.files.filter((f) => !gone.has(f.path)) })).filter((g) => g.files.length > 1);
      gone.forEach((p) => sel.delete(p));
      state.dupes = { ...(state.dupes || {}), groups };
      renderGroups(false);
    }
  });

  function summaryLine() {
    const wasted = groups.reduce((a, g) => a + g.size * (g.files.length - 1), 0);
    return { wasted, files: groups.reduce((a, g) => a + g.files.length, 0) };
  }

  function paintChecks() {
    view.querySelectorAll('input[data-path]').forEach((cb) => { cb.checked = sel.has(cb.dataset.path); });
    let size = 0;
    for (const g of groups) for (const f of g.files) if (sel.has(f.path)) size += f.size;
    countTo(view.querySelector('#barCount'), sel.size, num, 300);
    countTo(view.querySelector('#barSize'), size, bytes, 300);
    bar.classList.toggle('show', sel.size > 0);
    view.querySelector('#delSel').setAttribute('aria-label', `Delete ${sel.size} selected files, ${bytesSpoken(size)}`);
  }

  function autoSelect(keep) {
    sel.clear();
    for (const g of groups) {
      const sorted = [...g.files].sort((a, b) => (keep === 'newest' ? b.mod - a.mod : a.mod - b.mod));
      sorted.slice(1).forEach((f) => sel.add(f.path));
    }
    paintChecks();
    announce(`Selected every copy except the ${keep} one in each group. ${num(sel.size)} files selected.`);
  }

  function renderGroups(speak) {
    const { wasted, files } = summaryLine();
    if (!groups.length) {
      out.innerHTML = `<div class="card empty">${icon('check')}<h2>No duplicates found</h2><p>Nothing above ${esc(SIZES.find(([v]) => v === opts.min)?.[1] || '')} is stored twice. Nice and tidy.</p></div>`;
      if (speak) announce('No duplicates found.');
      bar.classList.remove('show');
      return;
    }
    out.innerHTML = `
      <div class="row-gap" style="margin-bottom:14px">
        <h2 style="font-size:20px">${num(groups.length)} sets of duplicates · <span class="grad-text">${bytes(wasted)}</span> could be freed</h2>
        <span style="flex:1"></span>
        <button class="btn sm" data-keep="oldest">Keep the oldest copy</button>
        <button class="btn sm" data-keep="newest">Keep the newest copy</button>
      </div>
      <div class="dupe-list" id="dl"></div>`;
    out.querySelectorAll('[data-keep]').forEach((b) => b.addEventListener('click', () => autoSelect(b.dataset.keep)));
    paintList();
    if (speak) announce(`Found ${num(groups.length)} sets of duplicates, ${num(files)} files. ${bytesSpoken(wasted)} could be freed. Use “Keep the oldest copy” to tick the extra copies.`);
  }

  function paintList() {
    const dl = out.querySelector('#dl');
    dl.innerHTML = groups.slice(0, shown).map((g, gi) => {
      const name = baseName(g.files[0].path);
      const c = cat(catOf(name));
      return `<section class="card dupe" style="--i:${Math.min(gi, 20)}" aria-labelledby="dg${gi}">
        <header>
          <span class="ico" style="--c:${c.color}">${icon(c.icon)}</span>
          <div style="min-width:0"><h3 id="dg${gi}">${esc(name)}</h3><p>${num(g.files.length)} copies of ${bytes(g.size)} each</p></div>
          <div class="w"><b>${bytes(g.size * (g.files.length - 1))}</b><span>extra space</span></div>
        </header>
        ${g.files.map((f, fi) => `<div class="dfile">
          <input type="checkbox" class="check hot" data-path="${esc(f.path)}" id="df${gi}-${fi}" ${sel.has(f.path) ? 'checked' : ''}
            aria-label="${esc(`Copy ${fi + 1} of ${g.files.length}, in ${parentOf(f.path)}, modified ${dateSpoken(f.mod)}`)}">
          <label class="p" for="df${gi}-${fi}" title="${esc(f.path)}"><span>${esc(shortPath(parentOf(f.path), 110))}</span><small>Modified ${date(f.mod)}</small></label>
          <span class="keep">${fi === 0 ? 'oldest' : ''}</span>
          <button class="btn sm ghost" data-reveal="${esc(f.path)}" aria-label="Show copy ${fi + 1} in File Explorer">${icon('reveal')}</button>
        </div>`).join('')}
      </section>`;
    }).join('') + (groups.length > shown ? `<button class="btn" id="more" style="align-self:center">Show ${Math.min(PAGE, groups.length - shown)} more sets</button>` : '');
    dl.querySelectorAll('input[data-path]').forEach((cb) => cb.addEventListener('change', () => {
      if (cb.checked) sel.add(cb.dataset.path); else sel.delete(cb.dataset.path);
      paintChecks();
    }));
    dl.querySelectorAll('[data-reveal]').forEach((b) => b.addEventListener('click', () => reveal(b.dataset.reveal)));
    dl.querySelector('#more')?.addEventListener('click', () => { shown += PAGE; paintList(); });
    paintChecks();
  }

  function catOf(name) {
    // Mirror the backend's buckets for the common cases.
    const e = ext(name);
    const map = { mp4: 'video', mkv: 'video', mov: 'video', avi: 'video', jpg: 'image', jpeg: 'image', png: 'image', heic: 'image', gif: 'image', mp3: 'audio', wav: 'audio', flac: 'audio', m4a: 'audio', pdf: 'document', docx: 'document', xlsx: 'document', pptx: 'document', zip: 'archive', rar: 'archive', '7z': 'archive', exe: 'app', msi: 'app', iso: 'disk', safetensors: 'model', gguf: 'model' };
    return map[e] || 'other';
  }

  async function run() {
    cleanup();
    sel.clear();
    bar.classList.remove('show');
    out.innerHTML = `<div class="card working">${RADAR}<h2 id="dPhase">Comparing files…</h2>
      <p class="muted" id="dSub">Matching sizes first, then contents</p>
      <div class="progress" role="progressbar" aria-label="Finding duplicates" aria-valuemin="0" aria-valuemax="100" aria-valuenow="0"><i style="width:0%"></i></div>
      <button class="btn sm" id="dStop">${icon('stop')}Stop</button></div>`;
    out.querySelector('#dStop').addEventListener('click', () => api.CancelDuplicates());
    announce('Looking for duplicates. Big folders take a while.');
    let lastSpoken = performance.now();
    offs.push(on('dupes:progress', (p) => {
      const ph = out.querySelector('#dPhase');
      if (!ph) return;
      ph.textContent = `${p.phase}…`;
      const frac = p.bytesTotal ? p.bytesDone / p.bytesTotal : p.total ? p.done / p.total : 0;
      const v = Math.round(frac * 100);
      const pb = out.querySelector('.progress');
      pb.querySelector('i').style.width = `${v}%`;
      pb.setAttribute('aria-valuenow', String(v));
      out.querySelector('#dSub').textContent = p.bytesTotal ? `${bytes(p.bytesDone)} of ${bytes(p.bytesTotal)} read` : `${num(p.done)} of ${num(p.total)} files`;
      if (performance.now() - lastSpoken > 8000) { lastSpoken = performance.now(); announce(`${p.phase}, ${v} percent`); }
    }));
    offs.push(on('dupes:done', (r) => {
      cleanup();
      if (disposed) return;
      state.dupes = r;
      groups = r.groups;
      shown = PAGE;
      renderGroups(true);
    }));
    offs.push(on('dupes:error', (m) => { cleanup(); out.innerHTML = ''; toast(m, 'err'); }));
    offs.push(on('dupes:cancelled', () => { cleanup(); out.innerHTML = ''; announce('Stopped.'); }));
    try {
      await api.StartDuplicates(opts.min, opts.sys);
    } catch (e) {
      cleanup();
      out.innerHTML = '';
      toast(errText(e), 'err');
    }
  }

  if (state.dupes) { groups = state.dupes.groups; renderGroups(false); }
  const unsub = subscribe((what) => { if (what === 'summary') { groups = []; out.innerHTML = ''; } });
  return () => { disposed = true; cleanup(); unsub(); };
}
