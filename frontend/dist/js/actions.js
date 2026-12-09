// Actions shared by several pages: scanning, deleting, revealing.
import { api, on, errText } from './api.js';
import { state, changed, go, RADAR } from './state.js';
import { bytes, bytesSpoken, num, esc, duration, shortPath } from './fmt.js';
import { announce, toast, confirmDialog, contextMenu, countTo, h, reduced } from './ui.js';
import { icon } from './icons.js';

// ---- scanning -------------------------------------------------------------------
export async function startScan(path) {
  if (state.scanning || !path) return;
  state.scanning = true;
  changed('scanning');
  const main = document.getElementById('main');
  const label = path === '*' ? 'all your drives' : path.length <= 4 ? path : path.split(/[\\/]/).filter(Boolean).pop() || path;
  const ov = h(`
    <div class="scan-overlay" role="dialog" aria-modal="true" aria-labelledby="scanTitle" aria-describedby="scanDesc">
      <div class="scan-box">
        ${RADAR}
        <div>
          <h2 class="scan-title" id="scanTitle">Mapping <span class="grad-text">${esc(label)}</span></h2>
          <p class="muted" id="scanDesc">Reading every folder. A full drive can take a minute or two.</p>
        </div>
        <div class="scan-stats">
          <div><b id="sFiles">0</b><span>files</span></div>
          <div><b id="sSize">0 B</b><span>found so far</span></div>
          <div><b id="sTime">0.0 s</b><span>elapsed</span></div>
        </div>
        <div class="scan-path" id="sPath" aria-hidden="true">${esc(path === '*' ? '' : path)}</div>
        <button class="btn" id="sCancel">Stop scanning</button>
      </div>
    </div>`);
  main.appendChild(ov);
  const prevFocus = document.activeElement;
  ov.querySelector('#sCancel').focus();
  announce(`Scanning ${label}. This can take a minute. Press Escape to stop.`);

  let lastSpoken = performance.now();
  let lastProgress = null;
  const offs = [];
  const finish = (fn) => {
    offs.forEach((f) => f());
    state.scanning = false;
    ov.classList.add('out');
    setTimeout(() => { ov.remove(); fn?.(); changed('scanning'); }, 450);
  };
  const keyHandler = (e) => { if (e.key === 'Escape') { e.preventDefault(); api.CancelScan(); } };
  ov.addEventListener('keydown', keyHandler);
  ov.querySelector('#sCancel').addEventListener('click', () => api.CancelScan());

  offs.push(on('scan:progress', (p) => {
    lastProgress = p;
    countTo(ov.querySelector('#sFiles'), p.files, num, 260);
    countTo(ov.querySelector('#sSize'), p.bytes, bytes, 260);
    ov.querySelector('#sTime').textContent = duration(p.elapsedMs);
    ov.querySelector('#sPath').textContent = shortPath(p.current, 90);
    if (performance.now() - lastSpoken > 7000) {
      lastSpoken = performance.now();
      announce(`${num(p.files)} files, ${bytesSpoken(p.bytes)} so far`);
    }
  }));
  offs.push(on('scan:done', (s) => {
    finish(() => {
      state.summary = s;
      state.dirId = s.rootId;
      state.dupes = null;
      changed('summary');
      go('explore', { fresh: true });
      const denied = s.denied ? ` ${num(s.denied)} folders couldn't be opened; running as administrator can see them.` : '';
      const skipped = s.excluded ? ` ${num(s.excluded)} excluded items were skipped.` : '';
      announce(`Scan complete in ${duration(s.durationMs)}. ${s.root} holds ${bytesSpoken(s.size)} in ${num(s.files)} files. Biggest items are listed first.${denied}${skipped}`);
    });
  }));
  offs.push(on('scan:error', (msg) => {
    finish(() => { prevFocus?.focus?.(); });
    toast(`Scan failed: ${msg}`, 'err', 7000);
  }));
  offs.push(on('scan:cancelled', () => {
    finish(() => { prevFocus?.focus?.(); });
    announce('Scan stopped.');
    toast(lastProgress ? `Stopped after ${num(lastProgress.files)} files` : 'Scan stopped', 'info');
  }));
  try {
    await api.StartScan(path);
  } catch (e) {
    finish(() => prevFocus?.focus?.());
    toast(errText(e), 'err');
  }
}

export async function pickAndScan() {
  try {
    const p = await api.PickFolder();
    if (p) startScan(p);
  } catch (e) { toast(errText(e), 'err'); }
}

// ---- deleting -------------------------------------------------------------------
// items: [{name, path, size, t, prot}]
export async function deleteItems(items, { permanent = false } = {}) {
  items = items.filter((it) => it && it.path && it.t !== 'g');
  if (!items.length) return null;
  const blocked = items.filter((it) => it.prot);
  const ok = items.filter((it) => !it.prot);
  if (!ok.length) {
    await confirmDialog({ title: 'Windows needs this', iconName: 'shield', alertOnly: true, confirm: 'Got it',
      body: `<p>${esc(blocked[0].name)} is a system folder or file. SpaceGoat won't delete it, because Windows or your user profile depends on it.</p>` });
    return null;
  }
  const total = ok.reduce((a, it) => a + (it.size || 0), 0);
  const list = ok.slice(0, 8).map((it) => `<li>${esc(it.name)} <span class="muted">(${bytes(it.size)})</span></li>`).join('') +
    (ok.length > 8 ? `<li class="muted">…and ${ok.length - 8} more</li>` : '');
  const what = ok.length === 1 ? `“${esc(ok[0].name)}”` : `${num(ok.length)} items`;
  const res = await confirmDialog({
    title: ok.length === 1 ? `Delete ${ok[0].t === 'd' ? 'this folder' : 'this file'}?` : `Delete ${num(ok.length)} items?`,
    danger: true,
    confirm: 'Delete',
    body: `<p>${what} will free about <b>${bytes(total)}</b>. By default it goes to the Recycle Bin, so you can still restore it.</p><ul>${list}</ul>
      ${blocked.length ? `<p class="muted">${blocked.length} protected system item${blocked.length > 1 ? 's' : ''} will be skipped.</p>` : ''}`,
    option: { label: 'Delete permanently (skip the Recycle Bin)', checked: permanent },
  });
  if (!res.ok) { announce('Cancelled, nothing was deleted.'); return null; }
  const ui = deleteProgress(ok.length, total, res.checked);
  let out;
  try {
    out = await api.Delete(ok.map((it) => it.path), res.checked);
  } catch (e) {
    ui.fail(errText(e));
    return null;
  }
  ui.finish(out); // stays on screen with the result; the page updates behind it
  state.dupes = null;
  changed('tree');
  return out;
}

export async function openFolder(path) {
  try { await api.OpenFolder(path); announce('Opened in File Explorer'); } catch (e) { toast(errText(e), 'err'); }
}

// Exclude a path or a name pattern. Returns the result or null.
export async function excludePath(input, name = input) {
  let r;
  try {
    r = await api.AddExclusion(input);
  } catch (e) {
    toast(errText(e), 'err');
    announce(errText(e), true);
    return null;
  }
  if (r.exists) {
    toast(`${name} is already excluded`, 'info');
    announce(`${name} is already excluded`);
    return r;
  }
  const what = { drive: 'drive', folder: 'folder', file: 'file', pattern: 'name' }[r.rule.kind] || 'item';
  const hidden = r.hidden ? (r.size ? ` Hid ${bytes(r.size)} from this scan.` : ' Hid it from this scan.') : '';
  const msg = `Excluded ${what} ${name}. SpaceGoat will skip it from now on.${hidden}`;
  toast(msg, 'ok', 5000);
  announce(r.size ? msg.replace(bytes(r.size), bytesSpoken(r.size)) : msg);
  state.junk = null;
  if (r.hidden) { state.dupes = null; changed('tree'); }
  changed('exclusions');
  return r;
}

// A modal that follows "delete:progress" events and ends on a summary.
function deleteProgress(count, total, permanent) {
  const R = 46, C = 2 * Math.PI * R;
  const d = document.createElement('dialog');
  d.className = 'del-dlg';
  d.setAttribute('aria-labelledby', 'delTitle');
  d.innerHTML = `
    <div class="dlg">
      <div class="del-ring working" aria-hidden="true">
        <svg viewBox="0 0 110 110">
          <defs><linearGradient id="delGrad" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="#fb7185"/><stop offset="1" stop-color="#c084fc"/></linearGradient>
          <linearGradient id="okGrad" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="#4ade80"/><stop offset="1" stop-color="#22d3ee"/></linearGradient></defs>
          <circle class="track" cx="55" cy="55" r="${R}"/>
          <circle class="val" cx="55" cy="55" r="${R}" stroke-dasharray="${C}" stroke-dashoffset="${C}"/>
          <path class="tick" d="M36 57 l13 13 l25 -28"/>
        </svg>
        <span class="pct" id="delPct">0%</span>
      </div>
      <h2 id="delTitle">${permanent ? 'Deleting…' : 'Moving to the Recycle Bin…'}</h2>
      <p class="del-now" id="delNow">Starting</p>
      <div class="progress" aria-hidden="true"><i id="delBar" style="width:0%"></i></div>
      <p class="muted del-bytes" id="delBytes">0 B of ${bytes(total)}</p>
      <div class="del-fails" id="delFails"></div>
      <div class="acts"><button class="btn ghost" id="delStop">${icon('stop')}Stop</button></div>
    </div>`;
  document.body.appendChild(d);
  const $ = (q) => d.querySelector(q);
  let finished = false;
  let lastSpoken = performance.now();
  d.addEventListener('cancel', (e) => { e.preventDefault(); if (finished) close(); });
  $('#delStop').addEventListener('click', () => {
    if (finished) { close(); return; }
    api.CancelDelete();
    $('#delStop').disabled = true;
    $('#delNow').textContent = 'Stopping after the current file…';
    announce('Stopping after the current file');
  });
  d.showModal();
  $('#delStop').focus();
  announce(`${permanent ? 'Deleting' : 'Moving to the Recycle Bin'}: ${num(count)} item${count === 1 ? '' : 's'}, ${bytesSpoken(total)}.`);

  const setFrac = (f) => {
    f = Math.max(0, Math.min(1, f));
    $('.del-ring .val').style.strokeDashoffset = String(C * (1 - f));
    $('#delBar').style.width = `${(f * 100).toFixed(1)}%`;
    $('#delPct').textContent = `${Math.floor(f * 100)}%`;
  };
  const off = on('delete:progress', (p) => {
    if (finished) return;
    const frac = p.bytesTotal ? p.bytesDone / p.bytesTotal : p.total ? p.index / p.total : 0;
    setFrac(frac);
    // The Recycle Bin moves a whole item at once, so show motion while it works.
    d.querySelector('.progress').classList.toggle('indet', !p.permanent && !p.done && frac < 1 && p.bytesDone === 0);
    if (!p.done && p.name) {
      $('#delNow').textContent = p.total > 1 ? `${p.name} · ${Math.min(p.index + 1, p.total)} of ${p.total}` : p.name;
    }
    $('#delBytes').textContent = `${bytes(p.bytesDone)} of ${bytes(p.bytesTotal)}${p.permanent && p.filesDone ? ` · ${num(p.filesDone)} files` : ''}`;
    if (performance.now() - lastSpoken > 5000) { lastSpoken = performance.now(); announce(`${Math.floor(frac * 100)} percent`); }
  });

  function close() {
    off();
    d.classList.add('closing');
    setTimeout(() => { d.close(); d.remove(); }, reduced() ? 0 : 200);
  }

  return {
    fail(msg) {
      finished = true;
      off();
      $('#delTitle').textContent = 'Something went wrong';
      $('#delNow').textContent = msg;
      $('#delStop').innerHTML = 'Close';
      $('#delStop').disabled = false;
      announce(`Delete failed: ${msg}`, true);
    },
    finish(out) {
      finished = true;
      off();
      return new Promise((resolve) => {
        const failed = out.failed || [];
        const ring = $('.del-ring');
        setFrac(out.deleted ? 1 : 0);
        d.querySelector('.progress').classList.remove('indet');
        ring.classList.remove('working');
        ring.classList.add(out.deleted ? 'done' : 'none');
        $('#delPct').textContent = '';
        const verb = permanent ? 'Deleted' : 'Moved to the Recycle Bin:';
        $('#delTitle').innerHTML = out.deleted ? `Freed <span class="grad-ok" id="delFreed">0 B</span>` : 'Nothing was deleted';
        if (out.deleted) countTo($('#delFreed'), out.freed, bytes, 900);
        $('#delNow').textContent = out.deleted ? `${verb} ${out.deleted === 1 ? (failed.length ? 'one item' : 'it') : `${num(out.deleted)} items`}.` : '';
        $('#delBytes').textContent = permanent ? 'This can\'t be undone.' : 'You can restore from the Recycle Bin if you change your mind.';
        if (failed.length) {
          $('#delFails').innerHTML = `<p><b>${failed.length} not deleted:</b></p><ul>${failed.slice(0, 8).map((x) => `<li>${esc(x.name)}: ${esc(x.error)}</li>`).join('')}</ul>`;
        }
        const btn = $('#delStop');
        btn.disabled = false;
        btn.className = 'btn primary';
        btn.innerHTML = `${icon('check')}Done`;
        btn.focus();
        const spoken = out.deleted ? `Done. Freed ${bytesSpoken(out.freed)}. ${verb} ${num(out.deleted)} item${out.deleted === 1 ? '' : 's'}.` : 'Nothing was deleted.';
        announce(failed.length ? `${spoken} ${failed.length} could not be deleted: ${failed.slice(0, 3).map((x) => `${x.name}, ${x.error}`).join('; ')}` : spoken);
        // Close by itself when everything worked; stay open if something failed.
        const timer = failed.length ? 0 : setTimeout(() => { if (d.open) close(); }, 2600);
        d.addEventListener('close', () => { clearTimeout(timer); resolve(); }, { once: true });
        btn.addEventListener('click', () => { clearTimeout(timer); }, { once: true });
      });
    },
  };
}

export async function reveal(path) {
  try { await api.Reveal(path); announce('Opened in File Explorer'); } catch (e) { toast(errText(e), 'err'); }
}

export async function copyPath(path) {
  try {
    await api.CopyText(path);
    toast('Path copied', 'ok', 2000);
    announce('Path copied to clipboard');
  } catch {
    try { await navigator.clipboard.writeText(path); toast('Path copied', 'ok', 2000); } catch (e) { toast(errText(e), 'err'); }
  }
}

// Context menu for a file or folder row.
export function itemMenu(item, x, y, { onOpen } = {}) {
  if (!item || item.t === 'g') return;
  const items = [];
  if (item.t === 'd' && onOpen) items.push({ label: 'Open folder', icon: 'open', action: () => onOpen(item) });
  if (item.t === 'd') items.push({ label: 'Open in File Explorer', icon: 'folder', action: () => openFolder(item.path) });
  items.push({ label: 'Show in File Explorer', icon: 'reveal', action: () => reveal(item.path) });
  items.push({ label: 'Copy path', icon: 'copy', action: () => copyPath(item.path) });
  items.push({ label: 'Exclude from scans', icon: 'ban', action: () => excludePath(item.path, item.name) });
  items.push('sep');
  items.push({ label: 'Move to Recycle Bin', icon: 'trash', danger: true, disabled: item.prot, action: () => deleteItems([item]) });
  items.push({ label: 'Delete permanently…', icon: 'x', danger: true, disabled: item.prot, action: () => deleteItems([item], { permanent: true }) });
  contextMenu(items, x, y, `Actions for ${item.name}`);
}

export async function restartAdmin() {
  try { await api.RestartAsAdmin(); toast('Restarting as administrator…', 'info'); } catch (e) { toast(errText(e), 'err'); }
}
