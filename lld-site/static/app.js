// ---- State ----
const state = {
  questions: [],
  refs: [],
  current: null,       // QuestionDetail
  activeTab: null,     // relPath or '__code__' or '__ref:filename__'
  codeFile: null,      // relPath of active code file
  highlights: loadHighlights(),
  statuses: loadStatuses(),
};

// ---- Persistence ----
function loadHighlights() {
  try { return JSON.parse(localStorage.getItem('lld-highlights') || '{}'); } catch { return {}; }
}
function saveHighlights() {
  localStorage.setItem('lld-highlights', JSON.stringify(state.highlights));
}
function loadStatuses() {
  try { return JSON.parse(localStorage.getItem('lld-statuses') || '{}'); } catch { return {}; }
}
function saveStatuses() {
  localStorage.setItem('lld-statuses', JSON.stringify(state.statuses));
}

// ---- API ----
async function fetchJSON(url) {
  const r = await fetch(url);
  if (!r.ok) throw new Error(`${r.status} ${r.statusText}`);
  return r.json();
}
async function fetchText(url) {
  const r = await fetch(url);
  if (!r.ok) throw new Error(`${r.status} ${r.statusText}`);
  return r.text();
}

// ---- Init ----
async function init() {
  setupMarkdown();
  setupHighlightToolbar();
  setupSidebarToggle();

  const [questions, refs] = await Promise.all([
    fetchJSON('/api/questions').catch(() => []),
    fetchJSON('/api/references').catch(() => []),
  ]);

  state.questions = questions;
  state.refs = refs;
  renderSidebar();

  document.getElementById('search').addEventListener('input', () => renderSidebar());

  document.getElementById('status-select').addEventListener('change', e => {
    if (!state.current) return;
    state.statuses[state.current.id] = e.target.value;
    saveStatuses();
    renderSidebar();
  });
}

function setupSidebarToggle() {
  const app = document.getElementById('app');
  const hidden = localStorage.getItem('lld-sidebar-hidden') === '1';
  if (hidden) app.classList.add('sidebar-hidden');

  document.getElementById('sidebar-toggle').addEventListener('click', () => {
    app.classList.add('sidebar-hidden');
    localStorage.setItem('lld-sidebar-hidden', '1');
  });
  document.getElementById('sidebar-open').addEventListener('click', () => {
    app.classList.remove('sidebar-hidden');
    localStorage.setItem('lld-sidebar-hidden', '0');
  });
}

// ---- Markdown configuration ----
function setupMarkdown() {
  const renderer = new marked.Renderer();

  renderer.code = function(codeOrToken, langArg) {
    // marked v5+ passes a token object; older versions pass (codeString, lang)
    const isToken = codeOrToken !== null && typeof codeOrToken === 'object';
    const raw  = isToken ? (codeOrToken.text || '') : (codeOrToken || '');
    const lang = isToken ? (codeOrToken.lang || '') : (langArg || '');

    if (lang === 'mermaid') {
      // HTML-encode so the browser treats it as text; mermaid reads textContent and renders SVG
      const escaped = raw.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;');
      return `<div class="mermaid-wrap"><div class="mermaid">${escaped}</div></div>`;
    }
    let content;
    if (lang === 'go' || lang === 'golang') {
      content = hljs.highlight(raw, { language: 'go' }).value;
    } else {
      content = raw.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;');
    }
    const id = 'blk-' + Math.random().toString(36).slice(2);
    return `<pre id="${id}"><button class="md-copy-btn" onclick="mdCopy('${id}',this)">Copy</button><code class="${lang === 'go' || lang === 'golang' ? 'hljs language-go' : 'nohighlight'}">${content}</code></pre>`;
  };

  marked.use({
    renderer,
    gfm: true,
    breaks: false,
  });
}

window.mdCopy = function(blockId, btn) {
  const pre = document.getElementById(blockId);
  if (!pre) return;
  const text = pre.querySelector('code').innerText;
  navigator.clipboard.writeText(text).then(() => {
    btn.textContent = 'Copied!';
    btn.classList.add('copied');
    setTimeout(() => { btn.textContent = 'Copy'; btn.classList.remove('copied'); }, 2000);
  });
};

// ---- Sidebar ----
const STATUS_EMOJI = { studying: '📖', done: '✅', review: '🔄' };

function renderSidebar() {
  const list = document.getElementById('question-list');
  const refList = document.getElementById('ref-list');
  const refLabel = document.getElementById('ref-label');
  const filter = document.getElementById('search').value.toLowerCase();

  list.innerHTML = '';
  for (const q of state.questions) {
    if (filter && !q.name.toLowerCase().includes(filter)) continue;
    list.appendChild(makeSidebarItem(q.name, state.current?.id === q.id,
      STATUS_EMOJI[state.statuses[q.id]] || '', () => loadQuestion(q.id)));
  }

  refList.innerHTML = '';
  if (state.refs.length) {
    refLabel.style.display = '';
    for (const ref of state.refs) {
      if (filter && !ref.name.toLowerCase().includes(filter)) continue;
      const label = ref.name.replace(/\.md$/, '').replace(/_/g, ' ');
      const key = '__ref:' + ref.relPath;
      refList.appendChild(makeSidebarItem(label, state.activeTab === key, '',
        () => loadReference(ref)));
    }
  } else {
    refLabel.style.display = 'none';
  }
}

function makeSidebarItem(label, active, badge, onClick) {
  const el = document.createElement('div');
  el.className = 'q-item' + (active ? ' active' : '');
  el.innerHTML = `<span>${label}</span>${badge ? `<span class="q-status">${badge}</span>` : ''}`;
  el.addEventListener('click', onClick);
  return el;
}

// ---- Load question ----
async function loadQuestion(id) {
  let detail;
  try {
    detail = await fetchJSON(`/api/question/${id}`);
  } catch (e) {
    console.error(e);
    return;
  }
  state.current = detail;

  document.getElementById('welcome').hidden = true;
  document.getElementById('question-view').hidden = false;
  document.getElementById('question-name').textContent = detail.name;
  document.getElementById('status-select').value = state.statuses[id] || '';

  renderTabs(detail);
  renderSidebar();

  // Auto-open first doc tab
  if (detail.docs.length > 0) {
    activateTab(detail.docs[0].relPath, 'doc');
  } else if (detail.code.length > 0) {
    activateTab('__code__', 'code');
  }
}

// ---- Load reference (root-level md) ----
async function loadReference(ref) {
  state.current = null;
  const key = '__ref:' + ref.relPath;
  state.activeTab = key;

  document.getElementById('welcome').hidden = true;
  document.getElementById('question-view').hidden = false;

  const name = ref.name.replace(/\.md$/, '').replace(/_/g, ' ');
  document.getElementById('question-name').textContent = name;
  document.getElementById('status-select').value = '';
  document.getElementById('doc-tabs').innerHTML = '';

  renderSidebar();
  await showDoc(ref.relPath, key);
}

// ---- Tabs ----
function tabLabel(file) {
  if (file.type === 'whiteboard') return 'Whiteboard';
  if (file.type === 'lld')       return 'LLD';
  if (file.type === 'design')    return 'Design';
  if (file.type === 'readme')    return 'README';
  return file.name.replace(/\.md$/i, '').replace(/_/g, ' ');
}

function renderTabs(detail) {
  const tabs = document.getElementById('doc-tabs');
  tabs.innerHTML = '';

  for (const doc of detail.docs) {
    tabs.appendChild(makeTab(tabLabel(doc), doc.relPath, () => activateTab(doc.relPath, 'doc')));
  }
  if (detail.code.length > 0) {
    tabs.appendChild(makeTab('Code', '__code__', () => activateTab('__code__', 'code')));
  }
}

function makeTab(label, path, onClick) {
  const t = document.createElement('div');
  t.className = 'tab' + (state.activeTab === path ? ' active' : '');
  t.textContent = label;
  t.dataset.path = path;
  t.addEventListener('click', onClick);
  return t;
}

function setActiveTab(path) {
  state.activeTab = path;
  document.querySelectorAll('#doc-tabs .tab').forEach(t => {
    t.classList.toggle('active', t.dataset.path === path);
  });
}

function activateTab(path, type) {
  setActiveTab(path);
  if (type === 'doc') {
    showDoc(path, path);
  } else {
    showCodeView();
  }
}

// ---- Doc rendering ----
async function showDoc(relPath, hlKey) {
  const area = document.getElementById('content-area');
  area.innerHTML = '<p class="loading-msg">Loading…</p>';

  let text;
  try {
    text = await fetchText(`/api/file?path=${encodeURIComponent(relPath)}`);
  } catch (e) {
    area.innerHTML = `<p class="error-msg">Error: ${e.message}</p>`;
    return;
  }

  const html = marked.parse(text);
  const wrapper = document.createElement('div');
  wrapper.className = 'doc-content';
  wrapper.innerHTML = html;

  makeCollapsible(wrapper);
  area.innerHTML = '';
  area.appendChild(wrapper);

  const mermaidNodes = wrapper.querySelectorAll('.mermaid');
  if (mermaidNodes.length) {
    try {
      mermaid.init(undefined, mermaidNodes);
    } catch(e) {
      console.error('mermaid error:', e);
    }
  }

  applyHighlights(wrapper, hlKey);
}

// ---- Collapsible H2 sections ----
function makeCollapsible(container) {
  const h2s = Array.from(container.querySelectorAll('h2'));

  h2s.forEach((h2, idx) => {
    const body = document.createElement('div');
    body.className = 'section-body';

    let el = h2.nextElementSibling;
    const nextH2 = h2s[idx + 1] || null;

    while (el && el !== nextH2) {
      const next = el.nextElementSibling;
      body.appendChild(el);
      el = next;
    }

    if (body.children.length === 0) return;

    h2.after(body);

    const btn = document.createElement('button');
    btn.className = 'section-toggle';
    btn.textContent = '▼';
    btn.title = 'Collapse section';
    btn.addEventListener('click', () => {
      const isCollapsed = body.classList.toggle('collapsed');
      btn.textContent = isCollapsed ? '▶' : '▼';
    });
    h2.prepend(btn);
  });
}

// ---- Code view ----
async function showCodeView() {
  const area = document.getElementById('content-area');
  const detail = state.current;

  const view = document.createElement('div');
  view.className = 'code-view';

  // Chips bar
  const chipsBar = document.createElement('div');
  chipsBar.className = 'code-chips-bar';

  const srcFiles = detail.code.filter(f => f.type === 'code');
  const testFiles = detail.code.filter(f => f.type === 'test');

  const allFiles = [...srcFiles, ...testFiles];

  allFiles.forEach(f => {
    const chip = document.createElement('button');
    chip.className = 'code-chip' + (f.type === 'test' ? ' test-chip' : '');
    chip.textContent = f.name;
    chip.title = f.name;
    chip.dataset.path = f.relPath;
    chip.addEventListener('click', () => loadCodeFile(f, chipsBar));
    chipsBar.appendChild(chip);
  });

  // Code panel
  const panel = document.createElement('div');
  panel.className = 'code-panel';
  panel.id = 'code-panel';

  view.appendChild(chipsBar);
  view.appendChild(panel);
  area.innerHTML = '';
  area.appendChild(view);

  // Load first file
  if (allFiles.length > 0) {
    loadCodeFile(allFiles[0], chipsBar);
  }
}

async function loadCodeFile(file, chipsBar) {
  state.codeFile = file.relPath;

  // Update chips
  chipsBar.querySelectorAll('.code-chip').forEach(c => {
    c.classList.toggle('active', c.dataset.path === file.relPath);
  });

  const panel = document.getElementById('code-panel');
  if (!panel) return;
  panel.innerHTML = '<pre><code class="loading-msg">Loading…</code></pre>';

  let text;
  try {
    text = await fetchText(`/api/file?path=${encodeURIComponent(file.relPath)}`);
  } catch (e) {
    panel.innerHTML = `<pre><code class="error-msg">Error: ${e.message}</code></pre>`;
    return;
  }

  const highlighted = hljs.highlight(text, { language: 'go' }).value;

  const copyBtn = document.createElement('button');
  copyBtn.className = 'code-copy-btn';
  copyBtn.textContent = 'Copy';
  copyBtn.addEventListener('click', () => {
    navigator.clipboard.writeText(text).then(() => {
      copyBtn.textContent = 'Copied!';
      copyBtn.classList.add('copied');
      setTimeout(() => { copyBtn.textContent = 'Copy'; copyBtn.classList.remove('copied'); }, 2000);
    });
  });

  const pre = document.createElement('pre');
  const code = document.createElement('code');
  code.className = 'hljs language-go';
  code.innerHTML = highlighted;
  pre.appendChild(code);

  panel.innerHTML = '';
  panel.appendChild(copyBtn);
  panel.appendChild(pre);
}

// ---- Highlight toolbar ----
// pendingSelection holds the saved text + a cloned range so we can use
// surroundContents() reliably even after the native selection is gone.
let pendingSelection = null;

function setupHighlightToolbar() {
  const toolbar = document.getElementById('hl-toolbar');

  document.addEventListener('mouseup', e => {
    if (toolbar.contains(e.target)) return;

    const sel = window.getSelection();
    if (!sel || sel.isCollapsed || sel.rangeCount === 0) {
      toolbar.style.display = 'none';
      return;
    }

    const text = sel.toString().trim();
    if (!text || text.length < 2) {
      toolbar.style.display = 'none';
      return;
    }

    // Only trigger inside the markdown doc area
    const range = sel.getRangeAt(0);
    const docContent = document.querySelector('.doc-content');
    if (!docContent || !docContent.contains(range.commonAncestorContainer)) {
      toolbar.style.display = 'none';
      return;
    }

    // Save BOTH the text and a cloned range (ranges go stale after DOM changes)
    pendingSelection = { text, range: range.cloneRange() };

    // position: fixed → use viewport coords only, never add scrollY
    const rect = range.getBoundingClientRect();
    const toolbarW = 160;
    const x = Math.max(8, Math.min(window.innerWidth - toolbarW - 8, rect.left + rect.width / 2 - toolbarW / 2));
    // Show above selection; if too close to top of viewport show below instead
    const y = rect.top > 54 ? rect.top - 48 : rect.bottom + 8;

    toolbar.style.left = `${x}px`;
    toolbar.style.top = `${y}px`;
    toolbar.style.display = 'flex';
  });

  // Hide toolbar when clicking outside it
  document.addEventListener('mousedown', e => {
    if (!toolbar.contains(e.target)) {
      toolbar.style.display = 'none';
      pendingSelection = null;
    }
  });

  // Color buttons
  toolbar.querySelectorAll('.hl-btn').forEach(btn => {
    // preventDefault keeps the text selection alive when clicking the button
    btn.addEventListener('mousedown', e => e.preventDefault());
    btn.addEventListener('click', () => {
      if (!pendingSelection) return;
      const color = btn.dataset.color;
      applyHighlightNow(pendingSelection, color);
      window.getSelection()?.removeAllRanges();
      toolbar.style.display = 'none';
      pendingSelection = null;
    });
  });

  // Erase button
  const eraseBtn = toolbar.querySelector('.hl-erase');
  eraseBtn.addEventListener('mousedown', e => e.preventDefault());
  eraseBtn.addEventListener('click', () => {
    if (!pendingSelection) return;
    removeHighlightByText(pendingSelection.text);
    window.getSelection()?.removeAllRanges();
    toolbar.style.display = 'none';
    pendingSelection = null;
  });
}

function hlKey() {
  return state.activeTab || '';
}

// Apply a highlight immediately via surroundContents (uses the live range),
// then persist the text+color to localStorage for future page loads.
function applyHighlightNow({ text, range }, color) {
  const key = hlKey();

  // --- DOM application ---
  const span = document.createElement('span');
  span.className = `hl hl-${color}`;
  span.title = 'Alt+click to remove';
  attachRemoveListener(span, text);

  try {
    // surroundContents works when selection is within a single element.
    // It's the most reliable immediate method.
    range.surroundContents(span);
  } catch {
    // Falls here when selection crosses element boundaries (e.g. bold+normal text).
    // Fall back to text-node walk.
    const container = document.querySelector('.doc-content');
    if (container) paintHighlightInDOM(container, text, color);
  }

  // --- Persist ---
  if (!key) return;
  if (!state.highlights[key]) state.highlights[key] = [];
  const existing = state.highlights[key].find(h => h.text === text);
  if (existing) {
    existing.color = color;
  } else {
    state.highlights[key].push({ text, color });
  }
  saveHighlights();
}

function removeHighlightByText(text) {
  const key = hlKey();
  if (key && state.highlights[key]) {
    state.highlights[key] = state.highlights[key].filter(h => h.text !== text);
    saveHighlights();
  }
  document.querySelectorAll('.doc-content .hl').forEach(span => {
    if (span.textContent.trim() === text) unwrapSpan(span);
  });
}

// Re-apply saved highlights after the doc re-renders (tab switch / page load).
function applyHighlights(container, key) {
  const list = state.highlights[key] || [];
  for (const { text, color } of list) {
    paintHighlightInDOM(container, text, color);
  }
}

// Walk all text nodes outside PRE/CODE and wrap the first match.
// Normalises whitespace so multi-line selections (which get trimmed) still match.
function paintHighlightInDOM(container, searchText, color) {
  if (!searchText) return;

  const walker = document.createTreeWalker(container, NodeFilter.SHOW_TEXT, {
    acceptNode(node) {
      let p = node.parentElement;
      while (p && p !== container) {
        if (['CODE', 'PRE', 'SCRIPT', 'STYLE'].includes(p.tagName) ||
            p.classList?.contains('hl')) {
          return NodeFilter.FILTER_REJECT;
        }
        p = p.parentElement;
      }
      return NodeFilter.FILTER_ACCEPT;
    },
  });

  const nodes = [];
  let n;
  while ((n = walker.nextNode())) nodes.push(n);

  // Build a concatenated text map so we can find text that spans multiple nodes
  let combined = '';
  const offsets = []; // offsets[i] = start index of nodes[i] in combined
  for (const node of nodes) {
    offsets.push(combined.length);
    combined += node.textContent;
  }

  const idx = combined.indexOf(searchText);
  if (idx === -1) return;

  const end = idx + searchText.length;

  // Find which nodes are covered
  const startNodeIdx = offsets.findLastIndex(o => o <= idx);
  const endNodeIdx   = offsets.findLastIndex(o => o < end);

  if (startNodeIdx === endNodeIdx) {
    // Simple case: entirely within one text node
    const node = nodes[startNodeIdx];
    const localIdx = idx - offsets[startNodeIdx];
    const before = node.textContent.slice(0, localIdx);
    const match  = node.textContent.slice(localIdx, localIdx + searchText.length);
    const after  = node.textContent.slice(localIdx + searchText.length);

    const span = document.createElement('span');
    span.className = `hl hl-${color}`;
    span.textContent = match;
    span.title = 'Alt+click to remove';
    attachRemoveListener(span, searchText);

    const frag = document.createDocumentFragment();
    if (before) frag.appendChild(document.createTextNode(before));
    frag.appendChild(span);
    if (after)  frag.appendChild(document.createTextNode(after));
    node.parentNode.replaceChild(frag, node);
  } else {
    // Cross-node case: use a Range and surroundContents
    try {
      const range = document.createRange();
      const startNode = nodes[startNodeIdx];
      const endNode   = nodes[endNodeIdx];
      range.setStart(startNode, idx - offsets[startNodeIdx]);
      range.setEnd(endNode, end - offsets[endNodeIdx]);

      const span = document.createElement('span');
      span.className = `hl hl-${color}`;
      span.title = 'Alt+click to remove';
      attachRemoveListener(span, searchText);
      range.surroundContents(span);
    } catch {
      // If still crosses element boundaries, skip silently
    }
  }
}

function attachRemoveListener(span, text) {
  span.addEventListener('click', e => {
    if (e.altKey) removeHighlightByText(text);
  });
}

function unwrapSpan(span) {
  const parent = span.parentNode;
  if (!parent) return;
  while (span.firstChild) parent.insertBefore(span.firstChild, span);
  parent.removeChild(span);
}

// Array.findLastIndex polyfill for older Safari
if (!Array.prototype.findLastIndex) {
  Array.prototype.findLastIndex = function(fn) {
    for (let i = this.length - 1; i >= 0; i--) {
      if (fn(this[i], i, this)) return i;
    }
    return -1;
  };
}

// ---- Boot ----
document.addEventListener('DOMContentLoaded', init);
