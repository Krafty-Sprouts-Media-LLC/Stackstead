// The deploy group panel, V7 (#1805). App Settings, Deploy behaviour, Deploy
// group, Change opens it beside the page. v6's panel was one long list of five
// unrelated jobs (name, image repository, parts, release step, hooks, registry
// watching) with a button for each; the thing most people open it for, "update
// this app by itself when a new image is published", sat at the bottom. This
// drawing orders it by what the person wants:
//   1. How new versions arrive: one choice (a push to GitHub, a new image, my CI)
//      and, for a new image, its repository and Watch for pattern together with
//      one Save. A sentence says what happens now.
//   2. Deploys together: the parts in plain words, the name, Leave the group.
//   3. Commands around a deploy: release step, before and after; folded when empty.
// One Save for each section, saying what it saved. Open it at
// #/app/telema/settings/deploys, then Change on the Deploy group line.

;(() => {
	const css = document.createElement('style')
	css.textContent = `
	.gpsheet { position: fixed; z-index: 60; top: 0; right: 0; bottom: 0; width: min(672px, 100vw); background: var(--bg); box-shadow: -1px 0 0 var(--line), var(--shadow); display: flex; flex-direction: column; animation: slide .24s var(--ease); }
	.gpsheet .hd { padding: 18px 20px 12px; border-bottom: 1px solid var(--line); }
	.gpsheet .bd { padding: 6px 20px 24px; overflow: auto; flex: 1; }
	.gp-sec { padding: 18px 0; border-top: 1px solid var(--line); }
	.gp-sec:first-child { border-top: 0; }
	.gp-sec > h3 { font-size: 14.5px; font-weight: 600; margin: 0 0 3px; }
	.gp-sec > .lead { font-size: 13px; color: var(--ink-3); margin: 0 0 12px; line-height: 1.45; }
	.gp-opts { display: grid; gap: 8px; }
	.gp-opt { border-radius: 11px; box-shadow: inset 0 0 0 1px var(--line-2); padding: 11px 13px; }
	.gp-opt.on { box-shadow: inset 0 0 0 1px var(--brand), var(--ring); }
	.gp-opt > button.pick:focus-visible .rad { box-shadow: 0 0 0 2px var(--brand); }
	.gp-opt > button.pick { display: flex; align-items: center; gap: 9px; width: 100%; text-align: left; font-weight: 500; }
	.gp-opt .rad { flex: none; width: 15px; height: 15px; border-radius: 9px; box-shadow: inset 0 0 0 1.5px var(--line-2); }
	.gp-opt.on .rad { box-shadow: inset 0 0 0 4.5px var(--brand); }
	.gp-opt .in { margin: 10px 0 0 24px; display: grid; gap: 10px; font-size: 13px; color: var(--ink-2); line-height: 1.45; }
	.gp-opt .row { display: flex; flex-wrap: wrap; gap: 8px; align-items: center; }
	.gp-fld { display: grid; gap: 4px; }
	.gp-fld > label { font-size: 12.5px; font-weight: 500; color: var(--ink-2); }
	.gp-now { border-radius: 9px; background: var(--fill); padding: 9px 11px; color: var(--ink); }
	.gp-fold { border-top: 1px solid var(--line); padding: 14px 0; }
	.gp-fold > summary { cursor: pointer; font-size: 14.5px; font-weight: 600; list-style: none; display: flex; justify-content: space-between; gap: 10px; }
	.gp-fold > summary .muted { font-weight: 400; font-size: 13px; }
	@media (max-width: 700px) { .gpsheet { width: 100vw; } }
	`
	document.head.appendChild(css)
})()

// The seed's group: Telema's two parts run one image, whose tags have no "v".
const GP_REPO = 'ghcr.io/krafty-sprouts-media-llc/telema'
const GP_LIVE_TAG = '1.2.0'
const GP_EVERY = [['1m', '1 minute'], ['5m', '5 minutes'], ['15m', '15 minutes'], ['30m', '30 minutes'], ['1h', '1 hour']]
/** 1.2.0 -> 1.*; v2.4.0 -> v2.*; latest stays latest. */
const gpSuggest = (tag) => { const m = /^(v?)(\d+)\.\d+/.exec(tag); return m ? m[1] + m[2] + '.*' : '' }
const gpEveryWord = (k) => (GP_EVERY.find((e) => e[0] === k) || GP_EVERY[0])[1].toLowerCase()
const gpState = () => (S.ui.gp ??= { open: false, mode: 'image', repo: GP_REPO, pat: '1.*', every: '1m', cmd: '', before: '', after: '', part: 'first', saved: { repo: GP_REPO, pat: '1.*', every: '1m' } })
const gpDiffers = (g) => g.repo.trim() !== g.saved.repo || g.pat.trim() !== g.saved.pat || g.every !== g.saved.every

/** What happens now, in words, for the pattern as typed. */
function gpNow(g) {
	const p = g.pat.trim()
	if (!g.repo.trim() || !p) return 'Nothing deploys by itself. New images wait for a deploy from here.'
	const major = /^(v?\d+)\.\*$/.exec(p)
	const what = major ? `New ${major[1]}.x images of ${g.repo.trim()}` : `New images of ${g.repo.trim()} matching ${p}`
	return `${what} deploy by themselves, checked every ${gpEveryWord(g.every) === '1 minute' ? 'minute' : gpEveryWord(g.every)}.`
}

function gpHTML() {
	const g = gpState()
	const a = S.apps.find((x) => x.id === 'telema') || S.apps[0]
	// A database is never in a deploy group (the server refuses it), so the sample group is two app parts.
	const parts = ['web', 'worker']
	const sug = gpSuggest(GP_LIVE_TAG)
	const major = sug.replace('.*', '')
	const watching = !!g.saved.pat
	const stillOn = watching ? `<div class="gp-fld"><p>Registry watching is still on (Watching ${esc(g.saved.pat)}). New images still deploy by themselves.</p><div><button class="btn sm ghost" data-act="gpStopWatch">Stop watching</button></div></div>` : ''
	const opt = (k, title, inner) => `<div class="gp-opt ${g.mode === k ? 'on' : ''}"><button class="pick" data-act="gpMode" data-a="${k}" aria-pressed="${g.mode === k}"><span class="rad"></span>${title}</button>${g.mode === k ? `<div class="in">${inner}</div>` : ''}</div>`
	const hooks = g.cmd || g.before || g.after
	return `<aside class="gpsheet" role="dialog" aria-label="${esc(a.id)}: deploy group">
		<div class="hd"><div class="row-flex" style="justify-content:space-between"><b style="font-size:15px">${esc(a.id)}: deploy group</b><button class="btn ghost icon sm" data-act="gpClose" aria-label="Close">${ic('x')}</button></div></div>
		<div class="bd">
			<section class="gp-sec" id="gp-arrive">
				<h3>How new versions arrive ${hint('Only the image changes when a new image arrives; staged changes wait for a deploy from the dashboard.')}</h3>
				<p class="lead">Choose what starts a deploy of this group.</p>
				<div class="gp-opts">
					${opt('push', 'When I push to GitHub', `<p>${esc(a.name)} is built from its repository, and a push to its branch deploys by itself. Change the branch or turn it off under <a class="link" href="#/app/${a.id}/settings/code" data-act="gpClose">Code &amp; build</a>.</p>${stillOn}`)}
					${opt('image', 'When a new image is published', `
						<div class="gp-fld"><label for="gp-repo">Image repository</label><span class="small muted">The image the group's parts run, without a tag, for example ghcr.io/your-org/app.</span><input class="input mono" id="gp-repo" data-in="gpRepo" value="${esc(g.repo)}"></div>
						<div class="gp-fld"><label for="gp-pat">Watch for</label><span class="small muted">A tag to follow (latest) or a version pattern such as 1.* or v2.*. A new major version is skipped and listed in the trigger log on the Deployments tab, as is any tag that does not match.</span>
							<div class="row"><input class="input mono" id="gp-pat" style="width:160px" data-in="gpPat" value="${esc(g.pat)}" placeholder="${esc(sug)}"><span class="muted">check every</span>
							<select class="select" data-ch="gpEvery" aria-label="Check every">${GP_EVERY.map((e) => `<option value="${e[0]}" ${e[0] === g.every ? 'selected' : ''}>${e[1]}</option>`).join('')}</select></div></div>
						<p class="small muted">It runs ${GP_LIVE_TAG} now. ${g.pat.trim() === sug ? `${esc(sug)} follows every ${esc(major)}.x release.` : `<button class="btn xs" data-act="gpSuggest">Use ${esc(sug)}</button> to follow every ${esc(major)}.x release.`}</p>
						<p class="gp-now" id="gp-now">${gpDiffers(g) ? 'After you save: ' : ''}${esc(gpNow(g))}</p>
						<p>${watching ? `Watching ${esc(g.saved.pat)}, every ${esc(gpEveryWord(g.saved.every))}. Last checked 9:24 PM.` : 'Not watching the registry.'}</p>
						<div class="row"><button class="btn sm primary" data-act="gpSaveArrive">Save how new versions arrive</button><button class="btn sm ghost" data-act="gpStopWatch" ${watching ? '' : 'disabled'}>Stop watching</button></div>`)}
					${opt('ci', 'When my CI says so', `<p>Your CI asks Stackstead to deploy the tag it just pushed, with a deploy token for this group. The step waits for the deploy, so a deploy that fails also fails the CI run.</p><p>Make the token in <a class="link" href="#/settings" data-act="gpClose">Settings, API tokens</a>.</p>${stillOn}`)}
				</div>
			</section>
			<section class="gp-sec" id="gp-together">
				<h3>Deploys together ${hint('The services in a group deploy together, so they never run different versions.')}</h3>
				<p class="lead" style="color:var(--ink)">${esc(parts.join(' and '))} always deploy together.</p>
				<div class="row-flex" style="flex-wrap:wrap;gap:6px;margin-bottom:12px">${parts.map((p) => `<span class="tag">${esc(p)}</span>`).join('')}</div>
				<div class="gp-fld"><label for="gp-name">Name</label><span class="small muted">The group's name. Importing its Compose file again matches groups by name, so a renamed group is not the one it updates.</span><input class="input mono" id="gp-name" value="${esc(a.id)}"></div>
				<div class="row-flex" style="gap:8px;margin-top:10px"><button class="btn sm primary" data-act="gpSaveName">Save the name</button><button class="btn sm ghost" data-act="gpLeave">Leave the group</button></div>
			</section>
			<details class="gp-fold" id="gp-commands" ${hooks ? 'open' : ''}>
				<summary>Commands around a deploy <span class="muted">${g.savedCmds ? 'Set' : 'None set'}</span></summary>
				<div class="gp-opt" style="box-shadow:none;padding:12px 0 0"><div class="in" style="margin-left:0">
					<p class="small muted">The release step runs once, before new copies start, while the old version keeps serving. Migrations must keep working with the previous version. Before runs ahead of it; After runs once when the deploy ends, whether it worked or not.</p>
					<div class="gp-fld"><label for="gp-before">Before the release step</label><span class="small muted">Leave it empty for none.</span><input class="input mono" id="gp-before" data-in="gpBefore" value="${esc(g.before)}" placeholder="for example: npm run maintenance:on"></div>
					<div class="gp-fld"><label for="gp-cmd">Release step</label><span class="small muted">Leave it empty for none. If it fails, nothing changes for visitors.</span><input class="input mono" id="gp-cmd" data-in="gpCmd" value="${esc(g.cmd)}" placeholder="for example: npm run migrate"></div>
					<div class="gp-fld"><label for="gp-part">Runs in</label><span class="small muted">The part whose image runs the step: the one that holds the migrations. A ready-made image, such as nginx, cannot run it.</span><select class="select" id="gp-part" aria-label="Runs in"><option>The first part built from the repository</option>${parts.map((p) => `<option>${esc(p)}</option>`).join('')}</select></div>
					<div class="gp-fld"><label for="gp-after">After each deploy</label><span class="small muted">Leave it empty for none.</span><input class="input mono" id="gp-after" data-in="gpAfter" value="${esc(g.after)}" placeholder="for example: npm run maintenance:off"></div>
					<p class="small muted">For maintenance mode across copies, keep its flag in the cache or the database, not on one copy's disk.</p>
					<div><button class="btn sm primary" data-act="gpSaveCmds">Save the commands</button></div>
				</div></div>
			</details>
		</div>
	</aside>`
}

function gpDraw() {
	let root = $('#gp-root')
	if (!root) { root = document.createElement('div'); root.id = 'gp-root'; document.body.appendChild(root) }
	const g = gpState()
	const keep = document.activeElement && document.activeElement.id && root.contains(document.activeElement) ? { id: document.activeElement.id, s: document.activeElement.selectionStart } : null
	const bd = root.querySelector('.bd')
	const top = bd ? bd.scrollTop : 0
	root.innerHTML = g.open ? gpHTML() : ''
	if (bd && root.querySelector('.bd')) root.querySelector('.bd').scrollTop = top
	if (keep) { const el = document.getElementById(keep.id); if (el) { el.focus(); try { el.setSelectionRange(keep.s, keep.s) } catch (e) {} } }
}
const gpNowDraw = () => { const n = $('#gp-now'); if (n) n.textContent = (gpDiffers(gpState()) ? 'After you save: ' : '') + gpNow(gpState()) }

ACT.gpOpen = () => { gpState().open = true; gpDraw() }
ACT.gpClose = () => { gpState().open = false; gpDraw() }
ACT.gpMode = (k) => { gpState().mode = k; gpDraw() }
ACT.gpSuggest = () => { gpState().pat = gpSuggest(GP_LIVE_TAG); gpDraw() }
ACT.gpSaveArrive = () => { const g = gpState(); g.saved = { repo: g.repo.trim(), pat: g.pat.trim(), every: g.every }; gpDraw(); toast('Saved how new versions arrive. ' + gpNow(g)) }
ACT.gpStopWatch = () => { const g = gpState(); g.pat = ''; g.saved.pat = ''; gpDraw(); toast('Stopped watching the registry.') }
ACT.gpSaveName = () => toast('Saved the name: the deploy group is now ' + ($('#gp-name')?.value || 'telema') + '.')
ACT.gpSaveCmds = () => { const g = gpState(); g.savedCmds = !!(g.cmd || g.before || g.after); toast('Saved the commands around a deploy.') }
ACT.gpLeave = () => confirmBox({ title: 'Leave the group telema?', body: 'web stops deploying with its group. The group\'s release step and before and after commands no longer run for it, and registry watching stops for it. Undo is in the notice after you leave.', cta: 'Leave the group', tone: 'bad', run: () => toast('web left telema. Its release step no longer runs for it.', '', 'ok', () => {}) })
INPUT.gpRepo = (v) => { gpState().repo = v; gpNowDraw() }
INPUT.gpPat = (v) => { gpState().pat = v; gpNowDraw() }
INPUT.gpCmd = (v) => { gpState().cmd = v }
INPUT.gpBefore = (v) => { gpState().before = v }
INPUT.gpAfter = (v) => { gpState().after = v }
INPUT.gpEvery = (v) => { gpState().every = v; gpNowDraw() }
document.addEventListener('keydown', (e) => { if (e.key === 'Escape' && S.ui.gp?.open && !S.ui.confirm && !S.ui.palette) ACT.gpClose() })
