/* Stackstead demo v2: Assistant (approvals, conversations, autonomy, MCP) and the chat dock. */
(function () {
  const { esc, K, icon, dot, status, badge, card, table, verdict, pageHeader, tabs, toggle, hint, chart } = UI;
  const riskTone = { low: 'ok', medium: 'warn', high: 'err' };

  /* ---------- Approval detail (sheet) ---------- */
  B.openApproval = function (id) {
    const a = B.ws().approvals.find(x => x.id === id);
    if (!a) { UI.toast('That approval was already handled.', 'idle'); return; }
    UI.sheet(`${UI.overlayHead(esc(a.title), `Proposed by ${esc(a.by)}, ${esc(a.when)}`)}
      <div class="flex-1 space-y-4 overflow-y-auto p-5 text-[13px]">
        <div class="flex flex-wrap items-center gap-2">${status(riskTone[a.risk], 'Risk: ' + a.risk)}${a.by.includes('MCP') ? badge(icon('ph-plugs-connected') + ' MCP client') : badge(icon('ph-sparkle') + ' Assistant')}</div>
        <div><p class="font-medium">Why</p><p class="mt-0.5 text-zinc-600 dark:text-zinc-400">${esc(a.reason)}</p></div>
        ${a.diff ? `<div><p class="mb-1 font-medium">What changes</p>${table([{ h: 'Setting', v: d => esc(d[0]) }, { h: 'Now', v: d => `<span class="font-mono text-rose-700 line-through dark:text-rose-400">${esc(d[1])}</span>` }, { h: 'After', v: d => `<span class="font-mono text-emerald-700 dark:text-emerald-400">${esc(d[2])}</span>` }], a.diff)}</div>` : ''}
        ${a.steps ? `<div><p class="mb-1 font-medium">Exactly what will run</p><ol class="space-y-1">${a.steps.map((s, i) => `<li class="flex gap-2"><span class="${K.muted}">${i + 1}.</span><span class="font-mono text-[12px]">${esc(s)}</span></li>`).join('')}</ol></div>` : ''}
        <div><p class="font-medium">Effect</p><p class="mt-0.5 text-zinc-600 dark:text-zinc-400">${esc(a.effect)}</p></div>
        <div><p class="font-medium">How to undo</p><p class="mt-0.5 text-zinc-600 dark:text-zinc-400">${esc(a.undo)}</p></div>
        ${a.secret ? `<p class="rounded-md border border-zinc-200 bg-zinc-50 p-2.5 text-[12px] dark:border-zinc-700 dark:bg-zinc-800">${icon('ph-lock-simple')} ${esc(a.secret)}</p>` : ''}
        <div id="apr-run"></div>
      </div>
      <div id="apr-foot" class="flex flex-wrap justify-end gap-2 border-t border-zinc-200 px-5 py-3 dark:border-zinc-800"><button data-action="ask" data-q="${esc('Question about the proposal: ' + a.title)}" class="${K.btnGhost}">${icon('ph-chat-circle')}Ask about it</button><button data-action="approval-decline" data-id="${a.id}" class="${K.btn}">Decline</button><button data-action="approval-approve" data-id="${a.id}" class="${a.risk === 'high' ? K.btnDanger : K.btnPrimary}">Approve and run</button></div>`);
  };
  async function approve(id, el) {
    const w = B.ws(), a = w.approvals.find(x => x.id === id); if (!a) return;
    const steps = a.id === 'apr-1' ? ['Clearing build cache older than 7 days (11.2 GB)', 'Removing 9 unused images (3.4 GB)', 'Trimming system logs older than 30 days (1.1 GB)', 'edge-01 disk now 61%'] : a.id === 'apr-2' ? ['Saving a settings snapshot (undo point)', 'Applying 2 CPU, 1536 MB, 2 replicas', 'Rolling restart, one replica at a time', 'p95 back to 380 ms within 2 minutes'] : ['Snapshot of orders-db (212 MB)', 'Running 2 migrations', 'Migrations finished in 3.1 s', 'Health check passed'];
    await UI.runSteps(el, steps);
    w.approvals = w.approvals.filter(x => x.id !== id);
    if (id === 'apr-1') { w.issues = w.issues.filter(i => i.id !== 'iss-2'); const s = B.server('edge-01'); if (s) { s.disk = 61; s.status = 'ok'; } }
    if (id === 'apr-2') { w.issues = w.issues.filter(i => i.id !== 'iss-3'); const s = B.svc('booking-api'); if (s) Object.assign(s, { status: 'healthy', p95: 380, errRate: 0.2, cpu: 34, memMb: 980, memLimitMb: 1536, cpuLimit: 2, replicas: 2 }); }
    w.activity.unshift({ t: 'now', day: 'Today', actor: 'user', who: 'Kingsley', what: `approved "${a.title}" proposed by ${a.by}`, target: a.id === 'apr-1' ? 'edge-01' : 'booking-api', tag: 'Approved' });
    UI.toast(`Done: ${esc(a.title)}. Recorded in Activity with an undo point.`);
  }

  /* ---------- Assistant page ---------- */
  B.views.assistant = function (r) {
    const w = B.ws(), tab = r.parts[1] || 'approvals';
    const items = [['approvals', 'Waiting for approval', 'ph-hand', w.approvals.length], ['conversations', 'Conversations', 'ph-chats'], ['autonomy', 'What it may do alone', 'ph-sliders'], ['mcp', 'MCP clients', 'ph-plugs-connected']];
    let body = '';
    if (tab === 'approvals') body = w.approvals.length ? `<div class="grid gap-4 lg:grid-cols-2">${w.approvals.map(a => `<div class="${K.card} flex flex-col p-4"><div class="flex flex-wrap items-center gap-2">${status(riskTone[a.risk], 'Risk: ' + a.risk)}<span class="text-[12px] ${K.muted}">${esc(a.by)}, ${esc(a.when)}</span></div><p class="mt-2 font-semibold">${esc(a.title)}</p><p class="mt-1 flex-1 text-[13px] text-zinc-600 dark:text-zinc-400">${esc(a.reason)}</p><p class="mt-2 text-[13px]"><span class="font-medium">Effect:</span> ${esc(a.effect)}</p><div class="mt-3 flex gap-1.5"><button data-action="approval-open" data-id="${a.id}" class="${K.btnPrimary}">Review</button><button data-action="approval-decline" data-id="${a.id}" class="${K.btnGhost}">Decline</button></div></div>`).join('')}</div>` : card('', UI.empty('ph-check-circle', 'Nothing is waiting for you', 'When the assistant or an MCP client wants to do something risky, it appears here first.'));
    if (tab === 'conversations') body = card('', table([{ h: 'Conversation', v: c => `<b>${esc(c[0])}</b><div class="text-[12px] ${K.muted}">${esc(c[1])}</div>` }, { h: 'Started by', v: c => esc(c[2]) }, { h: 'Tools used', v: c => c[3] }, { h: 'Actions taken', v: c => c[4] }, { h: 'When', v: c => c[5] }], [['Why is booking-api slow?', 'Found CPU throttling, proposed more resources', 'Kingsley', '4 reads', '1 proposal', 'Today 10:20'], ['Prepare SMS reminders release', 'Checked migrations, requested migrate (pending)', 'Adaeze via Claude Code', '6 reads', '1 request', 'Today 10:30'], ['Automations keeps stopping', 'Auto-heal restart, found memory leak in a workflow', 'Assistant (on its own)', '3 reads', '1 restart', 'Today 09:42'], ['Write a weekly bookings query', 'SQL written and run read-only', 'Funmi', '1 read', 'None', 'Monday']]), { pad: false, hint: 'Every conversation keeps its tool calls, so you can see exactly what the assistant looked at and did.' });
    if (tab === 'autonomy') {
      const rows = [['Restart a service that stopped answering', 'safe', 'auto'], ['Retry a failed backup', 'safe', 'auto'], ['Renew certificates, clean old logs', 'safe', 'auto'], ['Prune expired backups (past retention)', 'safe', 'auto'], ['Clear build cache and unused images', 'low', 'ask'], ['Change resource limits or replicas', 'medium', 'ask'], ['Deploy, roll back, run release commands', 'medium', 'ask'], ['Run database migrations or write queries', 'high', 'ask'], ['Restore a backup over a live service', 'high', 'ask'], ['Delete anything, change domains, spend money', 'high', 'never']];
      const mode = B.state.autonomy;
      body = `<div class="mb-4 grid gap-3 md:grid-cols-3">${[['ask', 'Always ask first', 'Explains and proposes, never acts alone.'], ['balanced', 'Fix safe things, ask for the rest', 'Recommended. Safe fixes are reported in Activity.'], ['bold', 'Fix what it can, report after', 'For experienced teams. Still never deletes or spends.']].map(([k, l, d]) => `<button data-action="autonomy" data-v="${k}" class="rounded-lg border p-4 text-left ${mode === k ? 'border-zinc-900 ring-1 ring-zinc-900 dark:border-zinc-100 dark:ring-zinc-100' : 'border-zinc-200 hover:border-zinc-400 dark:border-zinc-800'}"><p class="text-[13px] font-semibold">${l}</p><p class="mt-1 text-[12px] ${K.muted}">${d}</p></button>`).join('')}</div>
        ${card('Rules per action', table([{ h: 'Action', v: x => esc(x[0]) }, { h: 'Risk', v: x => status(x[1] === 'safe' ? 'ok' : riskTone[x[1]], x[1]) }, { h: 'Assistant', v: x => { const eff = x[2] === 'never' ? 'never' : mode === 'ask' ? 'ask' : mode === 'bold' && x[1] !== 'high' ? 'auto' : x[2]; return eff === 'auto' ? status('ok', 'Does it, tells you') : eff === 'ask' ? status('warn', 'Asks first') : status('err', 'Never, only people'); } }, { h: 'MCP clients', v: x => x[2] === 'never' ? status('err', 'Never') : x[1] === 'safe' ? status('ok', 'If key allows') : status('warn', 'Asks first') }], rows), { pad: false })}
        ${hint('Secrets are never shown to the assistant or MCP clients: values are replaced with •••• before any AI sees them.')}`;
    }
    if (tab === 'mcp') body = `<div class="grid gap-5 xl:grid-cols-3"><div class="xl:col-span-2">${card('Recent MCP calls', table([{ h: 'Time', v: c => `<span class="font-mono text-[12px]">${c.t}</span>` }, { h: 'Client', v: c => `${esc(c.client)}<div class="text-[12px] ${K.muted}">${esc(c.user)}</div>` }, { h: 'Tool', v: c => `<span class="font-mono text-[12px]">${c.tool}</span>` }, { h: 'Target', v: c => esc(c.target) }, { h: 'Result', v: c => c.result.startsWith('Answered') ? status('ok', c.result) : c.result.startsWith('Waiting') ? status('warn', c.result) : status('err', c.result) }], w.mcpCalls, { empty: 'No MCP calls yet.' }), { pad: false })}</div>
      ${card('Connected clients', table([{ h: 'Key', v: t => `<b>${esc(t.name)}</b><div class="text-[12px] ${K.muted}">${esc(t.scope)}</div>` }, { h: 'Last used', v: t => esc(t.last) }], w.tokens.filter(t => t.scope.startsWith('MCP'))) + `<div class="p-3"><a href="#/settings/mcp" class="${K.btn}">Connect a client</a></div>`, { pad: false })}</div>`;
    return `<div class="${K.page}">
      ${pageHeader({ title: 'Approvals & AI', desc: 'The assistant watches your services, explains problems and proposes fixes. Anything risky, from the assistant or from MCP tools like Claude Code, waits here for a person.', actions: `<button data-action="ask" class="${K.btnPrimary}">${icon('ph-sparkle')}Open assistant</button>` })}
      <div class="mb-5 border-b border-zinc-200 dark:border-zinc-800">${tabs(items, tab, k => `#/assistant/${k}`)}</div>
      ${body}
    </div>`;
  };

  /* ---------- Chat dock ---------- */
  const SUGGEST = ['Why is booking-api slow?', 'Is everything backed up?', 'What is using disk on edge-01?', 'Write a query for bookings per day'];
  function reply(q) {
    const t = q.toLowerCase();
    if (/slow|booking-api|latency/.test(t)) return { tools: ['get_metrics booking-api, last 6 h', 'get_logs booking-api, last 1 h (secrets hidden)', 'get_deployments booking-api', 'get_server edge-01'],
      text: `Booking API has been slow since <b>09:10</b>, right after deployment <span class="font-mono">d-1049</span> "Cache availability lookups". It is not the code itself: CPU is pinned at its <b>1-core limit</b> (throttled 38% of the time) and memory is at <b>91%</b>. The new cache warm-up runs on every request until the cache fills, and there is not enough room for it.`,
      chart: 'p95', approval: 'apr-2' };
    if (/backed up|backup/.test(t)) return { tools: ['get_backup_coverage', 'get_backup_runs, last 7 days'], text: `11 of 12 services are fully backed up. <b>bakery-shop uploads</b> have failed for 9 days because the Backblaze bucket is at its 100 GB quota. I can prune 2 snapshots that are already past your retention policy (4.2 GB) and re-run the backup. This is a safe action, so it does not need approval under your current rules.`, fix: 'iss-1' };
    if (/disk|space/.test(t)) return { tools: ['get_server edge-01', 'docker_system_df edge-01'], text: 'edge-01 is at 81%. Biggest items: <b>11.2 GB build cache</b>, <b>3.4 GB images no container uses</b>, 1.1 GB old logs. Your data volumes are 38 GB and are not part of the clean-up.', approval: 'apr-1' };
    if (/investigate|deploy failed|analytics|debug/.test(t)) return { tools: ['get_deployment d-1048', 'get_logs analytics, deploy window'], text: 'The analytics update failed because a database migration (<span class="font-mono">add_goal_props</span>) needed longer than the 60-second health-check window. The old version kept running, so nobody noticed. Retrying with a 5-minute window should work. I checked: the migration finished on its own at 04:03 on the test copy.' };
    if (/dns|booking\.harbourpine/.test(t)) return { tools: ['dns_lookup booking.harbourpine.example'], text: 'The A record still points to <span class="font-mono">104.21.7.88</span> (the old host). Change it to <span class="font-mono">178.62.40.117</span>. If you connect Cloudflare in Settings, I can change it for you after you approve.' };
    if (/query|sql/.test(t)) return { tools: ['describe_table orders-db.bookings'], text: `Here is a read-only query:<pre class="mt-2 overflow-x-auto rounded-md bg-zinc-950 p-2.5 font-mono text-[12px] text-zinc-200">SELECT date_trunc('day', starts_at) AS day,
       count(*) AS bookings
FROM bookings
WHERE starts_at > now() - interval '14 days'
GROUP BY 1 ORDER BY 1;</pre>Open it in <a class="${K.link}" href="#/database/orders-db/data">orders-db, Data</a> to run it.` };
    if (/log|summar|error/.test(t)) return { tools: ['search_logs level:warn+ all services, last 1 h'], text: 'Last hour: <b>38 warnings, 6 errors</b>. Almost all come from booking-api (slow availability queries and 6 upstream timeouts). bakery-shop has a harmless PHP warning from the <span class="font-mono">woo-extra</span> plugin and blocked one password-guessing attempt. Nothing else stands out.' };
    if (/question about|proposal/.test(t)) return { tools: [], text: 'Happy to explain. The proposal only changes what is listed, takes a snapshot first, and can be undone in one click from the deployment history. Ask me anything specific about it.' };
    if (/delete|remove/.test(t)) return { tools: [], text: 'Deleting is one of the things I never do, even when asked. You can delete a service yourself from its Settings, Danger zone. A final backup is kept for 30 days.' };
    return { tools: [], text: 'I can explain anything on screen, find the cause of problems, write queries, and prepare fixes for you to approve. Try one of the suggestions below.' };
  }
  function renderDock() {
    const s = B.state, r = B.route();
    const ctx = r.page === 'service' || r.page === 'database' ? r.parts[1] : r.page === 'server' ? r.parts[1] : r.page;
    const msgs = s.chat.map((m, i) => {
      if (m.me) return `<div class="flex justify-end"><div class="max-w-[85%] rounded-lg rounded-br-sm bg-zinc-900 px-3 py-2 text-[13px] text-white dark:bg-zinc-100 dark:text-zinc-900">${esc(m.text)}</div></div>`;
      if (m.typing) return `<div class="typing flex gap-1 px-1 text-xl leading-none text-zinc-400"><span>•</span><span>•</span><span>•</span></div>`;
      const tools = m.tools && m.tools.length ? `<details class="mb-2 rounded-md border border-zinc-200 text-[12px] dark:border-zinc-700"><summary class="cursor-pointer px-2.5 py-1.5 ${K.muted}">${icon('ph-wrench')} Looked at ${m.tools.length} thing${m.tools.length > 1 ? 's' : ''} (read only)</summary><ul class="space-y-0.5 border-t border-zinc-200 px-2.5 py-1.5 font-mono dark:border-zinc-700">${m.tools.map(x => `<li>${icon('ph-check', 'text-emerald-500')} ${esc(x)}</li>`).join('')}</ul></details>` : '';
      const ch = m.chart ? `<div class="my-2 rounded-md border border-zinc-200 p-2 dark:border-zinc-700"><p class="mb-1 text-[11px] ${K.muted}">booking-api p95, last 6 h</p>${chart({ series: [{ name: 'p95', values: B.series('p95booking-api', '6h', 600, 80, 120, { dp: 0, spike: { withinMin: 85, add: 1200 } }) }], labels: B.labels('6h'), unit: ' ms', height: 90 })}</div>` : '';
      const a = m.approval ? B.ws().approvals.find(x => x.id === m.approval) : null;
      const act = a ? `<div class="mt-2 rounded-md border border-amber-300 bg-amber-50/60 p-3 dark:border-amber-800 dark:bg-amber-950/20"><div class="flex items-center gap-2">${status('warn', 'Needs your approval')}</div><p class="mt-1 text-[13px] font-medium">${esc(a.title)}</p><p class="text-[12px] ${K.muted}">${esc(a.effect)}</p><div data-dock-run="${i}" class="mt-2 flex gap-1.5"><button data-action="dock-approve" data-id="${a.id}" data-i="${i}" class="${K.btnPrimary} h-7">Approve</button><button data-action="approval-open" data-id="${a.id}" class="${K.btn} h-7">Details</button></div></div>`
        : m.approval ? `<p class="mt-2 text-[12px] text-emerald-700 dark:text-emerald-400">${icon('ph-check-circle')} Approved and done.</p>`
        : m.fix && B.ws().issues.find(x => x.id === m.fix) ? `<div class="mt-2 rounded-md border border-emerald-300 bg-emerald-50/60 p-3 dark:border-emerald-900 dark:bg-emerald-950/20">${status('ok', 'Safe action')}<p class="mt-1 text-[13px] font-medium">Prune expired snapshots and re-run the backup</p><div class="mt-2"><button data-action="issue-fix" data-id="${m.fix}" class="${K.btnPrimary} h-7">Do it</button></div></div>` : '';
      return `<div class="fade-in text-[13px] leading-relaxed text-zinc-700 dark:text-zinc-300">${tools}<div>${m.text}</div>${ch}${act}</div>`;
    }).join('');
    UI.$('#dock').innerHTML = `
      <div class="flex h-12 items-center gap-2 border-b border-zinc-200 px-3 dark:border-zinc-800">${icon('ph-sparkle', 'text-lg text-accent-600 dark:text-accent-300')}<div class="min-w-0 flex-1"><p class="text-[13px] font-semibold">Assistant</p><p class="truncate text-[11px] ${K.muted}">${{ ask: 'Always asks first', balanced: 'Fixes safe things, asks for the rest', bold: 'Fixes what it can' }[s.autonomy]}. Secrets are hidden from it.</p></div><a href="#/assistant/autonomy" class="${K.btnGhost} h-7 w-7 px-0" title="Assistant rules">${icon('ph-sliders')}</a><button data-action="dock-close" class="${K.btnGhost} h-7 w-7 px-0" aria-label="Close">${icon('ph-x')}</button></div>
      <div class="border-b border-zinc-200 px-3 py-1.5 text-[11px] ${K.muted} dark:border-zinc-800">Looking at: <span class="font-mono">${esc(ctx)}</span></div>
      <div id="dock-msgs" class="scroll-thin flex-1 space-y-4 overflow-y-auto p-3">${msgs || `<div class="pt-6 text-center"><p class="font-medium">Ask about anything on screen</p><p class="mt-1 text-[13px] ${K.muted}">It reads metrics, logs and settings, explains them in plain words, and prepares fixes for you to approve.</p></div>`}</div>
      ${s.chat.length <= 2 ? `<div class="flex flex-wrap gap-1.5 px-3 pb-2">${SUGGEST.map(x => `<button data-action="ask" data-q="${esc(x)}" class="rounded-full border border-zinc-200 px-2.5 py-1 text-[12px] hover:bg-zinc-50 dark:border-zinc-700 dark:hover:bg-zinc-800">${esc(x)}</button>`).join('')}</div>` : ''}
      <form data-form="dock" class="flex gap-2 border-t border-zinc-200 p-3 dark:border-zinc-800"><input name="q" autocomplete="off" placeholder="Ask in your own words" class="${K.input} h-9"><button class="${K.btnPrimary} h-9 w-9 px-0" aria-label="Send">${icon('ph-paper-plane-right')}</button></form>`;
    const box = UI.$('#dock-msgs'); box.scrollTop = box.scrollHeight;
  }
  function send(q) {
    B.state.chat.push({ me: true, text: q }, { typing: true }); renderDock();
    setTimeout(() => { B.state.chat.pop(); B.state.chat.push(reply(q)); renderDock(); }, 900);
  }
  B.after.push(() => { if (B.state.dockOpen) renderDock(); });

  Object.assign(B.actions, {
    ask(el) { B.state.dockOpen = true; UI.closeOverlay(); UI.$('#dock').classList.remove('translate-x-full'); renderDock(); const q = el && el.dataset && el.dataset.q; if (q) send(q); else setTimeout(() => { const i = UI.$('#dock input'); if (i) i.focus(); }, 200); },
    'dock-close'() { B.state.dockOpen = false; UI.$('#dock').classList.add('translate-x-full'); },
    'form:dock'(f) { const v = f.q.value.trim(); if (v) { f.q.value = ''; send(v); } },
    'approval-open'(el) { B.openApproval(el.dataset.id); },
    async 'approval-approve'(el) { const foot = UI.$('#apr-foot'); foot.innerHTML = ''; await approve(el.dataset.id, UI.$('#apr-run')); foot.innerHTML = `<button data-action="overlay-close-render" class="${K.btnPrimary}">Done</button>`; },
    async 'dock-approve'(el) { const box = UI.$(`[data-dock-run="${el.dataset.i}"]`); await approve(el.dataset.id, box); B.render(); renderDock(); },
    'approval-decline'(el) { const w = B.ws(); const a = w.approvals.find(x => x.id === el.dataset.id); w.approvals = w.approvals.filter(x => x.id !== el.dataset.id); w.activity.unshift({ t: 'now', day: 'Today', actor: 'user', who: 'Kingsley', what: `declined "${a.title}"`, target: 'assistant' }); UI.closeOverlay(); B.render(); UI.toast('Declined. Nothing was changed.', 'idle'); },
    autonomy(el) { B.state.autonomy = el.dataset.v; B.render(); UI.toast('Saved. The assistant follows the new rules from now on.'); },
  });
})();
