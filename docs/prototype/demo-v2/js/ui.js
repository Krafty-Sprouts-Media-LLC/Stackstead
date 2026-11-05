/* =========================================================================
 * Stackstead demo v2: shared UI building blocks.
 * Rule: colour only ever means state (ok / warn / err / idle / run), and
 * state is always a dot plus a word, never colour alone.
 * ========================================================================= */
window.UI = (function () {
  const $ = (s, r = document) => r.querySelector(s);
  const $$ = (s, r = document) => Array.from(r.querySelectorAll(s));
  const esc = s => String(s ?? '').replace(/[&<>"']/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));

  /* ---------- Class tokens ---------- */
  const K = {
    page: 'mx-auto w-full max-w-[1400px] px-4 py-6 md:px-8',
    pageForm: 'mx-auto w-full max-w-[1100px] px-4 py-6 md:px-8',
    card: 'rounded-lg border border-zinc-200 bg-white dark:border-zinc-800 dark:bg-zinc-900',
    cardHead: 'flex items-center justify-between gap-3 border-b border-zinc-200 px-4 py-2.5 dark:border-zinc-800',
    h1: 'text-xl font-semibold tracking-tight md:text-2xl',
    h2: 'text-sm font-semibold',
    muted: 'text-zinc-500 dark:text-zinc-400',
    mono: 'font-mono text-[12px]',
    btn: 'inline-flex h-8 items-center justify-center gap-1.5 whitespace-nowrap rounded-md border border-zinc-300 bg-white px-3 text-[13px] font-medium text-zinc-800 shadow-xs transition hover:bg-zinc-50 active:translate-y-px disabled:pointer-events-none disabled:opacity-40 dark:border-zinc-700 dark:bg-zinc-900 dark:text-zinc-100 dark:hover:bg-zinc-800',
    btnPrimary: 'inline-flex h-8 items-center justify-center gap-1.5 whitespace-nowrap rounded-md bg-zinc-900 px-3 text-[13px] font-medium text-white transition hover:bg-zinc-700 active:translate-y-px disabled:pointer-events-none disabled:opacity-40 dark:bg-zinc-100 dark:text-zinc-900 dark:hover:bg-white',
    btnAccent: 'inline-flex h-8 items-center justify-center gap-1.5 whitespace-nowrap rounded-md bg-accent-600 px-3 text-[13px] font-medium text-white transition hover:bg-accent-700 active:translate-y-px disabled:opacity-40',
    btnGhost: 'inline-flex h-8 items-center justify-center gap-1.5 whitespace-nowrap rounded-md px-2.5 text-[13px] font-medium text-zinc-600 transition hover:bg-zinc-100 hover:text-zinc-900 dark:text-zinc-400 dark:hover:bg-zinc-800 dark:hover:text-zinc-100',
    btnDanger: 'inline-flex h-8 items-center justify-center gap-1.5 whitespace-nowrap rounded-md bg-rose-600 px-3 text-[13px] font-medium text-white transition hover:bg-rose-700 active:translate-y-px disabled:pointer-events-none disabled:opacity-40',
    input: 'inp-w h-8 rounded-md border border-zinc-300 bg-white px-2.5 text-[13px] placeholder:text-zinc-500 focus:border-accent-500 focus:outline-none focus:ring-2 focus:ring-accent-500/20 dark:border-zinc-700 dark:bg-zinc-950 dark:placeholder:text-zinc-500',
    label: 'mb-1 block text-[13px] font-medium text-zinc-700 dark:text-zinc-300',
    th: 'whitespace-nowrap px-3 py-2 text-left text-[12px] font-medium text-zinc-500 dark:text-zinc-400',
    td: 'px-3 py-2 align-middle',
    link: 'font-medium text-zinc-900 underline decoration-zinc-300 underline-offset-2 hover:decoration-zinc-900 dark:text-zinc-100 dark:decoration-zinc-600 dark:hover:decoration-zinc-100',
  };

  const icon = (n, c = '') => `<i class="ph ${n} ${c}" aria-hidden="true"></i>`;

  /* ---------- Status vocabulary (5 tones) ---------- */
  const TONES = {
    ok: ['bg-emerald-500', 'text-emerald-700 dark:text-emerald-400'],
    warn: ['bg-amber-500', 'text-amber-700 dark:text-amber-400'],
    err: ['bg-rose-500', 'text-rose-700 dark:text-rose-400'],
    idle: ['bg-zinc-400', 'text-zinc-600 dark:text-zinc-400'],
    run: ['bg-accent-500 pulse-dot', 'text-accent-700 dark:text-accent-300'],
  };
  const status = (tone, label) => `<span class="inline-flex items-center gap-1.5 whitespace-nowrap text-[13px] font-medium ${TONES[tone][1]}"><span class="h-2 w-2 shrink-0 rounded-full ${TONES[tone][0]}"></span>${esc(label)}</span>`;
  const dot = tone => `<span class="inline-block h-2 w-2 shrink-0 rounded-full ${TONES[tone][0]}" aria-hidden="true"></span>`;
  const SVC = { healthy: ['ok', 'Healthy'], degraded: ['warn', 'Degraded'], failed: ['err', 'Failed'], sleeping: ['idle', 'Sleeping'], stopped: ['idle', 'Stopped'], deploying: ['run', 'Deploying'] };
  const svcStatus = s => status(...(SVC[s] || SVC.healthy));
  const svcTone = s => (SVC[s] || SVC.healthy)[0];
  const DEP = { live: ['ok', 'Live'], superseded: ['idle', 'Superseded'], failed: ['err', 'Failed'], cancelled: ['idle', 'Cancelled'], building: ['run', 'Building'], queued: ['run', 'Queued'] };
  const depStatus = s => status(...DEP[s]);
  const SEV = { outage: ['err', 'Outage'], action: ['warn', 'Action needed'], advisory: ['idle', 'Advisory'] };
  const sevStatus = s => status(...SEV[s]);

  const badge = (text, extra = '') => `<span class="inline-flex items-center gap-1 whitespace-nowrap rounded border border-zinc-200 bg-zinc-50 px-1.5 py-px text-[11px] font-medium text-zinc-600 dark:border-zinc-700 dark:bg-zinc-800 dark:text-zinc-300 ${extra}">${text}</span>`;
  const kbd = k => `<kbd class="rounded border border-zinc-300 bg-white px-1 font-mono text-[10px] text-zinc-500 dark:border-zinc-700 dark:bg-zinc-800">${k}</kbd>`;

  /* ---------- Layout pieces ---------- */
  function pageHeader({ title, desc = '', actions = '', crumb = '', meta = '' }) {
    return `<div class="mb-5 flex flex-wrap items-start justify-between gap-3">
      <div class="min-w-0">${crumb ? `<div class="mb-1 text-[13px] ${K.muted}">${crumb}</div>` : ''}
        <h1 class="${K.h1}">${title}</h1>${meta ? `<div class="mt-1.5 flex flex-wrap items-center gap-x-3 gap-y-1">${meta}</div>` : ''}
        ${desc ? `<p class="hint mt-1 max-w-[80ch] text-[13px] ${K.muted}">${desc}</p>` : ''}</div>
      ${actions ? `<div class="flex flex-wrap items-center gap-2">${actions}</div>` : ''}</div>`;
  }
  /** Plain-language verdict line: the first thing a non-expert reads on any record page. */
  function verdict(tone, text, action = '') {
    const bg = { ok: 'border-emerald-200 bg-emerald-50/60 dark:border-emerald-900/60 dark:bg-emerald-950/20', warn: 'border-amber-200 bg-amber-50/70 dark:border-amber-900/60 dark:bg-amber-950/20', err: 'border-rose-200 bg-rose-50/70 dark:border-rose-900/60 dark:bg-rose-950/20', idle: 'border-zinc-200 bg-zinc-50 dark:border-zinc-800 dark:bg-zinc-900', run: 'border-accent-200 bg-accent-50/60 dark:border-accent-900 dark:bg-accent-950/20' }[tone];
    return `<div class="mb-5 flex flex-wrap items-center gap-3 rounded-lg border px-4 py-3 ${bg}">${dot(tone)}<p class="min-w-0 flex-1 text-[13px] leading-relaxed">${text}</p>${action}</div>`;
  }
  function facts(list) {
    return `<dl class="grid grid-cols-2 gap-px overflow-hidden rounded-lg border border-zinc-200 bg-zinc-200 sm:grid-cols-3 lg:grid-cols-${Math.min(list.length, 6)} dark:border-zinc-800 dark:bg-zinc-800">
      ${list.map(([k, v, hint]) => `<div class="bg-white px-3.5 py-2.5 dark:bg-zinc-900"><dt class="text-[12px] ${K.muted}">${k}</dt><dd class="mt-0.5 truncate text-[13px] font-medium" ${hint ? `title="${esc(hint)}"` : ''}>${v}</dd></div>`).join('')}</dl>`;
  }
  function card(title, body, { actions = '', pad = true, hint = '', id = '' } = {}) {
    return `<section ${id ? `id="${id}"` : ''} class="${K.card} scroll-mt-28">${title ? `<div class="${K.cardHead}"><div class="min-w-0"><h2 class="${K.h2}">${title}</h2>${hint ? `<p class="hint mt-0.5 text-[12px] ${K.muted}">${hint}</p>` : ''}</div>${actions ? `<div class="flex shrink-0 items-center gap-1.5">${actions}</div>` : ''}</div>` : ''}<div class="${pad ? 'p-4' : ''}">${body}</div></section>`;
  }
  function table(cols, rows, { empty = 'Nothing here yet.', dense = false, rowAttr = null } = {}) {
    if (!rows.length) return `<div class="px-4 py-10 text-center text-[13px] ${K.muted}">${empty}</div>`;
    return `<div class="scroll-thin overflow-x-auto"><table class="w-full text-[13px]">
      <thead class="border-b border-zinc-200 bg-zinc-50/60 dark:border-zinc-800 dark:bg-zinc-900/60"><tr>${cols.map(c => `<th class="${K.th} ${c.cls || ''}">${c.h}</th>`).join('')}</tr></thead>
      <tbody class="divide-y divide-zinc-100 dark:divide-zinc-800">${rows.map((r, i) => `<tr class="hover:bg-zinc-50/70 dark:hover:bg-zinc-800/30" ${rowAttr ? rowAttr(r, i) : ''}>${cols.map(c => `<td class="${dense ? 'px-3 py-1.5' : K.td} ${c.cls || ''}">${c.v(r, i)}</td>`).join('')}</tr>`).join('')}</tbody></table></div>`;
  }
  function tabs(items, active, hrefFn) {
    return `<nav class="scroll-thin -mb-px flex gap-1 overflow-x-auto" aria-label="Sections">${items.map(([k, l, ic, count]) => `<a href="${hrefFn(k)}" class="flex shrink-0 items-center gap-1.5 border-b-2 px-2.5 py-2 text-[13px] font-medium ${k === active ? 'border-zinc-900 text-zinc-900 dark:border-zinc-100 dark:text-zinc-100' : 'border-transparent text-zinc-500 hover:text-zinc-800 dark:hover:text-zinc-200'}">${ic ? icon(ic, 'text-[15px]') : ''}${l}${count != null ? `<span class="rounded bg-zinc-100 px-1 text-[11px] text-zinc-600 dark:bg-zinc-800 dark:text-zinc-300">${count}</span>` : ''}</a>`).join('')}</nav>`;
  }
  function segmented(options, active, action, extra = '') {
    return `<div class="inline-flex rounded-md border border-zinc-200 bg-zinc-50 p-0.5 dark:border-zinc-800 dark:bg-zinc-900 ${extra}">${options.map(([k, l]) => `<button data-action="${action}" data-v="${k}" class="h-6 rounded px-2 text-[12px] font-medium ${k === active ? 'bg-white text-zinc-900 shadow-xs dark:bg-zinc-700 dark:text-zinc-100' : 'text-zinc-500 hover:text-zinc-800 dark:hover:text-zinc-200'}">${l}</button>`).join('')}</div>`;
  }
  const ranges = (active, action = 'range') => segmented(Object.keys(B.RANGES).map(k => [k, k]), active, action);
  const explain = (q, label = 'Explain') => `<button data-action="ask" data-q="${esc(q)}" class="inline-flex h-7 items-center gap-1 rounded-md px-2 text-[12px] font-medium text-accent-700 hover:bg-accent-50 dark:text-accent-300 dark:hover:bg-accent-950/40">${icon('ph-sparkle')}${label}</button>`;
  const hint = text => `<p class="hint mt-1 text-[12px] leading-relaxed ${K.muted}">${text}</p>`;
  function toggle(on, action = 'toggle', data = '') {
    return `<button role="switch" aria-checked="${on}" data-action="${action}" ${data} class="relative inline-flex h-5 w-9 shrink-0 items-center rounded-full transition ${on ? 'bg-zinc-900 dark:bg-zinc-100' : 'bg-zinc-300 dark:bg-zinc-700'}"><span class="inline-block h-4 w-4 rounded-full bg-white shadow transition dark:bg-zinc-900 ${on ? 'translate-x-[18px]' : 'translate-x-0.5'}"></span></button>`;
  }
  function field(label, control, help = '', id = '') {
    return `<div ${id ? `id="${id}"` : ''} class="grid gap-1 py-3 md:grid-cols-[minmax(0,240px)_1fr] md:gap-6"><div><div class="text-[13px] font-medium">${label}</div>${help ? hint(help) : ''}</div><div class="min-w-0">${control}</div></div>`;
  }
  function meter(pct, warnAt = 80, errAt = 92) {
    const c = pct >= errAt ? 'bg-rose-500' : pct >= warnAt ? 'bg-amber-500' : 'bg-zinc-800 dark:bg-zinc-300';
    return `<div class="h-1.5 w-full overflow-hidden rounded-full bg-zinc-100 dark:bg-zinc-800"><div class="h-full rounded-full ${c}" style="width:${Math.min(100, pct)}%"></div></div>`;
  }
  function empty(iconName, title, text, action = '') {
    return `<div class="flex min-h-[200px] flex-col items-center justify-center gap-2 px-6 py-10 text-center">${icon(iconName, 'text-3xl text-zinc-400')}<p class="font-medium">${title}</p><p class="max-w-md text-[13px] ${K.muted}">${text}</p>${action}</div>`;
  }
  const svcIcon = (svc, size = 'h-8 w-8 text-lg') => `<span class="grid ${size} shrink-0 place-items-center rounded-md border border-zinc-200 bg-white text-zinc-700 dark:border-zinc-700 dark:bg-zinc-800 dark:text-zinc-200">${icon((B.TYPES[svc.type] || {}).icon || 'ph-cube')}</span>`;

  /* ---------- Sparkline ---------- */
  function spark(values, tone = 'zinc', h = 28) {
    const w = 120, max = Math.max(...values, 1), min = Math.min(...values, 0);
    const pts = values.map((v, i) => `${(i / (values.length - 1) * w).toFixed(1)},${(h - 2 - ((v - min) / (max - min || 1)) * (h - 4)).toFixed(1)}`).join(' ');
    const col = { zinc: 'text-zinc-500', warn: 'text-amber-500', err: 'text-rose-500', ok: 'text-emerald-500', accent: 'text-accent-500' }[tone];
    return `<svg viewBox="0 0 ${w} ${h}" preserveAspectRatio="none" class="h-7 w-full ${col}" aria-hidden="true"><polyline points="${pts}" fill="none" stroke="currentColor" stroke-width="1.5" vector-effect="non-scaling-stroke"/></svg>`;
  }

  /* ---------- Time-series chart with hover tooltip ---------- */
  const charts = {};
  let chartSeq = 0;
  const PALETTE = ['#3753d4', '#0e9f6e', '#d97706', '#be185d', '#6b7280'];
  function niceMax(v) { if (v <= 0) return 1; const p = Math.pow(10, Math.floor(Math.log10(v))); const n = v / p; return (n <= 1 ? 1 : n <= 2 ? 2 : n <= 5 ? 5 : 10) * p; }
  /**
   * opts: { series: [{ name, values, color? }], labels, unit, max?, height?, fmt?, threshold?: { value, label } }
   */
  function chart(opts) {
    const id = 'c' + (++chartSeq);
    const h = opts.height || 150;
    const all = opts.series.flatMap(s => s.values);
    const max = opts.max ?? niceMax(Math.max(...all) * 1.1);
    const fmt = opts.fmt || (v => `${v}${opts.unit || ''}`);
    charts[id] = { ...opts, max, fmt };
    const n = opts.series[0].values.length;
    const path = vals => vals.map((v, i) => `${(i / (n - 1) * 1000).toFixed(1)},${(100 - (v / max) * 100).toFixed(2)}`).join(' ');
    const ticks = [max, max / 2, 0];
    const lbl = opts.labels || [];
    const xIdx = [0, Math.floor(n / 4), Math.floor(n / 2), Math.floor(3 * n / 4), n - 1];
    return `<div class="select-none">
      <div class="relative flex" style="height:${h}px">
        <div class="flex w-16 shrink-0 flex-col justify-between whitespace-nowrap pr-2 text-right text-[11px] text-zinc-400">${ticks.map(t => `<span>${fmt(+t.toFixed(t < 10 ? 1 : 0))}</span>`).join('')}</div>
        <div class="relative flex-1" data-chart="${id}">
          <div class="absolute inset-0 flex flex-col justify-between">${ticks.map(() => '<div class="border-t border-dashed border-zinc-200 dark:border-zinc-800"></div>').join('')}</div>
          ${opts.threshold ? `<div class="absolute inset-x-0 border-t border-rose-400/70" style="top:${100 - opts.threshold.value / max * 100}%"><span class="absolute right-0 -top-4 text-[10px] text-rose-500">${esc(opts.threshold.label)}</span></div>` : ''}
          <svg viewBox="0 0 1000 100" preserveAspectRatio="none" class="absolute inset-0 h-full w-full overflow-visible">
            ${opts.series.map((s, i) => { const c = s.color || PALETTE[i]; return `${opts.series.length === 1 ? `<polygon points="0,100 ${path(s.values)} 1000,100" fill="${c}" opacity=".08"/>` : ''}<polyline points="${path(s.values)}" fill="none" stroke="${c}" stroke-width="1.6" vector-effect="non-scaling-stroke" stroke-linejoin="round"/>`; }).join('')}
          </svg>
          <div class="chart-line"></div>
        </div>
      </div>
      <div class="ml-16 mt-1 flex justify-between gap-1 overflow-hidden whitespace-nowrap text-[11px] text-zinc-400">${xIdx.map((i, j) => `<span class="${j % 2 ? 'hidden sm:inline' : ''}">${esc(lbl[i] || '')}</span>`).join('')}</div>
      ${opts.series.length > 1 ? `<div class="ml-16 mt-2 flex flex-wrap gap-3 text-[12px]">${opts.series.map((s, i) => `<span class="inline-flex items-center gap-1.5"><span class="h-2 w-3 rounded-sm" style="background:${s.color || PALETTE[i]}"></span>${esc(s.name)}</span>`).join('')}</div>` : ''}
    </div>`;
  }
  document.addEventListener('mousemove', e => {
    const el = e.target.closest('[data-chart]');
    const tip = $('#chart-tip');
    $$('.chart-line').forEach(l => { if (!el || !el.contains(l)) l.style.display = 'none'; });
    if (!el) { tip.classList.add('hidden'); return; }
    const c = charts[el.dataset.chart]; if (!c) return;
    const r = el.getBoundingClientRect(), n = c.series[0].values.length;
    const i = Math.max(0, Math.min(n - 1, Math.round((e.clientX - r.left) / r.width * (n - 1))));
    const line = el.querySelector('.chart-line');
    line.style.display = 'block'; line.style.left = (i / (n - 1) * 100) + '%';
    tip.innerHTML = `<div class="mb-1 text-zinc-500">${esc((c.labels || [])[i] || '')}</div>${c.series.map((s, j) => `<div class="flex items-center gap-2"><span class="h-2 w-2 rounded-full" style="background:${s.color || PALETTE[j]}"></span><span class="flex-1">${esc(s.name)}</span><b class="font-mono">${esc(c.fmt(s.values[i]))}</b></div>`).join('')}`;
    tip.classList.remove('hidden');
    const tx = Math.min(window.innerWidth - tip.offsetWidth - 8, e.clientX + 14);
    tip.style.left = tx + 'px'; tip.style.top = (e.clientY + 14) + 'px';
  });

  /** A metric panel: title, current value, explanation and chart. */
  function metricPanel({ title, value, sub = '', series, labels, unit = '', max, fmt, threshold, explainQ, height }) {
    return `<div class="${K.card} p-4">
      <div class="mb-3 flex items-start justify-between gap-2"><div><div class="text-[12px] ${K.muted}">${title}</div><div class="mt-0.5 text-lg font-semibold tabular-nums">${value}</div>${sub ? `<div class="hint text-[12px] ${K.muted}">${sub}</div>` : ''}</div>${explainQ ? explain(explainQ) : ''}</div>
      ${chart({ series, labels, unit, max, fmt, threshold, height: height || 120 })}</div>`;
  }

  /* ---------- Toasts, modal, side sheet ---------- */
  function toast(text, tone = 'ok') {
    const el = document.createElement('div');
    el.className = 'fade-in pointer-events-auto flex items-start gap-2.5 rounded-lg border border-zinc-200 bg-white p-3 text-[13px] shadow-lg shadow-zinc-900/10 dark:border-zinc-700 dark:bg-zinc-900';
    el.innerHTML = `<span class="mt-1">${dot(tone)}</span><span class="flex-1">${text}</span>`;
    $('#toasts').appendChild(el);
    setTimeout(() => { el.style.transition = 'opacity .3s'; el.style.opacity = '0'; setTimeout(() => el.remove(), 300); }, 4200);
  }
  function modal(html, { wide = false } = {}) {
    $('#overlay-root').innerHTML = `<div class="fixed inset-0 z-[60] flex items-end justify-center bg-zinc-950/50 sm:items-center sm:p-6" data-action="overlay-bg">
      <div class="fade-in max-h-[92dvh] w-full ${wide ? 'sm:max-w-3xl' : 'sm:max-w-lg'} overflow-y-auto rounded-t-xl bg-white shadow-2xl sm:rounded-xl dark:bg-zinc-900" role="dialog" aria-modal="true">${html}</div></div>`;
    const f = $('#overlay-root input, #overlay-root textarea'); if (f) f.focus();
  }
  function sheet(html, { width = 'sm:w-[560px]' } = {}) {
    $('#overlay-root').innerHTML = `<div class="fixed inset-0 z-[60] bg-zinc-950/40" data-action="overlay-bg"><div class="fade-in absolute inset-y-0 right-0 flex w-full ${width} flex-col overflow-hidden border-l border-zinc-200 bg-white shadow-2xl dark:border-zinc-800 dark:bg-zinc-900" role="dialog" aria-modal="true">${html}</div></div>`;
  }
  const closeOverlay = () => { $('#overlay-root').innerHTML = ''; };
  const overlayHead = (title, sub = '') => `<div class="flex items-start gap-3 border-b border-zinc-200 px-5 py-4 dark:border-zinc-800"><div class="min-w-0 flex-1"><h2 class="font-semibold">${title}</h2>${sub ? `<p class="mt-0.5 text-[13px] ${K.muted}">${sub}</p>` : ''}</div><button data-action="overlay-close" class="${K.btnGhost} h-7 w-7 px-0" aria-label="Close">${icon('ph-x')}</button></div>`;

  /* ---------- Step runner: every action shows its steps as it runs ---------- */
  function runSteps(el, steps, delay = 650) {
    el.innerHTML = `<ol class="space-y-2">${steps.map((s, i) => `<li data-step="${i}" class="flex items-start gap-2 text-[13px] text-zinc-400">${icon('ph-circle', 'mt-0.5 text-base')}<span>${s}</span></li>`).join('')}</ol>`;
    return new Promise(res => {
      let i = 0;
      const tick = () => {
        if (i > 0) { const p = el.querySelector(`[data-step="${i - 1}"]`); p.className = 'flex items-start gap-2 text-[13px] text-zinc-700 dark:text-zinc-300'; p.querySelector('i').className = 'ph ph-check-circle mt-0.5 text-base text-emerald-500'; }
        if (i === steps.length) return res();
        const c = el.querySelector(`[data-step="${i}"]`); c.className = 'flex items-start gap-2 text-[13px] font-medium text-zinc-900 dark:text-zinc-100'; c.querySelector('i').className = 'ph ph-circle-notch mt-0.5 animate-spin text-base text-accent-500';
        i++; setTimeout(tick, delay + Math.random() * 400);
      };
      tick();
    });
  }

  return { $, $$, esc, K, icon, status, dot, svcStatus, svcTone, depStatus, sevStatus, badge, kbd, pageHeader, verdict, facts, card, table, tabs, segmented, ranges, explain, hint, toggle, field, meter, empty, svcIcon, spark, chart, metricPanel, toast, modal, sheet, closeOverlay, overlayHead, runSteps };
})();
