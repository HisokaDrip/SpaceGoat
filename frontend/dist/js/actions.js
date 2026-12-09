// Actions shared by several pages: scanning, deleting, revealing.
import { api, on, errText } from './api.js';
import { state, changed, go, RADAR } from './state.js';
import { bytes, bytesSpoken, num, esc, duration, shortPath } from './fmt.js';
import { announce, toast, confirmDialog, contextMenu, countTo, h } from './ui.js';

// ---- scanning -------------------------------------------------------------------
export async function startScan(path) {
  if (state.scanning || !path) return;
  state.scanning = true;
  changed('scanning');
  const main = document.getElementById('main');
  const label = path.length <= 4 ? path : path.split(/[\\/]/).filter(Boolean).pop() || path;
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
        <div class="scan-path" id="sPath" aria-hidden="true">${esc(path)}</div>
        <button class="btn" id="sCancel">Stop scanning</button>
      </div>
    </div>`);
  main.appendChild(ov);
  const prevFocus = document.activeElement;
  ov.querySelector('#sCancel').focus();
  announce(`Scanning ${path}. This can take a minute. Press Escape to stop.`);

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
      announce(`Scan complete in ${duration(s.durationMs)}. ${s.root} holds ${bytesSpoken(s.size)} in ${num(s.files)} files. Biggest items are listed first.${denied}`);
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
  let out;
  try {
    out = await api.Delete(ok.map((it) => it.path), res.checked);
  } catch (e) {
    toast(errText(e), 'err');
    return null;
  }
  const where = res.checked ? 'Deleted' : 'Moved to the Recycle Bin:';
  if (out.deleted) {
    const msg = `${where} ${out.deleted === 1 ? ok[0].name : `${num(out.deleted)} items`}. Freed ${bytes(out.freed)}.`;
    toast(msg, 'ok');
    announce(msg.replace(bytes(out.freed), bytesSpoken(out.freed)));
  }
  if (out.failed && out.failed.length) {
    const f = out.failed;
    await confirmDialog({ title: `${f.length} item${f.length > 1 ? 's' : ''} could not be deleted`, iconName: 'warn', alertOnly: true, confirm: 'OK',
      body: `<ul>${f.slice(0, 10).map((x) => `<li>${esc(x.name)}: ${esc(x.error)}</li>`).join('')}</ul>` });
  }
  state.dupes = null;
  changed('tree');
  return out;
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
  items.push({ label: 'Show in File Explorer', icon: 'reveal', action: () => reveal(item.path) });
  items.push({ label: 'Copy path', icon: 'copy', action: () => copyPath(item.path) });
  items.push('sep');
  items.push({ label: 'Move to Recycle Bin', icon: 'trash', danger: true, disabled: item.prot, action: () => deleteItems([item]) });
  items.push({ label: 'Delete permanently…', icon: 'x', danger: true, disabled: item.prot, action: () => deleteItems([item], { permanent: true }) });
  contextMenu(items, x, y, `Actions for ${item.name}`);
}

export async function restartAdmin() {
  try { await api.RestartAsAdmin(); toast('Restarting as administrator…', 'info'); } catch (e) { toast(errText(e), 'err'); }
}
