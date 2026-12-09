import { api, errText } from '../api.js';
import { state, go, subscribe } from '../state.js';
import { icon } from '../icons.js';
import { bytes, bytesSpoken, num, date, dateSpoken, esc, parentOf } from '../fmt.js';
import { cat, CATS } from '../cats.js';
import { announce, toast, countTo } from '../ui.js';
import { VList } from '../vlist.js';
import { deleteItems, itemMenu, reveal } from '../actions.js';
import { openDateMenu } from '../selectdate.js';

const COLS = '30px minmax(0,1fr) 140px 104px 120px';

export async function mount(view, params = {}) {
  if (!state.summary) {
    view.innerHTML = `<div class="empty">${icon('weight')}<h1>Scan something first</h1><p>Your biggest files show up here after a scan.</p><button class="btn primary" id="goHome">Choose a drive</button></div>`;
    view.querySelector('#goHome').addEventListener('click', () => go('home'));
    return;
  }
  if (params.cat != null) state.bigCat = params.cat;
  view.innerHTML = `
    <header class="page-head">
      <div><p class="eyebrow">Biggest files</p><h1>The heavyweights</h1>
      <p>The 500 largest files in <b>${esc(state.summary.root)}</b>. Tick the ones you don't need and delete them in one go.</p></div>
    </header>
    <div class="chips" role="group" aria-label="Show only">
      <button class="chip" data-cat="" style="--c:#8b7bff"><i></i>All files</button>
      ${Object.entries(CATS).filter(([k]) => k !== 'other').map(([k, c]) => `<button class="chip" data-cat="${k}" style="--c:${c.color}"><i></i>${esc(c.label)}</button>`).join('')}
      <span style="flex:1"></span>
      <button class="btn sm" id="dateBtn" aria-haspopup="menu" title="Tick every file from one day">${icon('calendar')}Tick by date</button>
    </div>
    <div class="card big-card">
      <div class="cols" style="--cols:${COLS}"><span></span><span>Name</span><span>Type</span><span class="r">Modified</span><span class="r">Size</span></div>
      <p id="bigHelp" class="sr-only">Space ticks a file. Delete removes ticked files. Shift F10 for more actions.</p>
      <div id="host" style="display:flex;flex:1;min-height:0"></div>
    </div>
    <div class="actionbar" id="bar" role="region" aria-label="Selected files" style="margin-top:14px">
      <span><b id="bc">0</b> selected · <b id="bs">0 B</b></span><span class="grow"></span>
      <button class="btn sm ghost" id="clr">Clear</button>
      <button class="btn danger" id="del">${icon('trash')}Delete selected</button>
    </div>`;
  const bar = view.querySelector('#bar');
  let max = 1;
  const list = new VList(view.querySelector('#host'), {
    label: 'Biggest files', describedBy: 'bigHelp', multi: true, cols: COLS, rowHeight: 58,
    key: (it) => it.path,
    canCheck: (it) => !it.prot,
    title: (it) => it.path,
    render: (it) => {
      const c = cat(it.cat);
      return `<span class="chk" aria-hidden="true">${icon('check')}</span>
        <div class="name"><span class="ico" style="--c:${c.color}">${icon(c.icon)}</span>
          <span class="txt"><b>${esc(it.name)}</b><small>${esc(parentOf(it.path))}</small></span></div>
        <span class="r" style="justify-self:start">${esc(c.label)}${it.prot ? ' · protected' : ''}</span>
        <span class="r">${date(it.mod)}</span>
        <span class="sz"><b>${bytes(it.size)}</b><span class="pbar"><i style="width:${Math.max(2, (it.size / max) * 100).toFixed(1)}%;--bar:${c.color}"></i></span></span>`;
    },
    aria: (it) => `${it.name}, ${bytesSpoken(it.size)}, ${cat(it.cat).label}, in ${parentOf(it.path)}, modified ${dateSpoken(it.mod)}${it.prot ? ', protected by Windows' : ''}`,
    onCheck: () => paintBar(),
    onOpen: (it) => reveal(it.path),
    onDelete: (items, shift) => remove(items, shift),
    onContext: (it, x, y) => itemMenu(it, x, y),
  });

  function paintBar() {
    const items = list.items.filter((it) => list.checked.has(it.path));
    const size = items.reduce((a, it) => a + it.size, 0);
    countTo(view.querySelector('#bc'), items.length, num, 250);
    countTo(view.querySelector('#bs'), size, bytes, 250);
    bar.classList.toggle('show', items.length > 0);
    view.querySelector('#del').setAttribute('aria-label', `Delete ${items.length} selected files, ${bytesSpoken(size)}`);
  }

  async function remove(items, permanent = false) {
    const res = await deleteItems(items, { permanent });
    if (res && res.deleted) await load(false);
  }

  async function load(speak = true) {
    view.querySelectorAll('[data-cat]').forEach((b) => b.setAttribute('aria-pressed', String(b.dataset.cat === state.bigCat)));
    try {
      const items = await api.GetTopFiles(state.bigCat, 500);
      max = items[0]?.size || 1;
      list.setItems(items, { animate: true });
      paintBar();
      const label = state.bigCat ? cat(state.bigCat).label : 'files';
      if (speak) announce(items.length ? `${num(items.length)} ${label.toLowerCase()}, biggest is ${items[0].name}, ${bytesSpoken(items[0].size)}` : `No ${label.toLowerCase()} found`);
    } catch (e) { toast(errText(e), 'err'); }
  }

  view.querySelector('.chips').addEventListener('click', (e) => {
    const b = e.target.closest('[data-cat]');
    if (!b) return;
    state.bigCat = b.dataset.cat;
    list.checked.clear();
    load();
  });
  view.querySelector('#clr').addEventListener('click', () => list.setChecked([]));
  view.querySelector('#dateBtn').addEventListener('click', (e) => openDateMenu(list, e.currentTarget));
  view.querySelector('#del').addEventListener('click', () => remove(list.selection()));
  const unsub = subscribe((w) => { if (w === 'tree') load(false); });
  await load(false);
  return () => { unsub(); list.destroy(); };
}
