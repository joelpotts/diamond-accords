// Runs inside the rendered board. Returns a flat list of layers (boxes, texts, svg shapes)
// with geometry in page coordinates and the CSS variable each colour came from.
(() => {
  const out = [];
  let nid = 0;
  const SEMANTIC = new Set(['header', 'nav', 'main', 'section', 'footer', 'ul', 'li', 'a', 'button', 'label', 'article', 'select', 'h1', 'h2', 'p']);
  const decls = (el) => {
    const m = {};
    const s = (el.getAttribute && el.getAttribute('style')) || '';
    s.split(';').forEach((d) => { const i = d.indexOf(':'); if (i > 0) m[d.slice(0, i).trim().toLowerCase()] = d.slice(i + 1).trim(); });
    return m;
  };
  const varIn = (v) => { const m = /var\(--([\w-]+)\)/.exec(v || ''); return m ? m[1] : null; };
  const firstVar = (d, props) => { for (const p of props) if (d[p] !== undefined) return varIn(d[p]); return null; };
  const inherited = (el, prop) => {
    for (let e = el; e && e.nodeType === 1; e = e.parentElement) { const d = decls(e); if (d[prop] !== undefined) return varIn(d[prop]); }
    return null;
  };
  const ctxBg = (el) => {
    for (let e = el; e && e.nodeType === 1; e = e.parentElement) {
      const cs = getComputedStyle(e); const c = cs.backgroundColor;
      if (c && c !== 'rgba(0, 0, 0, 0)' && c !== 'transparent') return { color: c, v: firstVar(decls(e), ['background', 'background-color']) };
    }
    return null;
  };
  const R = (r) => ({ x: r.left + scrollX, y: r.top + scrollY, w: r.width, h: r.height });
  const label = (el) => {
    const a = el.getAttribute('aria-label') || el.id || '';
    const t = (el.textContent || '').replace(/\s+/g, ' ').trim().slice(0, 32);
    return (el.tagName.toLowerCase() + (a ? ' ' + a : t ? ' · ' + t : '')).slice(0, 60);
  };

  function textItem(node, parentEl, pid) {
    const raw = node.data;
    if (!raw.trim()) return;
    const range = document.createRange();
    const a = raw.search(/\S/), z = raw.length - raw.split('').reverse().join('').search(/\S/);
    range.setStart(node, a); range.setEnd(node, z);
    const rects = [...range.getClientRects()].filter((r) => r.width > 0.5);
    if (!rects.length) return;
    const cs = getComputedStyle(parentEl);
    const minLeft = Math.min(...rects.map((r) => r.left));
    if (new Set(rects.map((r) => Math.round(r.top))).size > 1 && rects[0].left - minLeft > 1) {
      // inline text that starts mid-line and wraps: one layer per rendered line
      const segs = []; let cur = null;
      for (let i = a; i < z; i++) {
        const cr = document.createRange(); cr.setStart(node, i); cr.setEnd(node, i + 1);
        const rr = [...cr.getClientRects()].filter((q) => q.width > 0);
        if (!rr.length) { if (cur) cur.end = i + 1; continue; }
        const top = Math.round(rr[0].top);
        if (!cur || Math.abs(top - cur.top) > 2) { cur = { top, start: i, end: i + 1 }; segs.push(cur); } else cur.end = i + 1;
      }
      for (const sg of segs) {
        const t = raw.slice(sg.start, sg.end).replace(/\s+/g, ' ').trim();
        if (!t) continue;
        const b = raw.slice(sg.start, sg.end); const o = sg.start + b.search(/\S/), e = sg.start + b.replace(/\s+$/, '').length;
        const lr = document.createRange(); lr.setStart(node, o); lr.setEnd(node, e);
        const q = [...lr.getClientRects()].filter((r) => r.width > 0.5);
        const box = { x: Math.min(...q.map((r) => r.left)) + scrollX, y: Math.min(...q.map((r) => r.top)) + scrollY,
          w: Math.max(...q.map((r) => r.right)) - Math.min(...q.map((r) => r.left)), h: q[0].height };
        out.push({ kind: 'text', id: nid++, parent: pid, text: t, box, firstLine: { y: q[0].top + scrollY, h: q[0].height }, lines: 1,
          font: cs.fontFamily, weight: cs.fontWeight, size: parseFloat(cs.fontSize), lineHeight: cs.lineHeight,
          letterSpacing: cs.letterSpacing, transform: cs.textTransform, align: 'left', color: cs.color,
          colorVar: inherited(parentEl, 'color'), bg: ctxBg(parentEl), textShadow: cs.textShadow,
          shadowVar: inherited(parentEl, 'text-shadow'), overflow: cs.textOverflow });
      }
      return;
    }
    const xs = rects.map((r) => r.left), ys = rects.map((r) => r.top);
    const box = { x: Math.min(...xs) + scrollX, y: Math.min(...ys) + scrollY,
      w: Math.max(...rects.map((r) => r.right)) - Math.min(...xs), h: Math.max(...rects.map((r) => r.bottom)) - Math.min(...ys) };
    const tops = new Set(rects.map((r) => Math.round(r.top)));
    const ws = cs.whiteSpace.startsWith('pre') ? raw : raw.replace(/\s+/g, ' ').trim();
    out.push({ kind: 'text', id: nid++, parent: pid, text: ws, box, firstLine: { y: rects[0].top + scrollY, h: rects[0].height },
      lines: tops.size, font: cs.fontFamily, weight: cs.fontWeight, size: parseFloat(cs.fontSize), lineHeight: cs.lineHeight,
      letterSpacing: cs.letterSpacing, transform: cs.textTransform, align: cs.textAlign, color: cs.color,
      colorVar: inherited(parentEl, 'color'), bg: ctxBg(parentEl), textShadow: cs.textShadow,
      shadowVar: inherited(parentEl, 'text-shadow'), overflow: cs.textOverflow });
    let ell = parentEl;
    while (ell && ell.nodeType === 1 && getComputedStyle(ell).textOverflow !== 'ellipsis') ell = ell.parentElement;
    if (ell && ell.nodeType === 1 && ell.scrollWidth > ell.clientWidth + 1) {
      const ecs = getComputedStyle(ell), pr = ell.getBoundingClientRect();
      out[out.length - 1].clipW = pr.right - parseFloat(ecs.paddingRight) - parseFloat(ecs.borderRightWidth) - (box.x - scrollX);
    }
  }

  function svgItems(svg, pid) {
    svg.querySelectorAll('path, rect, circle, line, polygon').forEach((s) => {
      const cs = getComputedStyle(s);
      let d = s.getAttribute('d');
      if (s.tagName === 'rect') { const x = +s.getAttribute('x'), y = +s.getAttribute('y'), w = +s.getAttribute('width'), h = +s.getAttribute('height'); d = `M${x} ${y} L${x + w} ${y} L${x + w} ${y + h} L${x} ${y + h} Z`; }
      if (!d) return;
      const vb = svg.viewBox.baseVal; const scale = vb && vb.width ? svg.getBoundingClientRect().width / vb.width : 1;
      const bb = s.getBBox(); const ctm = svg.getBoundingClientRect();
      out.push({ kind: 'svgshape', id: nid++, parent: pid, d, closed: /z\s*$/i.test(d.trim()),
        rect: { x: ctm.left + scrollX + bb.x * scale, y: ctm.top + scrollY + bb.y * scale, w: bb.width * scale, h: bb.height * scale },
        fill: cs.fill, fillVar: varIn(s.getAttribute('fill')), stroke: cs.stroke, strokeVar: varIn(s.getAttribute('stroke')),
        strokeWidth: parseFloat(cs.strokeWidth) * scale, cap: cs.strokeLinecap });
    });
  }

  function walk(el, pid) {
    const cs = getComputedStyle(el);
    if (cs.display === 'none' || cs.visibility === 'hidden') return;
    const tag = el.tagName.toLowerCase();
    const r = el.getBoundingClientRect();
    // visually hidden (sr-only) labels
    if (r.width <= 1 && r.height <= 1 && tag !== 'svg') return;
    if (tag === 'svg') { svgItems(el, pid); return; }
    if (tag === 'option' || tag === 'script' || tag === 'style' || tag === 'helmet') return;
    const d = decls(el);
    const bw = ['Top', 'Right', 'Bottom', 'Left'].map((s) => ({ w: parseFloat(cs['border' + s + 'Width']) || 0, style: cs['border' + s + 'Style'], color: cs['border' + s + 'Color'] }));
    const hasBg = cs.backgroundColor !== 'rgba(0, 0, 0, 0)' || cs.backgroundImage !== 'none';
    const hasBorder = bw.some((b) => b.w > 0 && b.style !== 'none');
    const visual = hasBg || hasBorder || cs.clipPath !== 'none' || cs.filter !== 'none' || cs.boxShadow !== 'none' || cs.transform !== 'none'
      || (cs.overflowX !== 'visible' && el.scrollWidth > el.clientWidth + 1);
    let me = pid;
    if (visual || SEMANTIC.has(tag)) {
      me = nid++;
      out.push({ kind: 'box', id: me, parent: pid, tag, name: label(el), rect: R(r), w: el.offsetWidth, h: el.offsetHeight,
        bg: cs.backgroundColor, bgVar: firstVar(d, ['background', 'background-color']), bgImage: cs.backgroundImage, bgSize: cs.backgroundSize,
        bgImageRaw: d['background'] || d['background-image'] || '',
        borders: bw, borderVar: firstVar(d, ['border', 'border-top', 'border-bottom', 'border-left', 'border-right', 'border-color']),
        clip: cs.clipPath, filter: cs.filter, filterVar: varIn(d['filter']), boxShadow: cs.boxShadow, boxShadowVar: varIn(d['box-shadow']),
        transform: cs.transform, clipsContent: cs.overflowX !== 'visible',
        pad: [cs.paddingTop, cs.paddingRight, cs.paddingBottom, cs.paddingLeft].map(parseFloat), opacity: +cs.opacity });
    }
    if (tag === 'select') {
      const o = el.options[el.selectedIndex];
      out.push({ kind: 'select', id: nid++, parent: me, text: o ? o.text : '', rect: R(r), padL: parseFloat(cs.paddingLeft),
        font: cs.fontFamily, weight: cs.fontWeight, size: parseFloat(cs.fontSize), color: cs.color, colorVar: inherited(el, 'color') });
      return;
    }
    for (const c of el.childNodes) {
      if (c.nodeType === 3) textItem(c, el, me);
      else if (c.nodeType === 1) walk(c, me);
    }
  }

  const root = document.body;
  const doc = { w: document.documentElement.scrollWidth, h: document.documentElement.scrollHeight };
  // root vars (theme) if present
  let rootVars = null;
  document.querySelectorAll('[style]').forEach((e) => { if (!rootVars && /--accent\s*:/.test(e.getAttribute('style'))) rootVars = e.getAttribute('style'); });
  out.push({ kind: 'root', id: nid++, parent: null, rect: { x: 0, y: 0, w: doc.w, h: doc.h }, rootVars,
    bg: getComputedStyle(document.body).backgroundColor });
  for (const c of root.children) walk(c, 0);
  return JSON.stringify(out);
})()
