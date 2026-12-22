// Signing in, as the dashboard has it (web/src/routes/auth): sign in, the two-step code, a
// forgotten password, a password link, the first setup and an invitation. One panel says where
// you are, the other holds the form. The row on top steps through the pages; it is the
// drawing's own, not the product's. Every message is the control server's own.
const GETIN = [
	['signin', 'Sign in'], ['signin/wrong', 'Wrong password'], ['signin/nomail', 'No mail service'], ['signin/code', 'Two-step'],
	['forgot', 'Forgot'], ['forgot/sent', 'Link sent'], ['reset/k7q', 'New password'], ['reset/used', 'Used link'],
	['setup', 'First setup'], ['invite/m3x', 'Invitation'], ['invite/account', 'Invited, has an account'], ['invite/used', 'Used invitation'],
	// For later (#2091): the dashboard has no page of its own for these.
	...(LATER ? [['signin/stopped', 'Account paused'], ['signin/ended', 'Sign-in ended']] : []),
]
const HOST11 = 'control.kraftysprouts.app', MAIL11 = 'kingsley@kraftysprouts.com'

function door11(here, icon, title, lead, inner, foot = '') {
	return `<div class="door11">
		<nav aria-label="Drawing: the signing-in pages"><b>Drawing</b>${GETIN.map(([p, n]) => `<a href="#/${p}" ${p === here ? 'aria-current="page"' : ''}>${n}</a>`).join('')}<a href="#/">Close</a></nav>
		<div class="doorBody11">
			<aside aria-hidden="true"><div class="brand11">${brand8}<span>Stackstead</span></div>${layers11()}<p>${HOST11}</p></aside>
			<main><div class="form11">
				<div class="brand11 small11">${brand8}<span>Stackstead</span></div>
				<span class="workIcon10">${ic(icon)}</span>
				<h1>${title}</h1>${lead ? `<p class="lead11">${lead}</p>` : ''}
				<div class="fields11">${inner}</div>
				${foot ? `<div class="foot11">${foot}</div>` : ''}
				<p class="host11">${HOST11}</p>
			</div></main>
		</div></div>`
}
/** The product mark's three layers, large. */
function layers11() {
	return `<svg class="layers11" viewBox="0 0 320 300"><g fill="none" stroke="currentColor" opacity=".22"><path d="M160 14 306 92l-146 78L14 92z"/><path d="M14 208l146 78 146-78"/></g>
		<path fill="#5848ed" d="M46 176l114 61 114-61v26l-114 61-114-61z" opacity=".75"/><path fill="#7465fa" d="M46 134l114 61 114-61v26l-114 61-114-61z" opacity=".88"/><path fill="#a99fff" d="m46 104 114-61 114 61-114 61z"/></svg>`
}
const field11 = (label, value = '', o = {}) => `<label class="inputFlow10">${label}<input class="input ${o.cls || ''}" type="${o.type || 'text'}" value="${esc(value)}" placeholder="${o.ph || ''}" ${o.off ? 'disabled' : ''} ${o.bad ? 'aria-invalid="true"' : ''} autocomplete="off">${o.note ? `<small class="${o.tone || ''}">${o.note}</small>` : ''}</label>`
const pass11 = (label, v = '', o = {}) => field11(label, v, { type: 'password', ...o })
const go11 = (label, cls = 'primary') => `<button class="btn ${cls} wide11" data-act="getIn">${label}</button>`
const say11 = (tone, text) => `<div class="say11 ${tone}" ${tone === 'bad' ? 'role="alert"' : ''}>${ic(tone === 'ok' ? 'okc' : tone === 'bad' ? 'alert' : 'info')}<span>${text}</span></div>`
const LEN11 = 'At least 12 characters.'

ACT.getIn = () => toast('This is the drawing', 'The links on top open every signing-in page.', 'brand')

VIEWS.signin = (r) => {
	const k = r.id || ''
	if (k === 'code') return door11('signin/code', 'shield', 'Two-step sign-in', 'Enter the 6-digit code from your authenticator app. It goes on by itself once it is complete.', `
		<div class="code11" role="group" aria-label="Six-digit code">${[...'4829  '].map((n, i) => `<input inputmode="numeric" maxlength="1" value="${n.trim()}" aria-label="Digit ${i + 1}">${i === 2 ? '<i></i>' : ''}`).join('')}</div>
		<p>You stay signed in on this device for 14 days, or until you sign out.</p>
		<p>Lost your phone? An instance admin can reset two-step sign-in for you from Settings, People.</p>`, '<a class="link" href="#/signin">Not you? Sign in as someone else</a>')
	if (LATER && k === 'stopped') return door11('signin/stopped', 'pause', 'You cannot sign in yet', 'Your email and password are right.', `${say11('warn', 'An instance admin paused your account on 26 November.')}<p>Ask <b>Kingsley Felix</b> to turn it back on. Nothing you own was removed.</p>`, '<a class="link" href="#/signin">Sign in as someone else</a>')
	if (LATER && k === 'ended') return door11('signin/ended', 'clock', 'Your sign-in ended', 'It lasts 14 days on a device. You go back to <b>Teme, Variables</b>.', field11('Email', MAIL11) + pass11('Password') + go11('Sign in'))
	const wrong = k === 'wrong', nomail = k === 'nomail'
	return door11(wrong || nomail ? 'signin/' + k : 'signin', 'lock', 'Sign in', wrong ? '' : 'With your email and password.', `
		${wrong ? say11('bad', 'That email and password don’t match. Check for typos, or ask your workspace owner to reset access.') : ''}
		${field11('Email', MAIL11)}${pass11('Password', wrong ? 'xxxxxxxxxx' : '', { bad: wrong })}${go11('Sign in')}`,
	nomail ? 'Forgot your password? Ask an instance admin to set a new password.' : '<a class="link" href="#/forgot">Forgot your password?</a>')
}

const back11 = '<a class="link" href="#/signin">Back to sign in</a>'
VIEWS.forgot = (r) => r.id === 'sent'
	? door11('forgot/sent', 'okc', 'Check your email', '', `${say11('ok', 'If that address has an account, a link is on its way.')}<p>It works once, for 30 minutes. Nothing arrived? Check the address, or ask an instance admin to set a new password.</p>`, back11)
	: door11('forgot', 'key', 'Forgot your password?', 'We email you a link to set a new one.', field11('Email', MAIL11) + go11('Email me a link'), back11)

VIEWS.reset = (r) => r.id === 'used'
	? door11('reset/used', 'clock', 'This link cannot be used', '', `${say11('warn', '<b>This password link was already used or has expired.</b> Password links work once: 30 minutes when you asked for one by email, one hour from an instance admin. Ask for a new one.')}`, back11)
	: door11('reset/k7q', 'key', 'Set a new password', 'Choose a new password for your account.', `
		${pass11('New password', 'xxxxxxxxxxxxxxx', { note: 'Long enough.', tone: 'ok11' })}${pass11('Type it again', 'xxxxxxxxxxxxxxx')}${go11('Set password')}
		<p>Every other place you are signed in is signed out. This link works once.</p>`)

VIEWS.setup = () => door11('setup', 'rocket', 'Set up Stackstead', 'You are the first person here. Create the admin account and your first workspace.', `
	${field11('Workspace name', 'Krafty Sprouts Media', { note: 'Your team or company. You can add workspaces for clients later.' })}
	${field11('Your email', MAIL11)}${pass11('Password', '', { note: LEN11 })}${go11('Create and sign in')}
	<p>You become the instance admin and the workspace owner. Next, Home walks you through adding a server and your first app.</p>
	<details><summary>Lost this link?</summary><p>It works once. Print it again on the control server:</p><code>sudo sh -c 'set -a; . /etc/stackstead/brain.env; stackstead-brain setup-link'</code></details>`)

VIEWS.invite = (r) => {
	if (r.id === 'used') return door11('invite/used', 'clock', 'This invite cannot be used', '', say11('warn', '<b>This invite link was already used or has expired.</b> Invite links work once and expire after 7 days. Ask whoever invited you for a new one.'), back11)
	const has = r.id === 'account'
	return door11(has ? 'invite/account' : 'invite/m3x', 'users', 'You’re invited', 'You are invited to <b>Krafty Sprouts Media</b> on this control server.', `
		${facts10([['You join as', 'Developer'], ['You can', 'Deploy and change apps, read logs, use app terminals. No access to people, servers or integrations.']])}
		${has ? `<p>You already have an account with this email. Sign in, and you come straight back here to join.</p>${go11('Sign in to accept')}`
		: `${field11('Your email', 'ada@kraftysprouts.com', { off: true })}${pass11('Choose a password', '', { note: LEN11 })}${go11('Join Krafty Sprouts Media')}<p>This link works once and ends 7 days after it was sent.</p>`}`)
}
