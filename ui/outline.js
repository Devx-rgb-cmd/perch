(() => {
  // Turns a page into short plain text for an AI: headings, words, and numbered things it can use.
  const els = [], out = []; let line = '';
  const flush = () => { const t = line.replace(/\s+/g, ' ').trim(); if (t) out.push(t); line = ''; };
  const seen = e => { const s = getComputedStyle(e); return s.display !== 'none' && s.visibility !== 'hidden' && s.opacity !== '0'; };
  const name = e => (e.getAttribute('aria-label') || e.innerText || e.value || e.getAttribute('title') || e.getAttribute('alt') || e.querySelector?.('img[alt]')?.alt || e.placeholder || e.name || '').replace(/\s+/g, ' ').trim().slice(0, 120);
  const labelOf = e => (e.getAttribute('aria-label') || e.labels?.[0]?.innerText || e.placeholder || e.name || e.id || '').replace(/\s+/g, ' ').trim().slice(0, 80);
  const secret = e => e.type === 'password' || /(^|[^a-z])(cc-|card.?num|cvc|cvv|iban|ssn|passcode|one-time-code)/i.test([e.autocomplete, e.name, e.id].join(' '));
  const state = e => {
    const a = k => e.getAttribute('aria-' + k), o = [], on = a('checked') || a('pressed');
    if (on) o.push(on === 'true' ? 'on' : on === 'mixed' ? 'partly on' : 'off');
    if (a('expanded')) o.push(a('expanded') === 'true' ? 'open' : 'closed');
    if (a('selected') === 'true') o.push('selected');
    if (e.disabled || a('disabled') === 'true') o.push('disabled');
    return o.length ? ` (${o.join(', ')})` : '';
  };
  const skip = new Set(['SCRIPT', 'STYLE', 'NOSCRIPT', 'TEMPLATE', 'SVG', 'svg', 'HEAD', 'IFRAME', 'CANVAS']);
  const block = /^(P|DIV|SECTION|ARTICLE|MAIN|HEADER|FOOTER|NAV|ASIDE|UL|OL|LI|TABLE|TR|H[1-6]|BLOCKQUOTE|PRE|FORM|FIELDSET|DL|DT|DD|FIGURE|DETAILS|SUMMARY|BR|HR)$/;
  const add = (e, kind, text) => { els.push(e); line += ` [${els.length}] ${kind}${text ? ' "' + text + '"' : ''} `; };
  const walk = n => {
    if (n.nodeType === 3) { line += n.nodeValue; return; }
    if (n.nodeType !== 1 || skip.has(n.tagName) || n.getAttribute('aria-hidden') === 'true' || !seen(n)) return;
    const t = n.tagName, role = n.getAttribute('role');
    if (block.test(t)) flush();
    if (/^H[1-6]$/.test(t)) { line = '#'.repeat(+t[1]) + ' '; }
    if (t === 'LI') line = '- ';
    if (t === 'INPUT') {
      if (n.type === 'hidden') return;
      const l = labelOf(n);
      if (secret(n)) add(n, 'private box (a person has to fill this in)', l);
      else if (/checkbox|radio/.test(n.type)) add(n, (n.checked ? 'ticked ' : 'unticked ') + n.type, l);
      else if (/submit|button|image|reset/.test(n.type)) add(n, 'button' + state(n), n.value || l);
      else add(n, `box${n.value ? ' containing "' + n.value.slice(0, 60) + '"' : ''}`, l);
      return;
    }
    if (t === 'TEXTAREA' || n.isContentEditable && !n.parentElement?.isContentEditable) { add(n, 'text area', labelOf(n)); if (t === 'TEXTAREA') return; }
    if (t === 'SELECT') { add(n, `menu set to "${n.selectedOptions[0]?.text || ''}" with choices ${[...n.options].slice(0, 25).map(o => o.text.trim()).join(' | ')}`, labelOf(n)); return; }
    if (t === 'A' && n.href) { const x = name(n); if (x) add(n, 'link' + state(n), x); return; }
    if (t === 'BUTTON' || t === 'SUMMARY' || /^(button|link|tab|menuitem|menuitemradio|menuitemcheckbox|checkbox|radio|switch|option|combobox)$/.test(role || '')) { add(n, 'button' + state(n), name(n)); return; }
    if (t === 'IMG') { if (n.alt?.trim()) line += ` (picture: ${n.alt.trim().slice(0, 100)}) `; return; }
    if (t === 'TD' || t === 'TH') line += ' | ';
    for (const c of (n.shadowRoot || n).childNodes) walk(c);
    if (block.test(t)) flush();
  };
  if (document.body) walk(document.body);
  flush();
  window.__skim = els;
  const text = out.filter((l, i) => l !== out[i - 1]).join('\n');
  return { title: document.title, url: location.href, text, items: els.length };
})()
