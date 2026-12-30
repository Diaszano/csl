// Turns the SGR and OSC 8 sequences csl emits into styled text runs.
const BASE16 = [
  '#45475a', '#f38ba8', '#a6e3a1', '#f9e2af', '#89b4fa', '#f5c2e7', '#94e2d5', '#bac2de',
  '#585b70', '#f38ba8', '#a6e3a1', '#f9e2af', '#89b4fa', '#f5c2e7', '#94e2d5', '#cdd6f4',
];

export function color256(n) {
  if (n < 16) return BASE16[n];
  if (n >= 232) return `rgb(${[0, 0, 0].map(() => 8 + (n - 232) * 10).join(',')})`;
  const i = n - 16;
  const level = (v) => (v ? 55 + v * 40 : 0);
  return `rgb(${[Math.floor(i / 36), Math.floor(i / 6) % 6, i % 6].map(level).join(',')})`;
}

export function applySGR(style, params) {
  const p = params === '' ? [0] : params.split(';').map(Number);
  let s = { ...style };
  for (let i = 0; i < p.length; i++) {
    const c = p[i];
    if (c === 0) s = {};
    else if (c === 1) s.bold = true;
    else if (c === 2) s.dim = true;
    else if (c === 3) s.italic = true;
    else if (c === 4) s.underline = true;
    else if (c === 39) delete s.fg;
    else if (c === 49) delete s.bg;
    else if (c >= 30 && c <= 37) s.fg = BASE16[c - 30];
    else if (c >= 90 && c <= 97) s.fg = BASE16[c - 82];
    else if (c >= 40 && c <= 47) s.bg = BASE16[c - 40];
    else if (c >= 100 && c <= 107) s.bg = BASE16[c - 92];
    else if (c === 38 || c === 48) {
      const key = c === 38 ? 'fg' : 'bg';
      if (p[i + 1] === 2) {
        s[key] = `rgb(${p[i + 2]},${p[i + 3]},${p[i + 4]})`;
        i += 4;
      } else if (p[i + 1] === 5) {
        s[key] = color256(p[i + 2]);
        i += 2;
      }
    }
  }
  return s;
}

// parseANSI returns one array of {text, style, link} per line.
export function parseANSI(ansi) {
  const escape = /\x1b\[([0-9;]*)m|\x1b\]8;[^;]*;([^\x1b\x07]*)(?:\x1b\\|\x07)/g;
  return ansi.split('\n').map((line) => {
    const runs = [];
    let style = {};
    let link = '';
    let from = 0;
    const push = (to) => {
      if (to > from) runs.push({ text: line.slice(from, to), style, link });
    };
    for (const m of line.matchAll(escape)) {
      push(m.index);
      from = m.index + m[0].length;
      if (m[1] !== undefined) style = applySGR(style, m[1]);
      else link = m[2];
    }
    push(line.length);
    return runs;
  });
}
