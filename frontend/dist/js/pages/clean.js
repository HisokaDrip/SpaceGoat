import { api, on, errText } from '../api.js';
import { state, RADAR } from '../state.js';
import { icon } from '../icons.js';
import { bytes, bytesSpoken, num, plural, esc } from '../fmt.js';
import { announce, toast, confirmDialog, countTo, confetti } from '../ui.js';
import { restartAdmin } from '../actions.js';

const GROUPS = ['System', 'Browsers', 'Apps', 'Developer & AI'];

export async function mount(view) {
  let disposed = false;
  let offs = [];
  const cleanup = () => { offs.forEach((f) => f()); offs = []; };

  const head = (sub) => `
    <header class="page-head">
      <div><p class="eyebrow">Clean up</p><h1>Sweep out the junk</h1>
      <p>${sub}</p></div>
    </header>`;

  async function scan() {
    cleanup();
    view.innerHTML = `${head('SpaceGoat checks the places where Windows and your apps quietly pile up files nobody needs.')}
      <div class="card working" role="status" aria-live="off">
        ${RADAR}
        <h2>Looking for junk…</h2>
        <p class="muted" id="jNow">Checking temp folders, caches and logs</p>
        <div class="progress" role="progressbar" aria-label="Checking locations" aria-valuemin="0" aria-valuemax="100" aria-valuenow="0"><i style="width:0%"></i></div>
      </div>`;
    view.querySelector('h1').focus?.();
    announce('Looking for junk files. This takes a few seconds.');
    const bar = view.querySelector('.progress');
    offs.push(on('junk:progress', (p) => {
      const v = Math.round((p.done / p.total) * 100);
      bar.querySelector('i').style.width = `${v}%`;
      bar.setAttribute('aria-valuenow', String(v));
      const now = view.querySelector('#jNow');
      if (now) now.textContent = `Checked ${p.name}`;
    }));
    try {
      const found = await api.ScanJunk();
      cleanup();
      if (disposed) return;
      state.junk = found;
      render(found, true);
    } catch (e) {
      cleanup();
      if (disposed) return;
      view.innerHTML = `${head('')}<div class="empty">${icon('warn')}<h2>Couldn't check for junk</h2><p>${esc(errText(e))}</p><button class="btn" id="again">Try again</button></div>`;
      view.querySelector('#again').addEventListener('click', scan);
    }
  }

  function render(found, fresh) {
    const admin = state.info.admin;
    const isWin = state.info.os === 'windows';
    const usable = (f) => f.size > 0 && (!f.admin || admin || !isWin) && f.special !== 'info';
    const sel = new Set(found.filter((f) => f.default && usable(f)).map((f) => f.id));
    const total = found.filter((f) => f.special !== 'info').reduce((a, f) => a + f.size, 0);
    const needAdmin = isWin && !admin && found.some((f) => f.admin && f.size > 0);

    const row = (f) => {
      const id = `j-${f.id}`;
      const disabled = !usable(f);
      const badges = [
        f.safety === 'safe' ? `<span class="badge safe">${icon('check')}Safe</span>` : `<span class="badge caution">${icon('info')}Check first</span>`,
        f.admin ? `<span class="badge admin">${icon('shield')}Admin</span>` : '',
      ].join('');
      const right = f.special === 'info'
        ? `<button class="btn sm" data-tool="cleanmgr">${icon('broom')}Open Disk Cleanup</button>`
        : `<b>${f.size ? bytes(f.size) : '—'}</b><span>${f.size ? plural(f.files, f.special === 'recyclebin' ? 'item' : 'file') : 'Nothing to clean'}</span>`;
      const descId = `${id}-d`;
      return `<div class="junk-row${disabled && f.special !== 'info' ? ' off' : ''}">
        ${f.special === 'info' ? `<span aria-hidden="true">${icon('info')}</span>` : `<input type="checkbox" class="check" id="${id}" data-id="${f.id}" ${sel.has(f.id) ? 'checked' : ''} ${disabled ? 'disabled' : ''} aria-describedby="${descId}">`}
        <div>
          <div class="jt"><label for="${id}"><strong>${esc(f.name)}</strong></label>${badges}
            ${f.special === 'info' ? `<span class="badge">${bytes(f.size)}</span>` : ''}</div>
          <p id="${descId}">${esc(f.desc)}${f.admin && !admin && isWin ? ' Restart as administrator to include this.' : ''}${f.size ? `<span class="sr-only"> Size: ${bytesSpoken(f.size)}.</span>` : ''}</p>
          ${f.locations.length ? `<details><summary>Where it looks (${f.locations.length})</summary><div>${f.locations.map(esc).join('<br>')}</div></details>` : ''}
        </div>
        <div class="js">${right}</div>
      </div>`;
    };

    view.innerHTML = `${head(`Found <b>${bytes(total)}</b> SpaceGoat can clear. Safe items are already ticked; items marked “Check first” are worth a read.`)}
      ${needAdmin ? `<div class="banner">${icon('shield')}<p>Some system junk (Windows Update leftovers, system temp) needs administrator rights.</p><button class="btn sm" id="adminBtn">Restart as administrator</button></div>` : ''}
      <div class="clean-grid">
        <div class="groups">
          ${GROUPS.map((g, gi) => {
            const items = found.filter((f) => f.group === g);
            if (!items.length) return '';
            const gsize = items.filter((f) => f.special !== 'info').reduce((a, f) => a + f.size, 0);
            return `<section class="card group-card" style="--i:${gi}" aria-labelledby="g${gi}">
              <h2 id="g${gi}"><span>${esc(g)}</span><span>${bytes(gsize)}</span></h2>
              ${items.sort((a, b) => b.size - a.size).map(row).join('')}
            </section>`;
          }).join('')}
        </div>
        <aside class="card sum-card" aria-label="Selection summary">
          <span class="muted">Selected to clean</span>
          <div class="big grad-text" id="selBig" aria-live="polite" aria-atomic="true">0 B</div>
          <div class="meter" aria-hidden="true"><i id="selMeter" style="width:0;background:var(--grad)"></i></div>
          <div class="lines"><div><span>Categories</span><b id="selCats">0</b></div><div><span>Files</span><b id="selFiles">0</b></div><div><span>Found in total</span><b>${bytes(total)}</b></div></div>
          <button class="btn primary lg" id="cleanBtn">${icon('sparkle')}Clean selected<span class="shine"></span></button>
          <div class="row-gap">
            <button class="btn sm ghost" id="rescan">${icon('refresh')}Check again</button>
            ${isWin ? `<button class="btn sm ghost" data-tool="storage">${icon('system')}Windows storage settings</button>` : ''}
          </div>
          <p class="muted" style="margin:0;font-size:12.5px">Files an app is using right now are skipped. Closing your browsers first lets SpaceGoat clear more.</p>
        </aside>
      </div>`;
    if (fresh) announce(`Found ${bytesSpoken(total)} of junk in ${found.length} places. ${sel.size} safe categories are ticked.`);

    const update = () => {
      const chosen = found.filter((f) => sel.has(f.id));
      const size = chosen.reduce((a, f) => a + f.size, 0);
      const files = chosen.reduce((a, f) => a + f.files, 0);
      countTo(view.querySelector('#selBig'), size, bytes, 500);
      view.querySelector('#selCats').textContent = num(chosen.length);
      view.querySelector('#selFiles').textContent = num(files);
      view.querySelector('#selMeter').style.width = `${total ? (size / total) * 100 : 0}%`;
      const btn = view.querySelector('#cleanBtn');
      btn.disabled = !chosen.length;
      btn.setAttribute('aria-label', `Clean selected, ${bytesSpoken(size)}`);
    };
    view.querySelectorAll('input[data-id]').forEach((cb) => cb.addEventListener('change', () => {
      if (cb.checked) sel.add(cb.dataset.id); else sel.delete(cb.dataset.id);
      update();
    }));
    view.querySelectorAll('[data-tool]').forEach((b) => b.addEventListener('click', async () => {
      try { await (b.dataset.tool === 'cleanmgr' ? api.OpenDiskCleanup() : api.OpenStorageSettings()); } catch (e) { toast(errText(e), 'err'); }
    }));
    view.querySelector('#adminBtn')?.addEventListener('click', restartAdmin);
    view.querySelector('#rescan').addEventListener('click', scan);
    view.querySelector('#cleanBtn').addEventListener('click', async () => {
      const chosen = found.filter((f) => sel.has(f.id));
      if (!chosen.length) return;
      const size = chosen.reduce((a, f) => a + f.size, 0);
      const bin = chosen.some((f) => f.special === 'recyclebin');
      const r = await confirmDialog({
        title: `Clean ${bytes(size)}?`, danger: true, confirm: 'Clean now', iconName: 'broom',
        body: `<p>${num(chosen.length)} categories will be deleted for good. These are caches and leftovers that apps rebuild or no longer need.</p>
          ${bin ? '<p><b>The Recycle Bin is included</b>, so things in it can no longer be restored.</p>' : ''}
          <ul>${chosen.slice(0, 12).map((f) => `<li>${esc(f.name)} <span class="muted">(${bytes(f.size)})</span></li>`).join('')}</ul>`,
      });
      if (!r.ok) { announce('Cancelled, nothing was cleaned.'); return; }
      clean(chosen);
    });
    update();
  }

  async function clean(chosen) {
    view.innerHTML = `${head('')}
      <div class="card working">
        ${RADAR}
        <h2>Cleaning…</h2>
        <p class="muted" id="cNow">Starting</p>
        <div class="progress" role="progressbar" aria-label="Cleaning" aria-valuemin="0" aria-valuemax="100" aria-valuenow="0"><i style="width:0%"></i></div>
      </div>`;
    announce('Cleaning. Please wait.');
    const bar = view.querySelector('.progress');
    offs.push(on('junk:cleaning', (p) => {
      const v = p.total ? Math.round((p.done / p.total) * 100) : 100;
      bar.querySelector('i').style.width = `${v}%`;
      bar.setAttribute('aria-valuenow', String(v));
      const now = view.querySelector('#cNow');
      if (now && p.name) now.textContent = `Cleaning ${p.name}`;
    }));
    let res;
    try {
      res = await api.CleanJunk(chosen.map((f) => f.id));
    } catch (e) {
      cleanup();
      toast(errText(e), 'err');
      render(state.junk, false);
      return;
    }
    cleanup();
    if (disposed) return;
    state.junk = null;
    view.innerHTML = `${head('')}
      <div class="card celebrate" id="cel">
        <p class="eyebrow">All done</p>
        <h2>You freed up</h2>
        <div class="big grad-text" id="freed">0 B</div>
        <p class="muted">${plural(res.deleted, 'file')} removed${res.skipped ? `, ${num(res.skipped)} skipped because an app is using them` : ''}.</p>
        <div class="result-list">
          ${res.results.filter((r) => r.freed || r.error || r.skipped).map((r) => `<div class="junk-row" style="grid-template-columns:1fr auto;padding:8px 10px">
            <div><strong>${esc(r.name)}</strong>${r.error ? `<p>${esc(r.error)}</p>` : r.skipped ? `<p>${num(r.skipped)} in use, skipped</p>` : ''}</div>
            <div class="js"><b>${bytes(r.freed)}</b></div></div>`).join('')}
        </div>
        <div class="row-gap" style="justify-content:center;margin-top:24px">
          <button class="btn primary" id="again">${icon('refresh')}Check again</button>
        </div>
      </div>`;
    countTo(view.querySelector('#freed'), res.freed, bytes, 1400);
    confetti(view.querySelector('#cel'));
    announce(`Done. Freed ${bytesSpoken(res.freed)}. ${plural(res.deleted, 'file')} removed${res.skipped ? `, ${num(res.skipped)} skipped because they are in use` : ''}.`);
    view.querySelector('#again').addEventListener('click', scan);
    view.querySelector('#again').focus();
  }

  if (state.junk) render(state.junk, false); else scan();
  return () => { disposed = true; cleanup(); };
}
