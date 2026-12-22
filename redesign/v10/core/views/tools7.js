// An app's Terminal and Files, V7 (#1039). Both take the Logs V7 shape the
// owner accepted: a rail on the left to choose what, the work filling the
// screen beside it.
// Terminal: the parts as a list with their state; for a web part with several
// copies, which copy; commands that help for that kind of part, one click to
// type them; the terminal fills the height.
// Files: the places that keep files as a list in the rail, a part whose files
// are off the server (R2) says so there; the folder fills the main column; a
// text file opens beside the list, not under its row; SFTP is the rail's last
// card. Opens at #/app/<app>/terminal and files; the first versions at
// terminal-1 and files-1.

// ---------------------------------------------------------------- terminal
const T7_TRY = {
	db: [['\\dt', 'Its tables'], ['\\l', 'Its databases'], ['select count(*) from tasks;', 'Rows in tasks']],
	cache: [['info memory', 'Memory it uses'], ['keys *', 'Its keys'], ['ping', 'Is it answering']],
	code: [['ps', 'What is running'], ['free -m', 'Memory, against its limit'], ['df -h', 'Disk on the server'], ['env', 'Its variables, secrets hidden'], ['curl localhost:3000/healthz', 'Its health check']],
}
ACT.t7Type = (c) => { const el = $('#term-in'); if (el) { el.value = c; el.focus() } }
ACT.t7Clear = (key) => { term(key).lines = []; render() }
ACT.t7Copy = (v) => { const [aid, pid, n] = v.split('|'); S.ui.t7copy = S.ui.t7copy || {}; S.ui.t7copy[aid + '/' + pid] = +n; delete S.ui.terms[aid + '/' + pid]; render() }

function tabTerminal7(a) {
	const ps = a.parts.filter((p) => !p.external)
	const run = ps.filter((p) => p.status !== 'stopped')
	const pid = partOf(a, S.ui.termPart[a.id]) && run.some((p) => p.id === S.ui.termPart[a.id]) ? S.ui.termPart[a.id] : run[0].id
	const p = partOf(a, pid), key = a.id + '/' + pid, T = term(key)
	const copy = (S.ui.t7copy || {})[key] || 1
	if (!T.lines.length) T.lines.push({ c: 't', t: p.kind === 'db' ? 'psql (18.1). Connected to ' + a.id + ' as app. Type help.' : p.kind === 'cache' ? 'redis-cli 8.2. Type help.' : 'A shell inside ' + p.name + (p.copies > 1 ? ', copy ' + copy + ' of ' + p.copies : '') + '. Type help.' })
	afterRender.push(() => { const el = $('#term-in'); if (el) { el.focus({ preventScroll: true }); const b = $('#termbox'); if (b) b.scrollTop = b.scrollHeight } })
	const tries = T7_TRY[p.kind === 'db' ? 'db' : p.kind === 'cache' ? 'cache' : 'code'].map(([c, w]) => c.includes('3000') && p.kind !== 'web' ? null : [c.replace('3000', p.port || 3000), w]).filter(Boolean)
	return `<div class="l7 t7">
		<aside class="l7-rail" aria-label="Where">
			<div class="l7-fs">
				<p class="l7-cap">Open a terminal in</p>
				${ps.map((x) => `<button class="l7-f ${x.id === pid ? 'on' : ''}" data-act="termPart" data-a="${x.id}" ${x.status === 'stopped' ? 'disabled' : ''}>${dotFor(partState(x).tone)}<span class="nm">${esc(x.name)}</span><span class="n">${x.kind === 'db' ? 'psql' : x.kind === 'cache' ? 'redis-cli' : 'shell'}</span></button>`).join('')}
			</div>
			<div class="l7-fs">
				<p class="l7-cap">Try</p>
				${tries.map(([c, w]) => `<button class="t7-try" data-act="t7Type" data-a="${esc(c)}"><code>${esc(c)}</code><span>${esc(w)}</span></button>`).join('')}
			</div>
			<p class="l7-note">It opens inside the running part on ${esc(a.server)}. Everything typed is in Activity. A command that deletes data is stopped and asks first.${p.kind === 'db' || p.kind === 'cache' ? '' : ' Files changed here are gone at the next deploy.'}</p>
		</aside>
		<section class="t7-panel" aria-label="Terminal">
			<div class="t7-top">
				<span class="t7-who">${ic(partIcon(p), 'sm')}<b>${esc(p.name)}</b>${p.copies > 1 ? segHTML('t7Copy', Array.from({ length: p.copies }, (_, i) => [a.id + '|' + pid + '|' + (i + 1), 'Copy ' + (i + 1)]), a.id + '|' + pid + '|' + copy, 'sm') : ''}</span>
				<span class="t7-st">${T.ended ? '<span class="off">○</span> Session ended' : '<span class="on">●</span> Connected · closes after 15 minutes without input'}</span>
				<span class="spacer"></span>
				<button class="t7-b" data-act="t7Clear" data-a="${key}">Clear</button>
				${T.ended ? '' : `<button class="t7-b" data-act="termEnd" data-a="${key}">End</button>`}
			</div>
			<div class="t7-box" id="termbox" data-act="focusTerm">
				${T.lines.map((l) => (l.stop ? stopBlock(l, key) : `<div class="${l.c || ''}" style="white-space:pre-wrap">${esc(l.t)}</div>`)).join('')}
				<div class="t7-in"><span class="g">${esc(termPrompt(a, p).replace('-1:', '-' + copy + ':'))}</span><input id="term-in" data-enter="term" data-key="${key}" autocomplete="off" spellcheck="false" aria-label="Command"></div>
			</div>
		</section>
	</div>`
}

// ---------------------------------------------------------------- files
ACT.f7Close = () => { S.ui.files.open = null; render() }
function tabFiles7(a) {
	const vols = filesOf(a)
	const ext = a.parts.filter((p) => p.external)
	const f = (S.ui.files = S.ui.files || {})
	const v = vols.find((x) => x.id === f.vol) || vols[0]
	if (v && f.vol !== v.id) { f.vol = v.id; f.path = f.path || '' }
	const on=v && S.ui.sftp?.[v.id]>Date.now()
	const rail = `<aside class="l7-rail" aria-label="Where files are kept">
		<div class="l7-fs">
			<p class="l7-cap">On ${esc(a.server)}</p>
			${vols.map((x) => `<button class="l7-f ${v && x.id === v.id ? 'on' : ''}" data-act="fileVol" data-a="${x.id}">${ic('files', 'sm')}<span class="nm mono">${esc(x.id)}</span><span class="n">${gbWords(x.gb)}</span></button>`).join('') || `<p class="l7-note" style="margin:0 10px">Nothing: ${esc(a.name)} keeps no files on the server.</p>`}
		</div>
		${ext.length ? `<div class="l7-fs"><p class="l7-cap">Off the server</p>${ext.map((p) => `<div class="f7-ext">${ic(partIcon(p), 'sm')}<span><b>${esc(p.name)}</b><span>${esc(p.tech)}. Browse it in its own dashboard; ${esc(a.name)} reaches it with its <a class="link" href="#/app/${a.id}/variables">S3_ variables</a>.</span></span></div>`).join('')}</div>` : ''}
		${v ? `<div class="f7-sftp">
			<p class="h">SFTP for <span class="mono">${esc(v.id)}</span> ${on ? '<span class="tag ok">Until '+esc(when(S.ui.sftp[v.id]))+'</span>' : '<span class="tag">Off</span>'}</p>
			${on ? `<dl><div><dt>Host</dt><dd class="mono">apps-01.kraftysprouts.app</dd></div><div><dt>Port</dt><dd class="mono">2222</dd></div><div><dt>User</dt><dd class="mono">${esc(a.id)}-${esc(v.id)}</dd></div><div><dt>Sign in</dt><dd>Your SSH key</dd></div></dl>
				<button class="btn sm" data-act="sftpOff" data-a="${v.id}">Turn off</button>`
			: `<p class="small muted">For FileZilla or a script. Only this folder, your SSH key, off by itself after 7 days.</p><button class="btn sm" data-act="sftpOn" data-a="${v.id}">Turn on for 7 days</button>`}
		</div>` : ''}
		<p class="l7-note">Kept through every deploy and backed up each night at 02:00. Reached by a small helper that mounts only that folder, as the app’s own user, so it works while the app is stopped.</p>
	</aside>`

	if (!v) return `<div class="l7 f7">${rail}<section class="f7-empty">${ic('files')}<div><p class="t">${esc(a.name)} keeps no files on ${esc(a.server)}</p><p class="c">${ext.length ? `Its uploads go to ${esc(ext.map((p) => p.name).join(' and '))}, outside the server. Its data is in its databases, which Backups keep.` : 'Its data is in its databases, which Backups keep.'}</p></div></section></div>`

	const segs = f.path ? f.path.split('/') : []
	const rows = folderRows10(v,f.path).slice().sort((x, y) => (x[1] === y[1] ? x[0].localeCompare(y[0]) : x[1] === 'dir' ? -1 : 1))
	const q = (S.ui.fileQ || '').toLowerCase()
	const shown = q ? rows.filter((r) => r[0].toLowerCase().includes(q)) : rows
	const open = f.open && rows.find((r) => r[0] === f.open)
	const text = open && isText10(open)
	const side = open ? `<aside class="f7-open">
		<div class="f7-oh">${ic('braces', 'sm')}<b class="mono">${esc(open[0])}</b><span class="small muted">${gbWords(open[2])} · changed ${daysAgo(open[3])}</span><span class="spacer"></span><button class="btn ghost icon sm" data-act="f7Close" aria-label="Close">${ic('x', 'sm')}</button></div>
		${text ? `<textarea id="fileText10" aria-label="Edit file" class="f7-edit mono" data-in="textDraft10" spellcheck="false">${esc(fileText10(open))}</textarea>
			<div class="row-flex" style="gap:6px"><button class="btn sm primary" data-act="fileSave" data-a="${esc(open[0])}">Save</button><button class="btn sm ghost" data-act="fileDownload" data-a="${esc(open[0])}">${ic('download', 'sm')}Download</button><span class="small muted">The part reads it at once.</span></div>`
		: `<p class="small muted">Not text, so it is not shown here.</p><div><button class="btn sm" data-act="fileDownload" data-a="${esc(open[0])}">${ic('download', 'sm')}Download</button></div>`}
	</aside>` : ''

	return `<div class="l7 f7">${rail}
		<section class="f7-main">
			<div class="f7-bar">
				<nav class="fl-crumbs" aria-label="Folder">
					<button class="${segs.length ? 'ulink' : ''} mono" data-act="fileGo" data-a="">${esc(v.id)}</button>
					${segs.map((s, i) => `<span class="muted">/</span><button class="${i < segs.length - 1 ? 'ulink' : ''} mono" data-act="fileGo" data-a="${esc(segs.slice(0, i + 1).join('/'))}">${esc(s)}</button>`).join('')}
				</nav>
				<span class="small muted mono f7-path">${esc(v.path)}${f.path ? '/' + esc(f.path) : ''}</span>
				<span class="spacer"></span>
				<label class="searchbox f7-q">${ic('search', 'sm')}<input id="file-q" aria-label="Find in this folder" class="input" data-in="fileQ" placeholder="Find in this folder" value="${esc(S.ui.fileQ || '')}"></label>
				<button class="btn sm" data-act="fileFolder">${ic('plus', 'sm')}New folder</button>
				<button class="btn sm primary" data-act="fileUpload">${ic('upload', 'sm')}Upload</button>
			</div>
			<div class="f7-grid ${open ? 'has-open' : ''}">
				<div class="f7-table">
					<div class="f7-row f7-head" aria-hidden="true"><span>Name</span><span>Size</span><span>Changed</span><span></span></div>
					${shown.map(([n, kind, g, d]) => `<div class="f7-row ${f.open === n ? 'on' : ''}">
						<button class="f7-name" data-act="${kind === 'dir' ? 'fileGo' : 'fileOpen'}" data-a="${kind === 'dir' ? esc((f.path ? f.path + '/' : '') + n) : esc(n)}">${ic(kind === 'dir' ? 'files' : 'braces', 'sm')}<span class="${kind === 'dir' ? '' : 'mono'}">${esc(n)}</span></button>
						<span class="num">${gbWords(g)}</span>
						<span>${daysAgo(d)}</span>
						<span class="f7-acts"><button class="btn ghost icon sm" data-tip="Download${kind === 'dir' ? ' folder listing' : ''}" aria-label="Download ${esc(n)}" data-act="fileDownload" data-a="${esc(n)}">${ic('download', 'sm')}</button><div class="rel"><button class="btn ghost icon sm" data-act="menu" data-a="f7-${esc(n)}" aria-label="More actions for ${esc(n)}">${ic('more')}</button>${S.ui.menu === 'f7-' + n ? `<div class="menu" style="right:0;top:34px"><button data-act="fileRename" data-a="${esc(n)}">${ic('logs')}Rename</button><div class="sep"></div><button class="bad-t" data-act="fileDelete" data-a="${esc(n)}">${ic('trash')}Delete</button></div>` : ''}</div></span>
					</div>`).join('') || `<p class="empty" style="padding:28px 18px">${q ? 'Nothing here matches.' : 'This folder is empty. Drop files here, or Upload.'}</p>`}
				</div>
				${side}
			</div>
			<p class="small muted" style="margin-top:10px">Drop sample files here. Changes stay in this tab until you reload. ${esc(v.id)} is used by ${v.parts.map(esc).join(' and ')}${v.parts.length > 1 ? ': a change is seen by each at once' : ''}.</p>
		</section>
	</div>`
}
