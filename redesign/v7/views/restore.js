// One restore, the whole of it (#811, 2026-11-28; the restore study, #196): a
// backup comes back into a test copy beside the live app, is checked, and only
// then replaces the live data, with what it replaced kept 7 days for Undo.
// On top, the restore's state and the one action that fits; the four steps;
// the test copy to look at; the checks; what Apply changes, in plain words; and
// beside them, which backup it is. Reached from Backups, Restore, at
// #/restore/<app>.

const RESTORE_STEPS = ['Choose', 'Prepare', 'Check', 'Apply']

/** The restore of an app in the drawing: its state moves on by itself, as the server's would. */
function restoreOf(id) {
	S.restores = S.restores || {}
	if (!S.restores[id]) S.restores[id] = { state: 'preparing', at: Date.now(), by: S.me.name }
	return S.restores[id]
}
function restoreTick(id, from, to, ms) {
	setTimeout(() => {
		const x = S.restores?.[id]
		if (x && x.state === from) { x.state = to; if (to === 'applied') x.appliedAt = Date.now(); render() }
	}, ms)
}

/** What a restore brings back of an app: its databases and its folders. */
function restoredParts(a) {
	return a.parts.filter((p) => p.managed || p.diskGb || p.kind === 'cache')
}

ACT.restoreApply = (id) => {
	const a = appOf(id)
	confirmBox({
		title: 'Apply this restore to ' + a.name + '?',
		body: 'Its live data is replaced with last night’s. ' + a.name + ' is down for about 20 seconds while its parts restart. Today’s data is kept, labelled “before restore”, for 7 days: Undo puts it back.',
		cta: 'Apply',
		run: () => { restoreOf(id).state = 'applying'; restoreTick(id, 'applying', 'applied', 2600); render() },
	})
}
ACT.restoreDiscard = (id) => {
	const a = appOf(id)
	confirmBox({
		title: 'Discard the test copy?',
		body: 'The copy and its address go. ' + a.name + ' was never touched, so nothing changes for it.',
		cta: 'Discard',
		run: () => { delete S.restores[id]; toast('Test copy discarded', a.name + ' is as it was.'); go('backups') },
	})
}
ACT.restoreUndo = (id) => {
	const a = appOf(id)
	confirmBox({
		title: 'Undo this restore?',
		body: a.name + ' goes back to the data it had before the restore. Anything written since the restore is lost.',
		cta: 'Undo',
		tone: 'bad',
		run: () => { restoreOf(id).state = 'undone'; toast(a.name + ' is back on its data from before', 'Recorded in Activity.'); render() },
	})
}
ACT.restoreCopyPw = () => toast('Password copied', 'It is shown only here, once.')
ACT.restorePart = (v) => {
	const [id, pid] = v.split('|')
	const x = restoreOf(id)
	x.skip = x.skip || []
	x.skip = x.skip.includes(pid) ? x.skip.filter((p) => p !== pid) : [...x.skip, pid]
	render()
}

VIEWS.restore = (r) => {
	const a = appOf(r.id)
	if (!a) return VIEWS.notfound()
	const x = restoreOf(a.id)
	if (x.state === 'preparing') restoreTick(a.id, 'preparing', 'checking', 2200)
	if (x.state === 'checking') restoreTick(a.id, 'checking', 'ready', 2400)
	const parts = restoredParts(a)
	const web = a.parts.find((p) => p.public)
	const host = 'restore-' + a.id + '.kraftysprouts.app'
	const taken = S.backups.lastAt + (a.name.length % 9) * MIN
	const keptTo = (x.appliedAt || Date.now()) + 7 * DAY
	const st = {
		preparing: ['live', 'Preparing', 'Restoring last night’s data into new volumes and starting the test copy…'],
		checking: ['live', 'Checking', 'The copy is running; its checks are under way…'],
		ready: ['ok', 'Ready to look at', 'Open the copy and look around, then apply it or discard it. Nothing live has changed.'],
		applying: ['live', 'Applying', 'Taking an undo point, then moving ' + a.name + ' onto the restored data…'],
		applied: ['ok', 'Applied', a.name + ' runs on last night’s data.'],
		undone: ['mute', 'Undone', a.name + ' is back on its data from before the restore.'],
	}[x.state]
	const step = { preparing: 1, checking: 2, ready: 3, applying: 3, applied: 4, undone: 4 }[x.state]
	const copyUp = ['ready', 'applying'].includes(x.state)
	const checks = x.state === 'preparing' ? [] : [
		...parts.map((p) => [p.kind === 'cache' ? p.name + ': its keys are back' : p.managed ? p.name + ': ' + (p.kind === 'db' ? 'its tables opened and counted' : 'restored') : p.name + ': its folder is back, ' + fmtGb(p.diskGb), x.state === 'checking' && p === parts[parts.length - 1] ? 'at' : 'ok']),
		...(web ? [[web.name + ' answered /healthz on the copy', x.state === 'checking' ? 'todo' : 'ok']] : []),
	]
	const head = `<header class="row-flex" style="justify-content:space-between;align-items:flex-start;gap:14px">
		<div style="min-width:0"><h1 class="h1" style="display:flex;align-items:center;gap:12px;flex-wrap:wrap">Restore ${esc(a.name)} ${stateHTML({ tone: st[0], word: st[1] })}</h1>
			<p class="lead">From last night’s backup, ${clock(taken)}. ${x.state === 'applied' ? 'Applied after its test copy was checked.' : x.state === 'undone' ? 'Applied, then undone.' : 'Into a test copy first: nothing live changes until you apply it.'}</p></div>
		<div class="row-flex" style="gap:8px">
			${x.state === 'ready' ? `<button class="btn ghost" data-act="restoreDiscard" data-a="${a.id}">Discard</button><button class="btn primary${parts.every((p) => (x.skip || []).includes(p.id)) ? " off" : ""}" data-act="restoreApply" data-a="${a.id}">Apply</button>` : ''}
			${x.state === 'preparing' || x.state === 'checking' ? `<button class="btn ghost" data-act="restoreDiscard" data-a="${a.id}">Stop and discard</button>` : ''}
			${x.state === 'applied' ? `<button class="btn" data-act="restoreUndo" data-a="${a.id}">${ic('undo')}Undo</button>` : ''}
		</div>
	</header>`
	const steps = `<div style="margin-top:18px;max-width:520px">
		<div class="steps">${RESTORE_STEPS.map((_, i) => `<i class="${i < step ? 'done' : i === step && x.state !== 'applied' && x.state !== 'undone' ? 'at' : ''}" style="--p:55%"></i>`).join('')}</div>
		<div class="row-flex small muted" style="justify-content:space-between;margin-top:6px">${RESTORE_STEPS.map((n, i) => `<span style="${i === step || (i === 3 && step === 4) ? 'color:var(--ink);font-weight:500' : ''}">${n}</span>`).join('')}</div>
		<p class="small muted" style="margin-top:8px">${esc(st[2])}</p>
	</div>`
	const applied = x.state === 'applied' ? `<div class="sugg" style="margin-top:18px;background:var(--ok-soft)">${ic('okc', 'ok-t')}<div class="w"><b>${esc(a.name)} runs on last night’s data</b><span>What it replaced is kept, labelled “before restore”, until ${when(keptTo)}. Undo puts it back.</span></div></div>` : ''
	const copy = `<section class="sec" style="margin-top:28px"><h2 class="h2">The test copy ${hint('A copy of ' + a.name + ' on the restored data, beside the live one, at its own address. It is removed when you apply or discard.')}</h2>
		${copyUp ? `<div class="lines" style="margin-top:6px">
			<div class="line">${ic('globe', 'muted')}<div style="flex:1;min-width:0"><b class="mono" style="font-weight:500">${host}</b><p class="small muted">Behind a password, so only you see it</p></div><button class="btn sm" data-act="openSite" data-a="${host}">Open ${ic('external', 'sm')}</button></div>
			<div class="line">${ic('lock', 'muted')}<div style="flex:1;min-width:0"><span class="small muted">User</span> <b class="mono" style="font-weight:500">restore</b> <span class="small muted" style="margin-left:10px">Password</span> <b class="mono" style="font-weight:500">vk7-quill-amber-42</b><p class="small muted">Shown once, here. It goes with the copy.</p></div><button class="btn ghost sm" data-act="restoreCopyPw">${ic('copy')}Copy</button></div>
		</div>` : `<p class="muted" style="margin-top:8px">${x.state === 'preparing' || x.state === 'checking' ? 'It opens here once it is running.' : 'Removed: the restore is ' + (x.state === 'applied' ? 'applied' : 'undone') + '.'}</p>`}
	</section>`
	const checkList = `<section class="sec"><h2 class="h2">Checks ${checks.length ? `<span class="sub num">${checks.filter((c) => c[1] === 'ok').length} of ${checks.length}</span>` : ''}</h2>
		${checks.length ? `<div class="lines" style="margin-top:6px">${checks.map(([t, s]) => `<div class="line" style="min-height:42px">${s === 'ok' ? ic('okc', 'ok-t') : s === 'at' ? ic('spin', 'spin brand-t') : ic('minus', 'muted')}<span style="flex:1;${s === 'todo' ? 'color:var(--ink-3)' : ''}">${esc(t)}</span></div>`).join('')}</div>` : '<p class="muted" style="margin-top:8px">They run once the copy is up.</p>'}
	</section>`
	// ServerAvatar's "What to put back": only the ticked parts are replaced (all, to start).
	const skip = x.skip || []
	const chosen = parts.filter((p) => !skip.includes(p.id))
	const plan = `<section class="sec"><h2 class="h2">What to put back ${hint('Each part comes back from the same night. Untick one to keep its live data, for example to put back only a database.')}</h2>
		<div style="margin-top:4px">${parts.map((p) => {
			const on = !skip.includes(p.id)
			return `<div class="todo"><button class="tick ${on ? 'on' : ''}" data-act="restorePart" data-a="${a.id}|${p.id}" role="checkbox" aria-checked="${on}" aria-label="Put back ${esc(p.name)}">${ic('check')}</button><div style="flex:1;min-width:0"><p class="tt">${esc(p.name)}</p><p class="small muted">${p.kind === 'cache' ? 'Its keys' + (on ? ' become last night’s' : ' stay as they are now') : (p.managed ? 'Its data' : 'Its folder, ' + fmtGb(p.diskGb) + ',') + (on ? ' becomes last night’s' : ' stays as it is now')}</p></div></div>`
		}).join('')}</div>
	</section>
	<section class="sec"><h2 class="h2">What Apply changes</h2>
		<div class="lines" style="margin-top:6px">
			<div class="kv"><span>Replaced</span><span>${chosen.length ? esc(chosen.map((p) => p.name).join(', ')) + ': their data becomes last night’s' : 'Nothing: tick a part above'}</span></div>
			<div class="kv"><span>Left alone</span><span>Its code, variables, addresses and settings</span></div>
			<div class="kv"><span>Down</span><span>About 20 seconds, while its parts restart</span></div>
			<div class="kv"><span>Kept for Undo</span><span>Today’s data, labelled “before restore”, 7 days</span></div>
		</div>
		<p class="small muted" style="margin-top:8px">Anything written to ${esc(a.name)} between the backup at ${clock(taken)} and Apply is not in the backup. Look at the copy first.</p>
	</section>`
	const side = `<aside class="side-col">
		<div class="blk"><p class="lbl">Backup</p><p class="val">Last night, ${clock(taken)}</p><p class="note">From ${esc(S.backups.store)}, ${fmtMb(sum(a.parts, (p) => p.diskGb || 0) * 180)}</p></div>
		<div class="blk"><p class="lbl">What comes back</p><p class="val">${esc(parts.map((p) => p.name).join(', '))}</p><p class="note">Each part from the same night</p></div>
		<div class="blk"><p class="lbl">Started</p><p class="val">${esc(x.by)}, ${clock(x.at)}</p><p class="note">Recorded in Activity</p></div>
		<div class="blk"><button class="btn ghost sm ai" data-act="ask" data-a="What does restoring ${esc(a.name)} change?">${ic('sparkle')}Ask about restoring</button></div>
	</aside>`
	return `${head}${steps}${applied}<div class="cols" style="margin-top:6px"><div style="min-width:0">${copy}${checkList}${x.state === 'ready' || x.state === 'applying' ? plan : ''}</div>${side}</div>`
}
