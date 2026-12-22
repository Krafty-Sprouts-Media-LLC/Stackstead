// Home, for a workspace with no app yet (#1801). The first-run guide that
// FirstRun.tsx shows: the steps tick themselves from real data (a server has
// joined, an app was added, its first deploy is live), one list, the step to do now standing out.
// The sample is the owner's case, a second workspace (Tecky Planet) with one
// server and no app: step 1 is ticked, step 2 is the one to do, step 3 waits.
// Opens at #/home-empty; with ?empty=none before the # (index.html?empty=none#/home-empty)
// it draws the workspace before any server has joined.

const FIRST_RUN = {
	workspace: 'Tecky Planet',
	// The one server that has joined; ?empty=none draws the workspace before it.
	server: { id: 'tecky-01', name: 'tecky-01' },
	apps: 0,
	deploys: 0,
}

/**
 * Makes the whole drawing (sidebar, counts, search) show this route's empty
 * workspace: Tecky Planet with no app and one server (none with ?empty=none),
 * and puts the sample installation back when the route is left. app.js calls
 * it before each render.
 */
let SAVED = null
function emptyWorkspace() {
	const none = location.search.includes('empty=none')
	const key = R.name === 'home-empty' ? (none ? 'none' : 'one') : null
	if (SAVED && SAVED.key === key) return
	if (SAVED) {
		Object.assign(S, SAVED.keep)
		S.workspace = SAVED.workspace
		SAVED = null
	}
	if (!key) return
	const keep = { apps: S.apps, servers: S.servers, deployments: S.deployments, problems: S.problems, suggestions: S.suggestions, activity: S.activity }
	SAVED = { key, keep, workspace: S.workspace }
	const joined = { ...srvOf('test-01'), id: FIRST_RUN.server.id, name: FIRST_RUN.server.name, since: Date.now() - 6 * MIN }
	S.apps = []; S.deployments = []; S.problems = []; S.suggestions = []; S.activity = []
	S.servers = [S.servers[0], ...(key === 'one' ? [joined] : [])]
	S.workspace = { ...S.workspace, name: FIRST_RUN.workspace, short: 'TP' }
}

VIEWS['home-empty'] = () => {
	const none = location.search.includes('empty=none')
	const hasServer = !none
	const hasApp = FIRST_RUN.apps > 0
	const hasDeploy = FIRST_RUN.deploys > 0
	const steps = [
		{ done: hasServer, title: 'Join your first server', text: 'One command on any Ubuntu or Debian machine. It joins in about a minute.', act: `<a class="btn primary" href="#/new/server">${ic('plus')}Add a server</a>` },
		{ done: hasApp, title: 'Add your first app', text: 'Pick its GitHub repository. Stackstead reads it and proposes its parts, server and variables.', act: hasServer ? `<a class="btn primary" href="#/new/app">${ic('plus')}Add an app</a>` : '', note: 'Once a server has joined.' },
		{ done: hasDeploy, title: 'Deploy it', text: 'Adding an app ends with its first deploy. Stackstead starts it and checks it is answering.', act: '', note: 'Ticks when the app is live.' },
	]
	// The first step still to do is the one that gets the filled button.
	const now = steps.findIndex((s) => !s.done), done = steps.filter((s) => s.done).length
	return `<div class="start10 first11">
		<section class="surface10 hello11"><div><h1>Welcome to Stackstead.</h1><p>Three steps to your first app. Each step ticks itself when it is done.</p>
			<div class="prog11"><progress max="${steps.length}" value="${done}" aria-label="Steps done"></progress><small>${done} of ${steps.length} done</small></div></div>${layers11()}</section>
		<ol class="surface10 todo11" aria-label="Getting started">${steps.map((s, i) => `<li class="${s.done ? 'done11' : i === now ? 'now11' : ''}" ${i === now ? 'aria-current="step"' : ''}>
			<span class="num11">${s.done ? ic('check', 'sm') : i + 1}</span>
			<div><h2>${s.title}</h2><p>${s.text}</p></div>
			${s.done ? badge8('ok', 'Done') : i === now && s.act ? s.act : `<small>${s.note}</small>`}</li>`).join('')}</ol>
	</div>`
}
