// Getting in, in v6 (#811, 2026-11-28; the getting-in study, 2026-11-15, its
// five additions agreed by the owner; v3/signing-in.html, getting-in-states.html,
// invite.html; the live pages). Pages outside the dashboard, over it: sign in,
// the second step, the right password and still no way in, a sign-in that
// ended, a forgotten password (with mail, and without), a new password, the
// first setup, and an invitation. A row of links on top steps through them
// (the drawing's own, not the product's).

const GETIN = [
	['signin', 'Sign in'], ['signin/wrong', 'Wrong password'], ['signin/code', 'Two-step'], ['signin/stopped', 'No way in'], ['signin/ended', 'Sign-in ended'],
	['forgot', 'Forgot'], ['forgot/sent', 'Link sent'], ['forgot/nomail', 'No mail'], ['reset/k7q', 'New password'], ['setup', 'First setup'], ['invite/m3x', 'Invitation'],
]

/** The page around a getting-in card: the mark, the card, the address of the control server. */
function getInPage(here, body) {
	return `<div style="position:fixed;inset:0;z-index:60;background:var(--bg);overflow:auto">
		<nav aria-label="Drawing: the getting-in pages" class="row-flex small" style="gap:4px 12px;padding:10px 16px;border-bottom:1px dashed var(--line-2);color:var(--ink-3)">
			<span>Drawing:</span>${GETIN.map(([p, n]) => `<a href="#/${p}" style="${p === here ? 'color:var(--ink);font-weight:500' : ''}">${n}</a>`).join('')}<a href="#/" style="margin-left:auto">Back to Home</a>
		</nav>
		<div style="min-height:calc(100% - 44px);display:grid;place-items:center;padding:40px 16px">
			<div style="width:min(380px,100%)">
				<div class="row-flex" style="gap:10px;justify-content:center;margin-bottom:22px"><span class="logo" style="width:30px;height:30px;border-radius:9px">${LOGO}</span><b style="font-size:16px;font-weight:600;letter-spacing:-.01em">Stackstead</b></div>
				${body}
				<p class="mono small muted" style="text-align:center;margin-top:20px">control.kraftysprouts.com</p>
			</div>
		</div>
	</div>`
}
const field = (label, input, note = '') => `<label style="display:block"><p class="lbl" style="font-weight:500;margin-bottom:6px">${label}</p>${input}${note ? `<p class="small muted" style="margin-top:6px">${note}</p>` : ''}</label>`
const card = (title, lead, inner) => `<h1 class="h1" style="font-size:23px">${title}</h1>${lead ? `<p class="muted" style="margin-top:6px">${lead}</p>` : ''}<div style="display:grid;gap:14px;margin-top:20px">${inner}</div>`
const wide = (label, cls = 'primary', act = 'getIn') => `<button class="btn ${cls}" style="width:100%;justify-content:center;height:38px" data-act="${act}">${label}</button>`
const note = (tone, text) => `<div class="row-flex small" style="gap:8px;align-items:flex-start;flex-wrap:nowrap;padding:10px 12px;border-radius:10px;background:var(--${tone}-soft)">${ic(tone === 'ok' ? 'okc' : tone === 'bad' ? 'alert' : 'info', tone + '-t')}<span>${text}</span></div>`

ACT.getIn = () => toast('This is the drawing', 'The links on top step through every getting-in page.', 'brand')

VIEWS.signin = (r) => {
	const k = r.id || ''
	const email = field('Email', `<input class="input" value="kingsley@kraftysprouts.com" autocomplete="username">`)
	const pw = (v = '') => field('Password', `<input class="input" type="password" value="${v}" autocomplete="current-password">`)
	if (k === 'code') return getInPage('signin/code', card('Two-step sign-in', 'Enter the 6-digit code from your authenticator app. It goes on by itself once it is complete.', `
		${field('Six-digit code', `<input class="input mono" inputmode="numeric" value="4829" placeholder="000000" style="font-size:20px;letter-spacing:.35em;height:46px;text-align:center">`)}
		<p class="small muted">You stay signed in on this device for 14 days, or until you sign out.</p>
		<p class="small muted">Lost your phone? An instance admin can reset two-step sign-in for you from Settings, People: <b style="font-weight:500;color:var(--ink-2)">Kingsley Felix</b>.</p>
		<a class="link small" href="#/signin">Not you? Sign in as someone else</a>`))
	if (k === 'stopped') return getInPage('signin/stopped', card('You cannot sign in yet', 'Your email and password are right.', `
		${note('warn', 'An instance admin paused your account on 26 November. Until it is turned back on, you cannot sign in to any workspace.')}
		<p class="small muted">Who can turn it back on: <b style="font-weight:500;color:var(--ink-2)">Kingsley Felix</b>, the instance admin. Nothing you own was removed.</p>
		<a class="link small" href="#/signin">Sign in as someone else</a>`))
	if (k === 'ended') return getInPage('signin/ended', card('Your sign-in ended', 'It lasts 14 days on a device; this one reached its end. Nothing was read or changed since.', `
		${email}${pw()}
		${wide('Sign in, and go back')}
		<p class="small muted">You go back to <b style="font-weight:500;color:var(--ink-2)">Teme, Variables</b>, with the value you were typing put back.</p>`))
	return getInPage(k === 'wrong' ? 'signin/wrong' : 'signin', card('Sign in', k === 'wrong' ? '' : 'With your email and password.', `
		${k === 'wrong' ? note('bad', 'That email and password do not match. Two more tries, then sign-in pauses for 15 minutes.') : ''}
		${email}${pw(k === 'wrong' ? 'xxxxxxxxxx' : '')}
		${wide('Sign in')}
		<a class="link small" href="#/forgot" style="text-align:center">Forgot your password?</a>`))
}

VIEWS.forgot = (r) => {
	if (r.id === 'sent') return getInPage('forgot/sent', card('Check your email', '', `
		${note('ok', 'If kingsley@kraftysprouts.com has an account here, a link to set a new password is on its way.')}
		<p class="small muted">It works once, for 30 minutes. Nothing arrived? Check the address, or ask an instance admin to set a new password.</p>
		<a class="link small" href="#/signin">Back to sign in</a>`))
	if (r.id === 'nomail') return getInPage('forgot/nomail', card('Forgot your password?', '', `
		${note('info', 'This control server does not send mail yet, so it cannot email you a link.')}
		<p class="small">Ask an instance admin to set a new password for you: <b style="font-weight:500">Kingsley Felix</b>. They get a link that works once, within an hour, to pass on to you.</p>
		<a class="link small" href="#/signin">Back to sign in</a>`))
	return getInPage('forgot', card('Forgot your password?', 'We email you a link to set a new one.', `
		${field('Email', `<input class="input" value="kingsley@kraftysprouts.com">`)}
		${wide('Email me a link')}
		<a class="link small" href="#/signin" style="text-align:center">Back to sign in</a>`))
}

VIEWS.reset = () => getInPage('reset/k7q', card('Set a new password', 'For kingsley@kraftysprouts.com.', `
	${field('New password', `<input class="input" type="password" value="xxxxxxxxxxxxxxx">`, 'At least 12 characters.')}
	${field('Type it again', `<input class="input" type="password" value="xxxxxxxxxxxxxxx">`)}
	${wide('Set it and sign in')}
	<p class="small muted">Every other place you are signed in is signed out. This link works once.</p>`))

VIEWS.setup = () => getInPage('setup', card('Set up Stackstead', 'You are the first person here. Create the admin account and your first workspace.', `
	${note('info', 'Opened from the link the installer printed. It works once; after that, this page is closed for good.')}
	${field('Workspace name', `<input class="input" placeholder="Harbour & Pine Studio" value="Krafty Sprouts Media">`, 'Your team or company. You can add workspaces for clients later.')}
	${field('Your email', `<input class="input" value="kingsley@kraftysprouts.com">`)}
	${field('Password', `<input class="input" type="password" value="">`, 'At least 12 characters.')}
	${wide('Create and sign in')}
	<p class="small muted">You become the instance admin and the workspace owner. Next, Home walks you through adding a server and your first app.</p>`))

VIEWS.invite = () => getInPage('invite/m3x', card('You’re invited', '<b style="font-weight:500;color:var(--ink)">Kingsley Felix</b> invited you to <b style="font-weight:500;color:var(--ink)">Krafty Sprouts Media</b> on this control server.', `
	<div class="lines" style="border-radius:12px;padding:2px 14px;box-shadow:inset 0 0 0 1px var(--line)">
		<div class="kv"><span>You join as</span><span>Developer</span></div>
		<div class="kv"><span>You can</span><span style="font-weight:400">Deploy and change apps, read logs, use app terminals</span></div>
		<div class="kv"><span>You cannot</span><span style="font-weight:400">See people, servers or integrations</span></div>
		<div class="kv"><span>In</span><span style="font-weight:400">Teme and Telema only</span></div>
	</div>
	${field('Your email', `<input class="input" value="ada@kraftysprouts.com" disabled>`)}
	${field('Choose a password', `<input class="input" type="password">`, 'At least 12 characters.')}
	${wide('Join Krafty Sprouts Media')}
	<p class="small muted">Already have an account here with this email? <a class="link" href="#/signin">Sign in</a>, and you come straight back to join. This link works once and ends on 5 December.</p>`))
