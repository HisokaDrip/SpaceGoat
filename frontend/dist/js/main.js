import { ready, api, on } from './api.js';
import { state, subscribe, setNavigator } from './state.js';
import { hydrateIcons, icon } from './icons.js';
import { reduced, setReduced, announce, confirmDialog, toast } from './ui.js';
import { restartAdmin } from './actions.js';
import { bytes, esc } from './fmt.js';
import * as home from './pages/home.js';
import * as explore from './pages/explore.js';
import * as clean from './pages/clean.js';
import * as dupes from './pages/dupes.js';
import * as big from './pages/bigfiles.js';
import * as types from './pages/types.js';
import * as excl from './pages/excl.js';

const PAGES = { home, explore, clean, dupes, big, types, excl };
const TITLES = { home: 'Home', explore: 'Explore', clean: 'Clean up', dupes: 'Duplicates', big: 'Biggest files', types: 'File types', excl: 'Exclusions' };
const NEEDS_SCAN = new Set(['explore', 'dupes', 'big', 'types']);
let current = null;
let unmount = null;

function movePill() {
  const btn = document.querySelector(`.nav button[data-route="${state.route}"]`);
  const pill = document.querySelector('.nav-pill');
  if (!btn || !pill) return;
  pill.style.transform = `translateY(${btn.offsetTop}px)`;
}

function renderNav() {
  document.querySelectorAll('.nav button').forEach((b) => {
    const r = b.dataset.route;
    if (r === state.route) b.setAttribute('aria-current', 'page'); else b.removeAttribute('aria-current');
    if (NEEDS_SCAN.has(r) && !state.summary) b.setAttribute('aria-disabled', 'true'); else b.removeAttribute('aria-disabled');
  });
  movePill();
  const chip = document.getElementById('scanChip');
  if (state.summary) {
    chip.hidden = false;
    chip.innerHTML = `Current scan<b>${esc(state.summary.virtual ? 'All drives' : state.summary.root)}</b>${bytes(state.summary.size)}`;
  } else chip.hidden = true;
}

function renderAdmin() {
  const box = document.getElementById('adminBox');
  if (!state.info) return;
  if (state.info.admin) {
    box.innerHTML = `<div class="chip-admin">${icon('shield')}<span>Running as administrator</span></div>`;
  } else if (state.info.os === 'windows') {
    box.innerHTML = `<button class="btn sm" id="adminBtn" title="Lets SpaceGoat see and clean system folders">${icon('shield')}Run as administrator</button>`;
    box.querySelector('#adminBtn').addEventListener('click', restartAdmin);
  } else box.innerHTML = '';
}

async function navigate(route, params = {}) {
  if (!PAGES[route]) route = 'home';
  const view = document.getElementById('view');
  const swap = async () => {
    if (unmount) { try { unmount(); } catch (e) { console.error(e); } }
    unmount = null;
    state.route = route;
    current = route;
    view.className = 'view';
    view.innerHTML = '';
    view.scrollTop = 0;
    renderNav();
    const res = await PAGES[route].mount(view, params);
    unmount = typeof res === 'function' ? res : null;
    hydrateIcons(view);
    if (!reduced()) {
      view.classList.add('page-enter');
      setTimeout(() => view.classList.remove('page-enter'), 700);
    }
  };
  if (document.startViewTransition && !reduced() && current && current !== route) {
    document.startViewTransition(swap);
  } else {
    await swap();
  }
  if (!params.keepFocus && !PAGES[route].ownsFocus) {
    const h1 = view.querySelector('h1');
    if (h1) { h1.tabIndex = -1; h1.focus({ preventScroll: true }); }
  }
  document.title = `${TITLES[route]} · SpaceGoat`;
}

function keysDialog() {
  confirmDialog({
    title: 'Keyboard shortcuts', iconName: 'keyboard', alertOnly: true, confirm: 'Close',
    body: `<div class="keys">
      <kbd>Ctrl + 1 … 7</kbd><span>Go to Home, Explore, Clean up, Duplicates, Biggest files, File types, Exclusions</span>
      <kbd>↑ ↓  Home  End</kbd><span>Move through a list (type a name to jump to it)</span>
      <kbd>Enter  →</kbd><span>Open the selected folder (double-click works too)</span>
      <kbd>Backspace  ←  Alt + ↑</kbd><span>Go up one folder</span>
      <kbd>Alt + ←  Alt + →</kbd><span>Back / forward to folders you were in (mouse side buttons work too)</span>
      <kbd>Delete</kbd><span>Move the selected item to the Recycle Bin (asks first)</span>
      <kbd>Shift + Delete</kbd><span>Delete permanently (asks first)</span>
      <kbd>Space</kbd><span>Tick or untick in lists you can select from</span>
      <kbd>Shift + F10</kbd><span>More actions: open or show in File Explorer, copy path, exclude from scans</span>
      <kbd>Ctrl + R</kbd><span>Scan the current drive again</span>
      <kbd>F1</kbd><span>This list</span>
    </div>`,
  });
}

async function boot() {
  hydrateIcons(document.querySelector('.side'));
  try {
    await ready();
  } catch (e) {
    document.getElementById('view').innerHTML = `<div class="empty"><h1>SpaceGoat couldn't start</h1><p>${esc(e.message)}</p></div>`;
    return;
  }
  state.info = await api.GetInfo();
  state.summary = await api.GetSummary();
  if (state.summary) state.dirId = state.summary.rootId;
  document.getElementById('ver').textContent = `v${state.info.version}`;
  renderAdmin();

  setNavigator((route, params) => navigate(route, params));
  document.querySelectorAll('.nav button').forEach((b) => b.addEventListener('click', () => {
    if (b.getAttribute('aria-disabled') === 'true') {
      toast('Scan a drive or folder first', 'info');
      announce('Scan a drive or folder first. Pick one on the Home page.');
      if (state.route !== 'home') navigate('home');
      return;
    }
    navigate(b.dataset.route);
  }));
  const motionBtn = document.getElementById('motionBtn');
  motionBtn.setAttribute('aria-pressed', String(reduced()));
  motionBtn.addEventListener('click', () => {
    setReduced(!reduced());
    motionBtn.setAttribute('aria-pressed', String(reduced()));
    announce(reduced() ? 'Animations reduced' : 'Animations on');
  });
  document.getElementById('keysBtn').addEventListener('click', keysDialog);

  window.addEventListener('keydown', (e) => {
    if (e.key === 'F1') { e.preventDefault(); keysDialog(); return; }
    if (state.scanning || document.querySelector('dialog[open]')) return;
    if (e.ctrlKey && !e.shiftKey && !e.altKey && /^[1-7]$/.test(e.key)) {
      e.preventDefault();
      const route = Object.keys(PAGES)[Number(e.key) - 1];
      document.querySelector(`.nav button[data-route="${route}"]`)?.click();
    }
  });
  window.addEventListener('resize', movePill);
  subscribe((what) => { if (what === 'summary' || what === 'scanning') renderNav(); });
  on('dupes:done', (r) => { state.dupes = r; });
  await navigate('home', { keepFocus: true });
  announce('SpaceGoat is ready. Pick a drive to scan, or press F1 for keyboard shortcuts.');
}

boot();
