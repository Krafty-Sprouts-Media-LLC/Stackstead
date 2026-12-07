// The installation's own Activity, V7 (#1331): what happened to Stackstead itself, not to any
// workspace: updates, a change of the control server's address, who read or downloaded the
// control server's log, and the settings of the installation. It is a tab of the control
// server's page (Overview, Terminal, Activity, Settings), because that is where the control
// server's own things live; instance admins see it, nobody else does. The shape is the shape of
// the workspace's Activity (lists7.js): a filter, then one table of who did what, newest first.
// Open it at #/server/control-01/activity.

// What this installation recorded. `kind` is the filter it falls under.
S.ctlActivity = [
	{ kind: 'log', who: 'Kingsley Felix', what: 'read', thing: 'the control server’s log', at: ago(14 * MIN), note: 'Errors only, the last hour' },
	{ kind: 'log', who: 'Kingsley Felix', what: 'downloaded', thing: 'the control server’s log', at: ago(2.6 * HOUR), note: 'The last 24 hours, 2.4 MB' },
	{ kind: 'update', who: 'Stackstead', what: 'updated Stackstead to', thing: '0.6.0-rc.3', at: ago(9 * HOUR), note: 'From 0.6.0-rc.2, by itself at night. Took 1 min 12 s; no app stopped.' },
	{ kind: 'settings', who: 'Kingsley Felix', what: 'chose “Install by themselves at night” for', thing: 'new versions', at: ago(2.1 * DAY), note: 'It was “Tell me, I update”' },
	{ kind: 'address', who: 'Kingsley Felix', what: 'changed the address of', thing: 'the control server', at: ago(3.4 * DAY), note: 'control.kraftysprouts.app, was control.example.com. HTTPS is set up.' },
	{ kind: 'update', who: 'Kingsley Felix', what: 'updated Stackstead to', thing: '0.6.0-rc.2', at: ago(6.2 * DAY), note: 'From 0.6.0-rc.1. Took 1 min 8 s; no app stopped.' },
	{ kind: 'settings', who: 'Kingsley Felix', what: 'chose “Releases and pre-releases” for', thing: 'which versions', at: ago(6.3 * DAY), note: 'It was “Releases only”' },
	{ kind: 'log', who: 'Kingsley Felix', what: 'read', thing: 'the control server’s log', at: ago(8.5 * DAY), note: 'Everything, the last hour' },
	{ kind: 'settings', who: 'Kingsley Felix', what: 'turned on', thing: 'Back up Stackstead itself', at: ago(12 * DAY), note: 'Every night at 03:30, to Cloudflare R2' },
	{ kind: 'update', who: 'Stackstead', what: 'could not update Stackstead to', thing: '0.6.0-rc.2', at: ago(19 * DAY), note: 'The new version did not start, so 0.6.0-rc.1 came back by itself. Nothing stopped.' },
]

const CTL_ACT_KINDS = [['all', 'Everything'], ['update', 'Updates'], ['address', 'Address'], ['log', 'Log reads'], ['settings', 'Settings']]

/** The control server's Activity tab. */
function ctl7Activity() {
	const f = S.ui.ctlAct || 'all'
	const list = S.ctlActivity.filter((e) => f === 'all' || e.kind === f).sort((a, b) => b.at - a.at)
	const icon = (e) => (e.who === 'Stackstead' ? `<span class="logo" style="width:22px;height:22px;border-radius:6px">${LOGO}</span>` : `<span class="avatar" style="width:22px;height:22px;font-size:9.5px">${e.who.split(' ').map((x) => x[0]).join('').slice(0, 2)}</span>`)
	return `<div class="v7-bar">${segHTML('ctlAct', CTL_ACT_KINDS, f, 'sm')}<span class="spacer"></span><span class="small muted">Only instance admins see this. Kept 90 days. Times in your time zone (${tzOffset()}).</span></div>
		${list.length ? `<div class="tb7" style="--cols:34px minmax(0,1fr) 150px;margin-top:14px">
			${list.map((e) => `<div class="tb7-r"><span>${icon(e)}</span><span class="ac7"><span><b>${esc(e.who === S.me.name ? 'You' : e.who)}</b> ${esc(e.what)} <b>${esc(e.thing)}</b></span>${e.note ? `<small>${esc(e.note)}</small>` : ''}</span><span class="num" style="text-align:right">${when(e.at)}</span></div>`).join('')}
		</div>` : `<p class="empty">Nothing of this kind has happened to this installation yet.</p>`}`
}
ACT.ctlAct = (k) => { S.ui.ctlAct = k; render() }
