// Shared app state and a tiny pub/sub.
export const state = {
  info: null,
  summary: null,
  dirId: 0,
  scanning: false,
  junk: null,
  dupes: null,
  colorMode: 'folder',
  bigCat: '',
  route: 'home',
};

const subs = new Set();
export function changed(what) { subs.forEach((f) => f(what)); }
export function subscribe(f) { subs.add(f); return () => subs.delete(f); }

let navImpl = null;
export function setNavigator(f) { navImpl = f; }
export function go(route, params) { navImpl?.(route, params); }

export const RADAR = '<div class="radar" aria-hidden="true"><i></i><i></i><i></i><div class="sweep"></div><div class="orbiter o1"><b></b></div><div class="orbiter o2"><b></b></div><div class="orbiter o3"><b></b></div><div class="core"></div></div>';
