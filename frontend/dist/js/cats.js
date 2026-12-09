// File categories: label, colour and icon. Colours were picked to stay
// distinguishable from each other on the dark background.
export const CATS = {
  video: { label: 'Videos', color: '#f472b6', icon: 'video' },
  image: { label: 'Pictures', color: '#fbbf24', icon: 'image' },
  audio: { label: 'Music & audio', color: '#34d399', icon: 'audio' },
  document: { label: 'Documents', color: '#60a5fa', icon: 'document' },
  archive: { label: 'Archives & installers', color: '#fb923c', icon: 'archive' },
  app: { label: 'Apps & programs', color: '#f87171', icon: 'app' },
  disk: { label: 'Disk images', color: '#a78bfa', icon: 'disk' },
  code: { label: 'Code', color: '#22d3ee', icon: 'code' },
  game: { label: 'Game data', color: '#c084fc', icon: 'game' },
  model: { label: 'AI models', color: '#a3e635', icon: 'model' },
  system: { label: 'System & cache', color: '#94a3b8', icon: 'system' },
  other: { label: 'Other', color: '#64748b', icon: 'other' },
};

export const cat = (k) => CATS[k] || CATS.other;

// Curated hues used to colour top-level folders in the radial chart.
export const BRANCH_HUES = [258, 192, 330, 150, 38, 212, 290, 172, 12, 96, 236, 52];

export function hashHue(name) {
  let h = 2166136261;
  for (let i = 0; i < name.length; i++) { h ^= name.charCodeAt(i); h = Math.imul(h, 16777619); }
  return BRANCH_HUES[(h >>> 0) % BRANCH_HUES.length];
}

// Plain-language name for a file kind, used in spoken row labels.
export function kindSpoken(item) {
  if (item.t === 'd') return 'folder';
  if (item.t === 'g') return 'group of smaller items';
  const c = cat(item.cat);
  const ext = item.ext ? `${item.ext} ` : '';
  return `${ext}file, ${c.label.toLowerCase()}`;
}
