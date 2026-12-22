(mode, look) => {
  // The reading view: finds the article on a page and shows just that, in the person's own colours and font.
  // It builds everything piece by piece and uses its own style sheet, so strict sites allow it and no page script comes along.
  if (window.__skimRead) { if (mode !== 'check') window.__skimRead(); return { can: true, on: mode === 'check' }; }
  const size = e => e.textContent.trim().length;
  const paras = e => [...e.querySelectorAll('p')].filter(p => size(p) > 60 && !p.closest('a,nav,aside,footer,form,dialog,[role=dialog],[aria-hidden=true]') && p.checkVisibility());
  const total = e => paras(e).reduce((n, p) => n + size(p), 0);
  const find = () => {
    if (!document.body) return null;
    const score = new Map, all = paras(document.body);
    if (all.length < 3) return null;
    for (const p of all) for (let e = p.parentElement, w = 1; e && e !== document.body && w > .2; e = e.parentElement, w /= 2) score.set(e, (score.get(e) || 0) + size(p) * w);
    let best = [...score].sort((a, b) => b[1] - a[1])[0]?.[0];
    if (!best) best = document.body;
    const wide = best.closest('article,main,[role=main]'); // an article split into sections
    if (wide && wide !== best && wide.querySelectorAll('article').length < 2 && total(wide) > total(best) * 1.3) best = wide;
    return total(best) >= 700 ? best : null;
  };
  const from = find();
  if (mode === 'check' || !from) return { can: !!from, on: false };

  // The biggest heading is often the site's name, so a heading that's also in the tab's title wins.
  const full = size(from), flat = s => s.replace(/\s+/g, ' ').trim(), tab = flat(document.title);
  const heads = [...document.querySelectorAll('h1,h2')].filter(h => h.checkVisibility() && size(h)).map(h => ({ h, x: flat(h.innerText) })), h1 = heads.filter(o => o.h.tagName === 'H1');
  const title = (heads.filter(o => o.x.length > 3 && tab.startsWith(o.x)).sort((a, b) => b.x.length - a.x.length)[0] || h1.find(o => from.contains(o.h)) || h1[0])?.x || tab;
  const skip = new Set(['SCRIPT', 'STYLE', 'NOSCRIPT', 'TEMPLATE', 'SVG', 'IFRAME', 'CANVAS', 'NAV', 'ASIDE', 'FOOTER', 'FORM', 'BUTTON', 'INPUT', 'SELECT', 'TEXTAREA', 'VIDEO', 'AUDIO', 'OBJECT', 'EMBED', 'DIALOG', 'LINK', 'META']);
  const keep = new Set(['P', 'H1', 'H2', 'H3', 'H4', 'H5', 'H6', 'UL', 'OL', 'LI', 'DL', 'DT', 'DD', 'BLOCKQUOTE', 'PRE', 'CODE', 'FIGURE', 'FIGCAPTION', 'EM', 'STRONG', 'B', 'I', 'MARK', 'SUP', 'SUB', 'BR', 'HR', 'TABLE', 'THEAD', 'TBODY', 'TFOOT', 'TR', 'TD', 'TH', 'CAPTION', 'DIV']);
  const box = new Set(['DIV', 'SECTION', 'ARTICLE', 'MAIN', 'HEADER', 'DETAILS', 'SUMMARY', 'ADDRESS']);
  const inline = new Set(['A', 'EM', 'STRONG', 'B', 'I', 'MARK', 'SUP', 'SUB', 'CODE']);
  const junk = /(^|[\s_-])(share|sharing|social|related|newsletter|promo|advert|ads?|sidebar|comments?|cookie|breadcrumbs?|toolbar)([\s_-]|$)/i;
  const web = u => /^https?:/i.test(u || '') ? u : '';
  const copy = (n, into) => {
    if (n.nodeType === 3) { into.append(n.nodeValue); return; }
    if (n.nodeType !== 1) return;
    const t = n.tagName.toUpperCase();
    if (skip.has(t) || n.getAttribute('aria-hidden') === 'true' || !n.checkVisibility() && t !== 'BR') return;
    if (t === 'MATH') { into.append(n.getAttribute('alttext') || n.textContent); return; }
    if ((t === 'H1' || t === 'H2') && flat(n.innerText) === title) return;
    if (t === 'IMG') {
      const u = web(n.currentSrc) || web(n.src) || web(n.dataset.src);
      if (!u || n.naturalWidth && n.naturalWidth < 80 || n.width && n.width < 40) return;
      const i = document.createElement('img'); i.src = u; i.alt = n.alt; into.append(i); return;
    }
    if (t === 'A' && /^[#\u00b6\u00a7]$/.test(flat(n.textContent)) || n.classList.contains('mw-editsection')) return; // marks for linking to or editing a heading
    if (box.has(t) || t === 'UL') {
      const len = size(n);
      if (len < full * .3 && junk.test(n.className + ' ' + n.id)) return;
      if (box.has(t) && len && [...n.querySelectorAll('a')].reduce((s, a) => s + size(a), 0) > len * .7) return; // nothing but links
    }
    let to = into;
    if (t === 'A' && web(n.href)) { to = document.createElement('a'); to.href = n.href; }
    else if (keep.has(t) || box.has(t)) to = document.createElement(box.has(t) ? 'div' : t);
    if (t === 'TD' || t === 'TH') { to.colSpan = n.colSpan; to.rowSpan = n.rowSpan; }
    if (t === 'OL') to.start = n.start;
    for (const c of n.childNodes) copy(c, to);
    if (to !== into && (to.childNodes.length || t === 'BR' || t === 'HR')) { into.append(to); if (!inline.has(t)) into.append('\n'); } // so words in neighbouring blocks don't run together
  };
  const make = (t, x) => { const e = document.createElement(t); if (x != null) e.textContent = x; return e; };
  const body = make('div'); body.className = 'in';
  for (const c of from.childNodes) copy(c, body);
  const text = body.textContent, words = (text.match(/\S+/g) || []).length;
  const top = make('div'), shut = make('button', 'Close reading view'), about = make('span');
  top.className = 'top'; top.append(about, shut);
  // Languages written without spaces between words can't be counted this way, so no time is shown for them.
  if ((text.match(/[\u0e00-\u0eff\u3040-\u30ff\u3400-\u9fff]/g) || []).length < text.length * .1) { const m = Math.max(1, Math.round(words / 230)); about.textContent = `About ${m} ${m === 1 ? 'minute' : 'minutes'} to read, ${words.toLocaleString()} words`; }
  body.prepend(make('h1', title));

  const css = new CSSStyleSheet();
  css.replaceSync(`:host{all:initial}dialog{box-sizing:border-box;width:100%;height:100%;max-width:none;max-height:none;margin:0;border:0;padding:0;overflow:auto;outline:0;background:${look.page};color:${look.ink};font:19px/1.65 ${look.font},"Segoe UI",sans-serif;scrollbar-color:${look.line} transparent}
.top{position:sticky;top:0;display:flex;justify-content:space-between;align-items:center;gap:20px;padding:12px 24px;background:${look.page};color:${look.soft};font-size:15px}button{font:inherit;font-weight:600;color:${look.ink};background:none;border:1.5px solid ${look.line};border-radius:8px;padding:5px 14px}button:hover{border-color:${look.ink}}
.in{max-width:36em;margin:0 auto;padding:20px 24px 90px;overflow-wrap:break-word}h1{font-size:2em;line-height:1.15;letter-spacing:-.015em;margin:0 0 .8em;text-wrap:balance}h2,h3,h4{line-height:1.25;margin:1.7em 0 .5em}h2{font-size:1.4em}h3{font-size:1.15em}p,ul,ol,dl,figure,table,pre,blockquote{margin:0 0 1.1em}
a{color:${look.water};text-underline-offset:3px}img{display:block;max-width:100%;height:auto;margin:0 auto}figure{margin-left:0;margin-right:0}figcaption,caption{color:${look.soft};font-size:.82em;margin-top:.5em}blockquote{margin-left:0;padding-left:1.1em;color:${look.soft};font-style:italic}
pre{overflow:auto;background:${look.field};padding:14px 16px;border-radius:8px}pre,code{font:.86em/1.55 Consolas,monospace}pre code{font-size:1em}table{display:block;overflow:auto;border-collapse:collapse;font-size:.9em}td,th{border:1px solid ${look.line};padding:6px 10px;text-align:left;vertical-align:top}hr{border:0;border-top:1px solid ${look.line};margin:2em 0}:focus-visible{outline:2px solid ${look.water};outline-offset:2px}`);
  const host = make('div'), root = host.attachShadow({ mode: 'closed' }), d = make('dialog'), page = document.documentElement, was = page.style.overflow;
  root.adoptedStyleSheets = [css]; d.append(top, body); root.append(d); page.append(host);
  const done = () => { if (!window.__skimRead) return; delete window.__skimRead; host.remove(); page.style.overflow = was; };
  window.__skimRead = done; d.onclose = done; shut.onclick = done;
  page.style.overflow = 'hidden'; d.tabIndex = -1; d.showModal(); d.focus();
  return { can: true, on: true, words, title };
}
