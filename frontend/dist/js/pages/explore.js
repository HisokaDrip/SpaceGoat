import { api, errText } from '../api.js';
import { state, go, subscribe } from '../state.js';
import { icon } from '../icons.js';
import { bytes, bytesSpoken, num, plural, date, dateSpoken, pct, pctSpoken, esc } from '../fmt.js';
import { cat, hashHue, kindSpoken } from '../cats.js';
import { announce, toast, countTo } from '../ui.js';
import { Orbit } from '../orbit.js';
import { VList } from '../vlist.js';
import { startScan, deleteItems, reveal, copyPath, itemMenu, restartAdmin, excludePath } from '../actions.js';
import { openDateMenu } from '../selectdate.js';

const SORTS = {
  size: (a, b) => b.size - a.size,
  name: (a, b) => a.name.localeCompare(b.name, undefined, { numeric: true, sensitivity: 'base' }),
  mod: (a, b) => (b.mod || 0) - (a.mod || 0),
  files: (a, b) => (b.files || 0) - (a.files || 0),
};
const SORT_NAMES = { size: 'size', name: 'name', mod: 'date modified', files: 'number of files' };
const COLS = '24px minmax(0,1fr) 92px 72px 132px';

export async function mount(view) {
  if (!state.summary) {
    view.innerHTML = `<div class="empty">${icon('orbit')}<h1>Nothing mapped yet</h1><p>Scan a drive or folder to explore it.</p><button class="btn primary" id="goHome">Choose a drive</button></div>`;
    view.querySelector('#goHome').addEventListener('click', () => go('home'));
    view.querySelector('#goHome').focus();
    return;
  }
  view.classList.add('full');
  view.innerHTML = `
    <section class="explore">
      <div class="ex-head">
        <div style="min-width:0">
          <nav aria-label="Folder path"><ol class="crumbs" id="crumbs"></ol></nav>
          <div class="ex-title"><h1 id="exTitle"></h1><span id="exNote"></span></div>
        </div>
        <div class="row-gap">
          <div class="seg" role="group" aria-label="Colour the chart by">
            <span class="seg-pill" aria-hidden="true"></span>
            <button data-mode="folder">Folders</button><button data-mode="type">File types</button>
          </div>
          <button class="btn sm" id="upBtn">${icon('up')}Up</button>
          <button class="btn sm" id="rescanBtn" title="Scan again (Ctrl+R)">${icon('refresh')}Rescan</button>
        </div>
      </div>
      <div class="stats" id="stats">
        <div class="stat" style="--i:0"><span>Size</span><b id="stSize">—</b></div>
        <div class="stat" style="--i:1"><span>Files</span><b id="stFiles">—</b></div>
        <div class="stat" style="--i:2"><span>Folders</span><b id="stDirs">—</b></div>
        <div class="stat" style="--i:3"><span id="st4l">Share</span><b id="st4">—</b><div class="mini"><i id="st4bar" style="width:0"></i></div></div>
      </div>
      <div class="ex-grid">
        <div class="card orbit-card">
          <div class="orbit-wrap" id="orbitWrap"></div>
          <div class="legend" id="legend" aria-hidden="true"></div>
        </div>
        <div class="card list-card">
          <div class="toolbar" role="toolbar" aria-label="Folder and item actions">
            <button class="btn sm icon-only" id="backBtn" title="Back (Alt+Left)" aria-label="Back">${icon('back')}</button>
            <button class="btn sm icon-only" id="upBtn2" title="Up one folder (Alt+Up)" aria-label="Up one folder">${icon('up')}</button>
            <span class="tb-sep" aria-hidden="true"></span>
            <button class="btn sm fold fold1" data-act="open" data-label="Open">${icon('open')}<span class="lbl">Open</span></button>
            <button class="btn sm fold fold2" data-act="reveal" data-label="Show in Explorer" title="Show in File Explorer">${icon('reveal')}<span class="lbl">Show in Explorer</span></button>
            <button class="btn sm ghost icon-only" data-act="copy" data-label="Copy path" title="Copy path">${icon('copy')}</button>
            <button class="btn sm ghost icon-only" data-act="exclude" data-label="Exclude from scans" title="Exclude from scans">${icon('ban')}</button>
            <button class="btn sm ghost fold fold1" id="dateBtn" aria-haspopup="menu" aria-label="Tick by date" title="Tick everything from one day">${icon('calendar')}<span class="lbl">By date</span></button>
            <span class="grow"></span>
            <button class="btn sm danger" data-act="delete">${icon('trash')}Delete</button>
          </div>
          <div class="cols" style="--cols:${COLS}" role="group" aria-label="Sort by">
            <span></span>
            <button data-sort="name">Name ${icon('down')}</button>
            <button data-sort="mod" class="r">Modified ${icon('down')}</button>
            <button data-sort="files" class="r">Files ${icon('down')}</button>
            <button data-sort="size" class="r">Size ${icon('down')}</button>
          </div>
          <p id="listHelp" class="sr-only">Enter opens a folder. Backspace goes up. Space ticks an item so you can delete several at once. Delete removes the ticked items, or the current one. Shift F10 for more actions. Type a name to jump to it.</p>
          <div id="listHost" style="display:flex;flex:1;min-height:0"></div>
          <div class="selbar" id="selbar" hidden role="region" aria-label="Ticked items">
            <span><b id="selCount">0</b> ticked · <b id="selSize">0 B</b></span><span class="grow"></span>
            <button class="btn sm ghost" id="selClear">Clear</button>
            <button class="btn sm danger" id="selDel">${icon('trash')}Delete ticked</button>
          </div>
        </div>
      </div>
    </section>`;

  let cur = null;
  let sort = { key: 'size', dir: 1 };
  let loading = false;
  const $ = (s) => view.querySelector(s);

  const colorOf = (it) => {
    if (it.t === 'd') return state.colorMode === 'type' ? '#a5b4fc' : `hsl(${hashHue(it.name)}, 80%, 66%)`;
    if (it.t === 'g') return '#94a3b8';
    return cat(it.cat).color;
  };

  const list = new VList($('#listHost'), {
    label: 'Folder contents',
    describedBy: 'listHelp',
    cols: COLS,
    rowHeight: 56,
    multi: true,
    checkOnClick: false,
    canCheck: (it) => it.t !== 'g' && !it.prot,
    onCheck: () => paintSel(),
    title: (it) => (it.t === 'g' ? '' : it.name),
    key: (it) => (it.t === 'd' ? `d${it.id}` : it.path || `g${it.name}`),
    text: (it) => it.name,
    render: (it) => {
      const c = colorOf(it);
      const ic = it.t === 'd' ? 'folder' : it.t === 'g' ? 'group' : cat(it.cat).icon;
      const sub = it.t === 'd' ? (it.denied ? 'Access denied' : plural(it.dirs, 'folder')) : it.t === 'g' ? 'Too small to list one by one' : cat(it.cat).label;
      const share = cur && cur.size ? it.size / cur.size : 0;
      const box = it.t === 'g' || it.prot ? '<span class="chk off" aria-hidden="true"></span>' : `<span class="chk" aria-hidden="true">${icon('check')}</span>`;
      return `${box}<div class="name"><span class="ico" style="--c:${c}">${icon(ic)}</span>
          <span class="txt"><b>${esc(it.name)}</b><small>${esc(sub)}${it.prot ? ' · protected' : ''}</small></span></div>
        <span class="r">${it.mod ? date(it.mod) : ''}</span>
        <span class="r">${it.t === 'd' ? num(it.files) : it.t === 'g' ? num(it.count) : esc((it.ext || '').toUpperCase())}</span>
        <span class="sz"><b>${bytes(it.size)} <small class="muted" style="font-weight:400">${pct(it.size, cur?.size)}</small></b>
          <span class="pbar"><i style="width:${Math.max(1.5, share * 100).toFixed(2)}%;--bar:${it.t === 'd' && state.colorMode !== 'type' ? `linear-gradient(90deg, ${c}, hsl(${hashHue(it.name)}, 80%, 45%))` : c}"></i></span></span>`;
    },
    aria: (it) => {
      let s = `${it.name}, ${kindSpoken(it)}, ${bytesSpoken(it.size)}, ${pctSpoken(it.size, cur?.size)}`;
      if (it.t === 'd') s += `, ${plural(it.files, 'file')}`;
      if (it.mod) s += `, modified ${dateSpoken(it.mod)}`;
      if (it.denied) s += ', access denied';
      if (it.prot) s += ', protected by Windows';
      return s;
    },
    onActive: (it) => { updateToolbar(it); orbit.select(it?.t === 'd' ? it.id : null, it?.name); },
    onHover: (it) => orbit.hoverByName(it ? it.name : null),
    onOpen: (it) => (it.t === 'd' ? openChild(it) : it.t === 'f' ? menuFor(it) : null),
    onDouble: (it) => (it.t === 'd' ? openChild(it) : it.t === 'f' ? reveal(it.path) : null),
    onRight: (it) => { if (it.t === 'd') openChild(it); },
    onBack: () => up(),
    onDelete: (items, shift) => deleteItems(items, { permanent: shift }),
    onContext: (it, x, y) => itemMenu(it, x, y, { onOpen: openChild }),
  });

  const orbit = new Orbit($('#orbitWrap'), {
    mode: state.colorMode,
    canGoUp: () => cur && cur.parentId >= 0,
    onUp: () => up(),
    onOpen: (id) => open(id, { orbit: { into: id } }),
    onPick: (node) => {
      const i = list.items.findIndex((x) => x.name === node.n);
      if (i >= 0) { list.setActive(i); list.focus(); }
    },
  });

  function paintSel() {
    const ticked = list.items.filter((it) => list.checked.has(list.o.key(it)));
    const size = ticked.reduce((a, it) => a + it.size, 0);
    const bar = $('#selbar');
    bar.hidden = ticked.length === 0;
    countTo($('#selCount'), ticked.length, num, 250);
    countTo($('#selSize'), size, bytes, 250);
    $('#selDel').setAttribute('aria-label', `Delete ${ticked.length} ticked items, ${bytesSpoken(size)}`);
    const del = view.querySelector('[data-act="delete"]');
    del.innerHTML = `${icon('trash')}${ticked.length ? `Delete ${num(ticked.length)}` : 'Delete'}`;
    if (ticked.length) { del.disabled = false; del.setAttribute('aria-label', `Delete ${ticked.length} ticked items`); }
    else updateToolbar(list.activeItem);
  }

  function menuFor(it) {
    const row = list.rows.get(list.active);
    const r = row ? row.getBoundingClientRect() : { left: 200, top: 200, height: 0 };
    itemMenu(it, r.left + 40, r.top + r.height - 4, { onOpen: openChild });
  }

  function sorted(items) {
    const groups = items.filter((x) => x.t === 'g');
    const rest = items.filter((x) => x.t !== 'g').sort((a, b) => SORTS[sort.key](a, b) * sort.dir);
    return rest.concat(groups);
  }

  function renderSortHeaders() {
    view.querySelectorAll('[data-sort]').forEach((b) => {
      if (b.dataset.sort === sort.key) b.dataset.dir = (sort.dir === 1) === (sort.key === 'name') ? 'asc' : 'desc';
      else delete b.dataset.dir;
      b.setAttribute('aria-pressed', String(b.dataset.sort === sort.key));
    });
  }

  function updateToolbar(it) {
    const can = (a) => {
      if (!it || it.t === 'g') return false;
      if (a === 'open') return it.t === 'd';
      if (a === 'delete') return list.checked.size > 0 || !it.prot;
      return true;
    };
    view.querySelectorAll('[data-act]').forEach((b) => {
      b.disabled = !can(b.dataset.act);
      const n = it && it.t !== 'g' ? ` ${it.name}` : '';
      b.setAttribute('aria-label', `${b.dataset.label || b.textContent.trim()}${n}`);
    });
    if (list.checked.size) view.querySelector('[data-act="delete"]').setAttribute('aria-label', `Delete ${list.checked.size} ticked items`);
  }

  function renderHead() {
    $('#exTitle').textContent = cur.name;
    const crumbs = $('#crumbs');
    crumbs.innerHTML = cur.crumbs.map((c, i) => `<li>${i ? icon('chevron', 'sep') : ''}<button data-crumb="${i}" ${i === cur.crumbs.length - 1 ? 'aria-current="location"' : ''}>${esc(c.name)}</button></li>`).join('');
    $('#upBtn').disabled = cur.parentId < 0;
    const s = state.summary;
    const note = $('#exNote');
    const bits = [];
    if (cur.parentId < 0 && s.denied > 0 && !state.info.admin && state.info.os === 'windows') {
      bits.push(`<button class="badge admin" id="deniedBtn" title="Restart as administrator to read them">${icon('lock')}${num(s.denied)} folders locked</button>`);
    }
    if (cur.parentId < 0 && s.excluded > 0) {
      bits.push(`<button class="badge" id="exclBtn" title="See what SpaceGoat skips">${icon('ban')}${num(s.excluded)} excluded</button>`);
    }
    note.innerHTML = bits.join(' ');
    note.querySelector('#deniedBtn')?.addEventListener('click', restartAdmin);
    note.querySelector('#exclBtn')?.addEventListener('click', () => go('excl'));
  }

  function renderStats() {
    countTo($('#stSize'), cur.size, bytes, 650);
    countTo($('#stFiles'), cur.files, num, 650);
    countTo($('#stDirs'), cur.dirs, num, 650);
    const s = state.summary;
    if (cur.parentId < 0 && s.drive) {
      $('#st4l').textContent = 'Free on drive';
      $('#st4').textContent = `${bytes(s.drive.free)} of ${bytes(s.drive.total)}`;
      $('#st4bar').style.width = `${((1 - s.drive.free / s.drive.total) * 100).toFixed(1)}%`;
    } else {
      $('#st4l').textContent = 'Share of scan';
      $('#st4').textContent = pct(cur.size, cur.rootSize);
      $('#st4bar').style.width = `${cur.rootSize ? Math.max(1, (cur.size / cur.rootSize) * 100).toFixed(1) : 0}%`;
    }
  }

  function renderLegend(arcs) {
    const lg = $('#legend');
    if (state.colorMode === 'folder') {
      lg.innerHTML = '<span>Each colour is one folder in the first ring; outer rings go deeper. Muted pieces are files, grey pieces bundle small items. Click a piece to zoom in, click the centre to go back.</span>';
      return;
    }
    const tally = {};
    const walk = (n) => { if (n.k === 'f') tally[n.c] = (tally[n.c] || 0) + n.s; (n.ch || []).forEach(walk); };
    walk(arcs);
    lg.innerHTML = Object.entries(tally).sort((a, b) => b[1] - a[1]).slice(0, 9)
      .map(([k]) => `<span><i style="background:${cat(k).color}"></i>${esc(cat(k).label)}</span>`).join('') || '<span>No files at this level</span>';
  }

  function chartLabel(v) {
    const top = v.items.filter((x) => x.t !== 'g').slice(0, 5).map((x) => `${x.name} ${pctSpoken(x.size, v.size)}`).join(', ');
    return `Radial chart of ${v.name}, ${bytesSpoken(v.size)}. Largest: ${top || 'empty'}.`;
  }

  let lastArcs = null;
  const hist = [];
  let pos = -1;

  function paintNav() {
    const back = $('#backBtn'), fwd = pos < hist.length - 1, up2 = $('#upBtn2');
    const prevName = pos > 0 ? hist[pos - 1].name : '';
    back.disabled = pos <= 0;
    back.setAttribute('aria-label', pos > 0 ? `Back${prevName ? ` to ${prevName}` : ''}` : 'Back, no previous folder');
    up2.disabled = !cur || cur.parentId < 0;
    const parent = cur && cur.crumbs.length > 1 ? cur.crumbs[cur.crumbs.length - 2].name : '';
    up2.setAttribute('aria-label', parent ? `Up to ${parent}` : 'Up one folder, already at the top');
    back.title = `Back (Alt+Left)${fwd ? ' · Forward: Alt+Right' : ''}`;
    if (hist[pos] && cur) hist[pos].name = cur.name;
  }

  // Orbit animation for jumping to a folder we've been in before.
  function relation(id) {
    const k = cur.crumbs.findIndex((c) => c.id === id);
    if (k >= 0 && k < cur.crumbs.length - 1) return { outOf: cur.crumbs[k + 1].id };
    return { into: id };
  }

  function go(step) {
    const target = pos + step;
    if (target < 0 || target >= hist.length) {
      announce(step < 0 ? 'No previous folder' : 'No next folder');
      return;
    }
    const h = hist[target];
    open(h.id, { history: 'nav', pos: target, keepKey: h.key, orbit: relation(h.id) });
  }

  async function open(id, how = {}) {
    if (loading) return;
    loading = true;
    try {
      const [v, arcs] = await Promise.all([api.GetDir(id), api.GetArcs(id, 5)]);
      // Remember which row was selected in the folder we're leaving.
      if (cur && pos >= 0 && hist[pos] && hist[pos].id === cur.id && list.activeItem) hist[pos].key = list.o.key(list.activeItem);
      cur = v;
      lastArcs = arcs;
      state.dirId = v.id;
      if (how.history === 'nav') pos = how.pos;
      else if (how.history !== 'none' && (pos < 0 || hist[pos].id !== v.id)) {
        hist.splice(pos + 1);
        hist.push({ id: v.id, key: null, name: v.name });
        pos = hist.length - 1;
      }
      paintNav();
      renderHead();
      renderStats();
      renderLegend(arcs);
      list.setItems(sorted(v.items), { animate: how.animate !== false, keepKey: how.keepKey ?? null });
      paintSel();
      orbit.show(arcs, how.orbit || {});
      orbit.setLabel(chartLabel(v));
      updateToolbar(list.activeItem);
      if (how.speak !== false) announce(`${v.name}, ${bytesSpoken(v.size)}, ${plural(v.items.length, 'item')}${v.truncated ? ', smallest items grouped' : ''}.`);
    } catch (e) {
      toast(errText(e), 'err');
    } finally {
      loading = false;
    }
  }

  function openChild(it) {
    if (it.t !== 'd') return;
    open(it.id, { orbit: { into: it.id } });
  }

  function up() {
    if (!cur || cur.parentId < 0) { announce('Already at the top of the scan'); return; }
    open(cur.parentId, { orbit: { outOf: cur.id }, keepKey: `d${cur.id}` });
  }

  // Wire controls
  $('#crumbs').addEventListener('click', (e) => {
    const b = e.target.closest('[data-crumb]');
    if (!b) return;
    const i = Number(b.dataset.crumb);
    if (i === cur.crumbs.length - 1) return;
    const child = cur.crumbs[i + 1];
    open(cur.crumbs[i].id, { orbit: { outOf: child.id }, keepKey: `d${child.id}` });
  });
  $('#upBtn').addEventListener('click', up);
  $('#upBtn2').addEventListener('click', up);
  $('#backBtn').addEventListener('click', () => go(-1));
  $('#dateBtn').addEventListener('click', (e) => openDateMenu(list, e.currentTarget));
  $('#selClear').addEventListener('click', () => { list.setChecked([]); announce('All ticks cleared'); list.focus(); });
  $('#selDel').addEventListener('click', () => deleteItems(list.selection()));
  $('#rescanBtn').addEventListener('click', () => startScan(state.summary.target || state.summary.root));
  view.querySelector('.toolbar').addEventListener('click', (e) => {
    const b = e.target.closest('[data-act]');
    const it = list.activeItem;
    if (!b || !it) return;
    const a = b.dataset.act;
    if (a === 'open') openChild(it);
    else if (a === 'reveal') reveal(it.path);
    else if (a === 'copy') copyPath(it.path);
    else if (a === 'exclude') excludePath(it.path, it.name);
    else if (a === 'delete') deleteItems(list.selection());
  });
  view.querySelector('.cols').addEventListener('click', (e) => {
    const b = e.target.closest('[data-sort]');
    if (!b) return;
    const k = b.dataset.sort;
    sort = sort.key === k ? { key: k, dir: -sort.dir } : { key: k, dir: 1 };
    renderSortHeaders();
    const keep = list.activeItem ? list.o.key(list.activeItem) : null;
    list.setItems(sorted(cur.items), { animate: true, keepKey: keep });
    const dirWord = (sort.key === 'name') === (sort.dir === 1) ? 'A to Z' : 'Z to A';
    announce(`Sorted by ${SORT_NAMES[k]}${k === 'name' ? `, ${dirWord}` : sort.dir === 1 ? ', largest first' : ', smallest first'}`);
  });
  const seg = view.querySelector('.seg');
  const placePill = () => {
    const on = seg.querySelector(`[data-mode="${state.colorMode}"]`);
    const pill = seg.querySelector('.seg-pill');
    pill.style.left = `${on.offsetLeft}px`;
    pill.style.width = `${on.offsetWidth}px`;
    seg.querySelectorAll('button').forEach((b) => b.setAttribute('aria-pressed', String(b === on)));
  };
  seg.addEventListener('click', (e) => {
    const b = e.target.closest('[data-mode]');
    if (!b) return;
    state.colorMode = b.dataset.mode;
    placePill();
    orbit.setMode(state.colorMode);
    list.refreshAll();
    if (lastArcs) renderLegend(lastArcs);
    announce(`Chart coloured by ${state.colorMode === 'type' ? 'file type' : 'folder'}`);
  });
  requestAnimationFrame(placePill);
  renderSortHeaders();

  const onKey = (e) => {
    if (document.querySelector('dialog[open], .menu') || state.scanning) return;
    if (e.ctrlKey && e.key.toLowerCase() === 'r') { e.preventDefault(); startScan(state.summary.target || state.summary.root); }
    else if (e.altKey && e.key === 'ArrowUp') { e.preventDefault(); up(); }
    else if (e.altKey && e.key === 'ArrowLeft') { e.preventDefault(); go(-1); }
    else if (e.altKey && e.key === 'ArrowRight') { e.preventDefault(); go(1); }
    else if (e.key === 'BrowserBack') { e.preventDefault(); go(-1); }
    else if (e.key === 'BrowserForward') { e.preventDefault(); go(1); }
  };
  window.addEventListener('keydown', onKey);
  // Mouse side buttons (back / forward).
  const onMouse = (e) => {
    if (e.button === 3) { e.preventDefault(); go(-1); }
    else if (e.button === 4) { e.preventDefault(); go(1); }
  };
  view.addEventListener('mouseup', onMouse);
  const unsub = subscribe((what) => {
    if (what === 'tree' && cur) {
      const keep = list.activeItem ? list.o.key(list.activeItem) : null;
      const idx = list.active;
      api.GetSummary().then((sm) => {
        if (sm) state.summary = sm;
        return open(cur.id, { animate: false, keepKey: keep, speak: false, history: 'none' });
      }).then(() => {
        // If the active row went away, stay near where it was.
        if (keep && list.activeItem && list.o.key(list.activeItem) !== keep && idx > 0) list.setActive(Math.min(idx, list.items.length - 1));
      });
    }
  });

  await open(state.dirId ?? state.summary.rootId, { speak: false });
  list.focus();

  return () => {
    window.removeEventListener('keydown', onKey);
    view.removeEventListener('mouseup', onMouse);
    unsub();
    orbit.destroy();
    list.destroy();
  };
}

export const ownsFocus = true;
