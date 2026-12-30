import { parseANSI } from './ansi.js';
import { moveBefore } from './lists.js';

const $ = (id) => document.getElementById(id);
const wide = matchMedia('(min-width: 48rem)');
const ATTRS = ['bold', 'dim', 'italic', 'underline'];
const GIT_PARTS = ['dirty', 'branch', 'ahead', 'behind', 'staged', 'modified', 'untracked', 'stash'];
const HAS_CHILDREN = ['group', 'rotator'];
// The theme colors shown as a strip on each theme choice.
const SWATCH_KEYS = ['text', 'red', 'green', 'blue'];

let catalog;
let config;
let result;
// Path of the selected segment: [line, segment, child...].
let selected = null;
let dragged = null;
// Name of the preset the design started from; '' after an import or a shared link.
let presetName = '';

function call(name, ...args) {
  const reply = JSON.parse(window.csl[name](...args));
  if (reply.error) throw new Error(reply.error);
  return reply.ok;
}

function el(tag, props = {}, ...children) {
  const node = Object.assign(document.createElement(tag), props);
  node.append(...children);
  return node;
}

// keyed names a control so focus can return to it after its row is rebuilt.
function keyed(node, key) {
  node.dataset.key = key;
  return node;
}

// decorative returns a node hidden from assistive technology.
function decorative(node) {
  node.setAttribute('aria-hidden', 'true');
  return node;
}

// rgb turns a theme color (truecolor SGR, "38;2;r;g;b") into a CSS color, or '' for any other form.
function rgb(sgr) {
  const m = /38;2;(\d+);(\d+);(\d+)/.exec(sgr ?? '');
  return m ? `rgb(${m[1]}, ${m[2]}, ${m[3]})` : '';
}

function styleWords(segment) {
  return (segment.Style ?? '').split(/\s+/).filter(Boolean);
}

// fgOf is the text color a segment is set to, as CSS, or '' when it uses the default.
function fgOf(segment) {
  const word = styleWords(segment).find((w) => !ATTRS.includes(w) && !w.startsWith('bg:'));
  if (!word) return '';
  if (word.startsWith('#')) return word;
  return rgb(catalog.Themes[config.Theme]?.[word]);
}

// listAt returns the array holding the segment at path, and its index there.
function listAt(path) {
  const [line, ...rest] = path;
  let list = (config.Lines[line].Segments ??= []);
  for (const i of rest.slice(0, -1)) list = (list[i].Children ??= []);
  return [list, rest.at(-1)];
}

function segmentAt(path) {
  if (!path) return null;
  const [list, i] = listAt(path);
  return list[i];
}

function newSegment(type) {
  const s = { Type: type, Style: 'text' };
  if (['text', 'prefix', 'separator'].includes(type)) s.Text = '|';
  if (type === 'group') s.Children = [{ Type: 'effort', Style: 'text' }];
  if (type === 'rotator') s.Children = [{ Type: 'model', Style: 'text' }];
  return s;
}

function renderPreview() {
  const error = $('error');
  try {
    result = call('render', JSON.stringify(config), $('sample').value, Number($('width').value));
  } catch (e) {
    error.textContent = e.message;
    error.hidden = false;
    return;
  }
  error.hidden = true;
  const lines = parseANSI(result.ANSI).map((runs) => el('div', {}, ...runs.map(renderRun)));
  // Below 48rem the hero shows the same render; from 48rem the builder preview is the only one.
  const targets = wide.matches ? ['preview'] : ['preview', 'hero-preview'];
  for (const id of targets) $(id).replaceChildren(...lines.map((l) => l.cloneNode(true)));
  const known = Object.hasOwn(catalog.Themes, config.Theme);
  $('theme-note').hidden = known;
  $('theme-note').textContent = known
    ? ''
    : `Theme "${config.Theme}" is not built in: previewed with catppuccin-mocha.`;
  $('toml').textContent = result.TOML;
  $('command').textContent = `csl import '${result.Share}' --force`;
  history.replaceState(null, '', `#d=${result.Share}`);
}

function renderRun({ text, style, link }) {
  const node = el(/^https?:\/\//.test(link) ? 'a' : 'span');
  if (node.tagName === 'A') node.href = link;
  Object.assign(node.style, {
    color: style.fg ?? '',
    backgroundColor: style.bg ?? '',
    fontWeight: style.bold ? '700' : '',
    fontStyle: style.italic ? 'italic' : '',
    textDecoration: style.underline ? 'underline' : '',
    opacity: style.dim ? '0.6' : '',
  });
  // Drawn in CSS: the powerline glyph needs a Nerd Font most visitors do not have.
  text.split('\ue0b0').forEach((part, i) => {
    if (i > 0) {
      const arrow = el('span', { className: 'arrow' });
      arrow.style.backgroundColor = style.fg ?? 'currentColor';
      node.append(arrow);
    }
    node.append(part);
  });
  return node;
}

// paintPresets renders the first line of every preset in the current theme. It runs on load and on a theme change only.
function paintPresets() {
  for (const line of document.querySelectorAll('#gallery .opt-line')) {
    try {
      const cfg = { ...catalog.Presets[line.dataset.preset], Theme: config.Theme };
      const first = parseANSI(call('render', JSON.stringify(cfg), 'full', 40).ANSI)[0] ?? [];
      line.replaceChildren(...first.map(renderRun));
    } catch {
      line.textContent = 'Preview unavailable';
    }
  }
}

function chip(segment, path) {
  const key = path.join('.');
  const dot = decorative(el('span', { className: 'chip-dot' }));
  const fg = fgOf(segment);
  if (fg) dot.style.backgroundColor = fg;
  const node = el('button', {
    type: 'button',
    className: path.length > 2 ? 'chip child' : 'chip',
    draggable: true,
    onclick: () => select(path),
  }, dot, segment.Type);
  node.dataset.path = key;
  node.dataset.key = `chip-${key}`;
  node.setAttribute('aria-pressed', String(selected?.join('.') === key));
  node.ondragstart = (e) => {
    dragged = path;
    node.classList.add('dragging');
    e.dataTransfer.setData('text/plain', segment.Type);
  };
  node.ondragend = () => {
    dragged = null;
    node.classList.remove('dragging');
  };
  node.ondragover = (e) => {
    e.preventDefault();
    node.classList.add('drop-target');
  };
  node.ondragleave = () => node.classList.remove('drop-target');
  node.ondrop = (e) => {
    e.preventDefault();
    e.stopPropagation();
    node.classList.remove('drop-target');
    drop(path);
  };
  return node;
}

// renderSegments returns the chips of a list; a group keeps its children on a bracket under it.
function renderSegments(segments, prefix) {
  return (segments ?? []).flatMap((s, i) => {
    const path = [...prefix, i];
    const node = chip(s, path);
    if (!HAS_CHILDREN.includes(s.Type) && !s.Children?.length) return [node];
    return [el('span', { className: 'group' }, node, el('span', { className: 'group-kids' }, ...renderSegments(s.Children, path)))];
  });
}

// drop moves the dragged segment before target; a target of length 1 appends to that line.
function drop(target) {
  if (!dragged) return;
  const [from, i] = listAt(dragged);
  let to;
  let j;
  if (target.length === 1) {
    to = (config.Lines[target[0]].Segments ??= []);
    j = to.length;
  } else {
    [to, j] = listAt(target);
  }
  dragged = null;
  if (!moveBefore(from, i, to, j)) return;
  selected = null;
  update();
}

const openMenus = () => document.querySelectorAll('details.add[open]');

// A click outside an open add menu closes it.
document.addEventListener('click', (e) => {
  for (const menu of openMenus()) if (!menu.contains(e.target)) menu.open = false;
});

// addMenu is a disclosure button listing the segment types; Escape closes it and opening one closes the others.
function addMenu(label, key, onAdd) {
  const menu = el('details', { className: 'add' });
  const list = el('div', { className: 'add-list' }, ...catalog.Types.map((t) => el('button', {
    type: 'button',
    textContent: t,
    onclick: () => {
      menu.open = false;
      onAdd(newSegment(t));
    },
  })));
  menu.ontoggle = () => {
    if (menu.open) for (const other of openMenus()) if (other !== menu) other.open = false;
  };
  menu.onkeydown = (e) => {
    if (e.key !== 'Escape' || !menu.open) return;
    menu.open = false;
    menu.querySelector('summary').focus();
  };
  menu.append(keyed(el('summary', { className: 'btn', textContent: label }), key), list);
  return menu;
}

function renderLines() {
  const lines = config.Lines.map((line, li) => {
    const chips = el('div', { className: 'chips' }, ...renderSegments(line.Segments, [li]));
    chips.append(
      addMenu('+ segment', `add-${li}`, (s) => {
        (line.Segments ??= []).push(s);
        select([li, line.Segments.length - 1]);
      }),
    );
    const remove = keyed(el('button', {
      type: 'button',
      className: 'quiet',
      textContent: 'Remove',
      ariaLabel: `Remove line ${li + 1}`,
      onclick: () => {
        config.Lines.splice(li, 1);
        selected = null;
        update();
      },
    }), `remove-line-${li}`);
    const row = el('div', { className: 'line', role: 'group', ariaLabel: `Line ${li + 1}` },
      el('span', { className: 'line-label', textContent: `L${li + 1}` }), chips, remove);
    row.ondragover = (e) => {
      e.preventDefault();
      row.classList.add('drop-target');
    };
    row.ondragleave = () => row.classList.remove('drop-target');
    row.ondrop = (e) => {
      e.preventDefault();
      drop([li]);
    };
    return row;
  });
  $('lines').replaceChildren(...lines);
}

function field(label, control) {
  return el('label', { className: 'field' }, el('span', { textContent: label }), control);
}

// textField edits one string key; change (not input) keeps the focus while typing.
function textField(label, segment, key) {
  const input = el('input', { value: segment[key] ?? '' });
  input.onchange = () => {
    segment[key] = input.value;
    renderPreview();
  };
  return field(label, input);
}

function checkbox(label, checked, onChange) {
  const input = keyed(el('input', { type: 'checkbox', checked }), label);
  input.onchange = () => onChange(input.checked);
  return el('label', { className: 'toggle' }, input, el('span', { textContent: label }));
}

function setStyle(segment, words) {
  segment.Style = words.filter(Boolean).join(' ');
  update();
}

// colorRow lists the theme colors for the text (prefix '') or the background ('bg:') of a segment.
function colorRow(segment, title, prefix, keep) {
  const words = styleWords(segment);
  const row = el('div', { className: 'swatch-row', role: 'group', ariaLabel: `${title} colors` });
  for (const [name, sgr] of Object.entries(catalog.Themes[config.Theme] ?? {})) {
    const swatch = keyed(el('button', {
      type: 'button',
      className: 'swatch',
      title: name,
      ariaLabel: `${title} ${name}`,
      onclick: () => setStyle(segment, [...styleWords(segment).filter(keep), prefix + name]),
    }), `swatch-${title}-${name}`);
    swatch.setAttribute('aria-pressed', String(words.includes(prefix + name)));
    swatch.style.backgroundColor = rgb(sgr);
    row.append(swatch);
  }
  const custom = keyed(el('input', { type: 'color', ariaLabel: `${title} custom color`, title: `${title} custom color` }), `custom-${title}`);
  custom.onchange = () => setStyle(segment, [...styleWords(segment).filter(keep), prefix + custom.value]);
  row.append(custom);
  return row;
}

function section(title, ...nodes) {
  return el('section', { className: 'ed-group' }, el('h4', { textContent: title }), ...nodes);
}

function moveButtons() {
  const [list, i] = listAt(selected);
  const move = (step) => {
    [list[i], list[i + step]] = [list[i + step], list[i]];
    selected = [...selected.slice(0, -1), i + step];
    update();
  };
  return el('div', { className: 'row' },
    keyed(el('button', { type: 'button', textContent: 'Move left', disabled: i === 0, onclick: () => move(-1) }), 'move-left'),
    keyed(el('button', { type: 'button', textContent: 'Move right', disabled: i === list.length - 1, onclick: () => move(1) }), 'move-right'),
    keyed(el('button', {
      type: 'button',
      className: 'quiet',
      textContent: 'Remove',
      onclick: () => {
        list.splice(i, 1);
        selected = null;
        update();
      },
    }), 'remove-segment'));
}

function renderEditor() {
  const segment = segmentAt(selected);
  if (!segment) {
    $('editor').replaceChildren(el('div', { className: 'editor-empty' },
      decorative(el('span', { className: 'ghost' })),
      el('p', { className: 'empty', textContent: 'Select a segment in a line to edit its colors, text style and options.' }),
      el('p', { className: 'hint', textContent: 'Click a segment, or Tab to it and press Enter. Then use Move left and Move right to reorder it.' })));
    return;
  }
  const path = selected;
  const words = styleWords(segment);
  const attrs = el('div', { className: 'row' }, ...ATTRS.map((a) =>
    checkbox(a, words.includes(a), (on) =>
      setStyle(segment, on ? [a, ...styleWords(segment)] : styleWords(segment).filter((w) => w !== a)))));
  const isColor = (w) => !ATTRS.includes(w) && !w.startsWith('bg:');

  const nodes = [
    el('div', { className: 'editor-head' }, el('h3', { textContent: segment.Type }), moveButtons()),
    section('Colors',
      el('span', { className: 'swatch-label', textContent: 'Text' }),
      colorRow(segment, 'Text', '', (w) => !isColor(w)),
      el('span', { className: 'swatch-label', textContent: 'Background' }),
      colorRow(segment, 'Background', 'bg:', (w) => !w.startsWith('bg:'))),
    section('Text style', attrs, textField('style', segment, 'Style')),
  ];

  const options = [
    textField('format', segment, 'Format'),
    textField('label', segment, 'Label'),
    textField('icon', segment, 'Icon'),
    textField('link', segment, 'Link'),
  ];
  if (['text', 'prefix', 'separator'].includes(segment.Type)) options.push(textField('text', segment, 'Text'));
  if (/^(context|rate_)/.test(segment.Type)) options.push(textField('display', segment, 'Display'));
  if (['dir', 'output_style', 'host'].includes(segment.Type)) options.push(textField('mode', segment, 'Mode'));
  if (HAS_CHILDREN.includes(segment.Type)) {
    options.push(
      textField('open', segment, 'Open'),
      textField('close', segment, 'Close'),
      textField('separator', segment, 'Sep'),
      addMenu('+ child segment', 'add-child', (s) => {
        (segment.Children ??= []).push(s);
        select([...path, segment.Children.length - 1]);
      }),
    );
  }
  if (segment.Type === 'git') {
    const shown = segment.Show?.length ? segment.Show : ['dirty', 'branch'];
    options.push(el('span', { className: 'swatch-label', textContent: 'Git parts shown' }), el('div', { className: 'row' }, ...GIT_PARTS.map((part) => {
      const box = checkbox(part, shown.includes(part), (on) => {
        segment.Show = GIT_PARTS.filter((p) => (p === part ? on : shown.includes(p)));
        update();
      });
      // An empty list means the default parts to csl, so the last one stays checked.
      box.firstChild.disabled = shown.length === 1 && shown[0] === part;
      return box;
    })));
  }
  const priority = el('input', { type: 'number', step: '1', value: segment.Priority ?? 0 });
  priority.onchange = () => {
    segment.Priority = Math.trunc(Number(priority.value)) || 0;
    renderPreview();
  };
  options.push(
    field('priority', priority),
    el('div', { className: 'row' },
      checkbox('show when empty', Boolean(segment.ShowEmpty), (on) => {
        segment.ShowEmpty = on;
        renderPreview();
      }),
      checkbox('glue to previous', Boolean(segment.Glue), (on) => {
        segment.Glue = on;
        renderPreview();
      })),
  );
  nodes.push(section('Options', ...options));
  $('editor').replaceChildren(...nodes);
}

function select(path) {
  selected = path;
  update();
  document.querySelector(`.chip[data-path="${path.join('.')}"]`)?.focus();
}

// update redraws the builder. A focused control inside it is rebuilt, so focus goes back to the
// control with the same key, or to the selected chip when that control no longer exists.
function update() {
  const active = document.activeElement;
  const key = active && $('app').contains(active) ? active.dataset.key : undefined;
  renderLines();
  renderEditor();
  renderPreview();
  if (key === undefined) return;
  const target = document.querySelector(`[data-key="${key}"]:not(:disabled)`)
    ?? document.querySelector('.chip[aria-pressed="true"]')
    ?? $('add-line');
  target.focus();
}

// syncChoices marks the preset and theme the design comes from. A design with neither marks none.
function syncChoices() {
  for (const input of document.querySelectorAll('#gallery input')) input.checked = input.value === presetName;
  for (const input of document.querySelectorAll('#themes input')) input.checked = input.value === config.Theme;
}

// load replaces the design. preset is the name it came from, or '' for an import.
function load(next, preset = '') {
  config = next;
  config.Lines ??= [];
  presetName = preset;
  // The first segment is selected so the editor shows real controls; nothing is focused or scrolled.
  selected = config.Lines[0]?.Segments?.length ? [0, 0] : null;
  $('separator').value = config.Separator;
  update();
  syncChoices();
  paintPresets();
}

// choosePreset keeps the theme chosen before, the one the gallery tiles were painted in.
function choosePreset(name) {
  const next = structuredClone(catalog.Presets[name]);
  next.Theme = config.Theme;
  load(next, name);
}

// buildPresets makes the preset gallery once; its previews are painted by paintPresets.
function buildPresets() {
  $('gallery').replaceChildren(...Object.keys(catalog.Presets).map((name) => {
    const input = el('input', { type: 'radio', name: 'preset', value: name });
    input.onchange = () => choosePreset(name);
    const line = decorative(el('pre', { className: 'opt-line' }));
    line.dataset.preset = name;
    return el('label', { className: 'opt' }, input,
      el('span', { className: 'opt-body' },
        el('span', { className: 'opt-name' }, name, decorative(el('span', { className: 'opt-check' }))),
        line));
  }));
}

// buildThemes makes the theme choices once, each with a strip of its colors.
function buildThemes() {
  $('themes').replaceChildren(...Object.entries(catalog.Themes).map(([name, colors]) => {
    const input = el('input', { type: 'radio', name: 'theme', value: name });
    input.onchange = () => {
      config.Theme = name;
      paintPresets();
      update();
    };
    const strip = decorative(el('span', { className: 'swatches' },
      ...SWATCH_KEYS.map((k) => {
        const dot = decorative(el('span', { className: 'swatch-dot' }));
        dot.style.backgroundColor = rgb(colors[k]);
        return dot;
      })));
    return el('label', { className: 'opt theme-opt' }, input,
      el('span', { className: 'opt-body' },
        el('span', { className: 'opt-name' }, name, decorative(el('span', { className: 'opt-check' }))),
        strip));
  }));
}

function options(id, names, value) {
  $(id).replaceChildren(...names.map((n) => el('option', { value: n, textContent: n })));
  $(id).value = value;
}

// copy shows a short result on the button and the full message in the polite live region; the label is kept so a second click does not stick.
async function copy(text, button) {
  button.dataset.label ??= button.textContent;
  let label = 'Copied';
  let message = 'Copied';
  try {
    await navigator.clipboard.writeText(text);
  } catch {
    label = 'Failed';
    message = 'Copy failed: select the text';
  }
  button.textContent = label;
  $('announce').textContent = message;
  clearTimeout(button.resetTimer);
  button.resetTimer = setTimeout(() => (button.textContent = button.dataset.label), 1500);
}

function wire() {
  $('separator').oninput = () => {
    config.Separator = $('separator').value;
    renderPreview();
  };
  $('sample').onchange = renderPreview;
  $('width').oninput = () => {
    $('width-out').textContent = `${$('width').value} cols`;
    renderPreview();
  };
  $('add-line').onclick = () => {
    config.Lines.push({ Segments: [newSegment('model')] });
    update();
  };
  $('cmd-more').onclick = () => {
    const multiline = $('command').classList.toggle('multiline');
    $('cmd-more').setAttribute('aria-expanded', String(multiline));
    $('cmd-more').textContent = multiline ? 'Show one line' : 'Show full command';
  };
  $('copy-link').onclick = (e) => copy(location.href, e.currentTarget);
  for (const button of document.querySelectorAll('[data-copy]')) {
    button.onclick = () => copy($(button.dataset.copy).textContent, button);
  }
  $('import').onclick = () => {
    try {
      load(call('import', $('import-text').value));
    } catch (e) {
      $('error').textContent = e.message;
      $('error').hidden = false;
      $('error').scrollIntoView({ block: 'center' });
    }
  };
}

async function start() {
  const go = new window.Go();
  const response = await fetch('csl.wasm');
  if (!response.ok) throw new Error(`csl.wasm: ${response.status}`);
  const { instance } = await WebAssembly.instantiate(await response.arrayBuffer(), go.importObject);
  go.run(instance);

  catalog = call('catalog');
  buildPresets();
  buildThemes();
  options('sample', catalog.Samples, 'full');
  $('width-out').textContent = `${$('width').value} cols`;
  wire();

  // The sticky preview is the whole bar from 48rem and only its terminal below. Its height sets the
  // scroll offset for focused controls and the editor's top, so it is measured for whichever applies.
  const bar = document.querySelector('.preview-bar');
  const term = bar.querySelector('.terminal');
  const measure = () => document.documentElement.style.setProperty('--bar-h', `${(wide.matches ? bar : term).offsetHeight}px`);
  const sizes = new ResizeObserver(measure);
  sizes.observe(bar);
  sizes.observe(term);
  wide.onchange = () => {
    measure();
    if (config) renderPreview();
  };

  const shared = location.hash.startsWith('#d=') ? location.hash.slice(3) : '';
  let initial = structuredClone(catalog.Presets[catalog.Default]);
  let initialPreset = catalog.Default;
  let problem = '';
  if (shared) {
    try {
      initial = call('import', shared);
      initialPreset = '';
    } catch (e) {
      problem = `The link holds no valid design: ${e.message}`;
    }
  }
  load(initial, initialPreset);
  if (problem) {
    $('error').textContent = problem;
    $('error').hidden = false;
  }

  // Last step: the builder appears only once everything above has succeeded.
  $('app').hidden = false;
  // The hero preview hides at 48rem once the builder is ready; a failed start keeps it visible.
  document.querySelector('.hero').classList.add('ready');
  measure();
}

// Startup failures show in the hero preview, where the loading text was, and take the empty builder with them.
start().catch((e) => {
  const preview = $('hero-preview');
  preview.classList.add('failed');
  preview.setAttribute('role', 'alert');
  preview.textContent = `The preview could not load (${e.message}). Reload the page to try again.`;
  $('cta-builder').hidden = true;
  $('nav-builder').hidden = true;
  $('builder').hidden = true;
});
