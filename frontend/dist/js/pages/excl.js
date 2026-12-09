import { api, errText } from '../api.js';
import { state, subscribe } from '../state.js';
import { icon } from '../icons.js';
import { bytes, date, esc } from '../fmt.js';
import { announce, toast, contextMenu } from '../ui.js';
import { excludePath, startScan } from '../actions.js';

const KIND = {
  drive: { label: 'Drive', icon: 'drive', c: '#a78bfa' },
  folder: { label: 'Folder', icon: 'folder', c: '#60a5fa' },
  file: { label: 'File', icon: 'file', c: '#fbbf24' },
  pattern: { label: 'Name rule, matches anywhere', icon: 'search', c: '#34d399' },
};
const SUGGEST = ['node_modules', '.git', '*.iso', '*.vhdx', '*.tmp'];

export async function mount(view) {
  view.innerHTML = `
    <header class="page-head">
      <div><p class="eyebrow">Exclusions</p><h1>Leave these alone</h1>
      <p>Anything listed here is skipped when SpaceGoat scans, finds duplicates and cleans junk. Excluded drives are left out of “Scan all drives”. Name rules such as <b>node_modules</b> or <b>*.iso</b> match anywhere.</p></div>
    </header>
    <div class="card opts" role="group" aria-label="Add an exclusion">
      <button class="btn" id="addFolder">${icon('folderPlus')}Add folder…</button>
      <button class="btn" id="addFile">${icon('file')}Add file…</button>
      <button class="btn" id="addDrive" aria-haspopup="menu">${icon('drive')}Add drive…</button>
      <form id="patForm" class="pat">
        <label for="pat" class="sr-only">Name, pattern or full path</label>
        <input id="pat" class="input" autocomplete="off" spellcheck="false" placeholder="Name like node_modules, *.iso, or a full path">
        <button class="btn primary" type="submit">${icon('plus')}Add</button>
      </form>
    </div>
    <div class="chips" role="group" aria-label="Common name rules">
      <span class="muted" style="align-self:center;font-size:13px;margin-right:4px">Quick add:</span>
      ${SUGGEST.map((s) => `<button class="chip" data-sug="${esc(s)}" style="--c:#34d399"><i></i>${esc(s)}</button>`).join('')}
    </div>
    <section class="card excl-card" aria-labelledby="exclTitle">
      <h2 id="exclTitle" class="excl-title"></h2>
      <ul class="excl-list" id="list"></ul>
    </section>
    <div class="row-gap" id="rescanRow" style="margin-top:14px"></div>`;

  const list = view.querySelector('#list');
  let rules = [];

  async function load(focusAfter) {
    try { rules = await api.GetExclusions(); } catch (e) { toast(errText(e), 'err'); return; }
    view.querySelector('#exclTitle').textContent = rules.length ? `${rules.length} excluded` : 'Nothing excluded yet';
    const have = new Set(rules.filter((r) => r.kind === 'pattern').map((r) => r.path.toLowerCase()));
    view.querySelectorAll('[data-sug]').forEach((b) => {
      const on = have.has(b.dataset.sug.toLowerCase());
      b.disabled = on;
      b.setAttribute('aria-label', on ? `${b.dataset.sug}, already excluded` : `Exclude ${b.dataset.sug}`);
    });
    if (!rules.length) {
      list.innerHTML = `<li class="empty" style="padding:34px 20px">${icon('ban')}<p>Nothing is excluded. Use the buttons above, or right-click anything in Explore and choose “Exclude from scans”.</p></li>`;
    } else {
      list.innerHTML = rules.map((r, i) => {
        const k = KIND[r.kind] || KIND.folder;
        return `<li class="excl-row" style="--i:${i}">
          <span class="ico" style="--c:${k.c}">${icon(k.icon)}</span>
          <div class="et"><b>${esc(r.path)}</b><small>${esc(k.label)}${r.added ? ` · added ${date(r.added)}` : ''}</small></div>
          <button class="btn sm ghost" data-rm="${i}" aria-label="Stop excluding ${esc(r.path)}">${icon('x')}Remove</button>
        </li>`;
      }).join('');
    }
    list.querySelectorAll('[data-rm]').forEach((b) => b.addEventListener('click', () => remove(rules[Number(b.dataset.rm)], Number(b.dataset.rm))));
    const rr = view.querySelector('#rescanRow');
    if (state.summary) {
      rr.innerHTML = `<p class="muted" style="margin:0;flex:1">Removing an exclusion takes effect on the next scan. New exclusions are hidden from the current scan straight away.</p>
        <button class="btn" id="rescan">${icon('refresh')}Rescan ${esc(state.summary.virtual ? 'all drives' : state.summary.root)}</button>`;
      rr.querySelector('#rescan').addEventListener('click', () => startScan(state.summary.target || state.summary.root));
    } else rr.innerHTML = '';
    if (focusAfter != null) {
      const btns = list.querySelectorAll('[data-rm]');
      (btns[Math.min(focusAfter, btns.length - 1)] || view.querySelector('#pat')).focus();
    }
  }

  async function add(input, name) {
    const r = await excludePath(input, name || input);
    if (r) load();
    return r;
  }

  async function remove(rule, idx) {
    try {
      await api.RemoveExclusion(rule.path);
      state.junk = null;
      toast(`Stopped excluding ${rule.path}`, 'ok');
      announce(`Stopped excluding ${rule.path}. It will be included in the next scan.`);
      load(idx);
    } catch (e) { toast(errText(e), 'err'); }
  }

  view.querySelector('#addFolder').addEventListener('click', async () => {
    try { const p = await api.PickFolder(); if (p) add(p); } catch (e) { toast(errText(e), 'err'); }
  });
  view.querySelector('#addFile').addEventListener('click', async () => {
    try { const p = await api.PickFile(); if (p) add(p); } catch (e) { toast(errText(e), 'err'); }
  });
  view.querySelector('#addDrive').addEventListener('click', async (e) => {
    const drives = await api.GetDrives();
    const r = e.currentTarget.getBoundingClientRect();
    const excluded = new Set(rules.filter((x) => x.kind === 'drive').map((x) => x.path.toLowerCase()));
    contextMenu(drives.map((d) => ({
      label: `${d.path} ${d.label || ''} (${bytes(d.total)})${excluded.has(d.path.toLowerCase()) ? ', already excluded' : ''}`,
      icon: 'drive',
      disabled: excluded.has(d.path.toLowerCase()),
      action: () => add(d.path),
    })), r.left, r.bottom + 6, 'Choose a drive to exclude');
  });
  view.querySelector('#patForm').addEventListener('submit', async (e) => {
    e.preventDefault();
    const inp = view.querySelector('#pat');
    const v = inp.value.trim();
    if (!v) { announce('Type a name like node_modules, a pattern like *.iso, or a full path.'); inp.focus(); return; }
    const r = await add(v);
    if (r) { inp.value = ''; inp.focus(); }
  });
  view.querySelectorAll('[data-sug]').forEach((b) => b.addEventListener('click', () => add(b.dataset.sug)));

  const unsub = subscribe((w) => { if (w === 'exclusions') load(); });
  await load();
  return () => unsub();
}
