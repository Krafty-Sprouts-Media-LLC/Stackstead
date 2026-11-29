// An app's Files (#815, 2026-11-28): its volumes first, the parts that share
// each and that it is kept through deploys and backed up; then one volume's
// folders, with upload, new folder, download, rename, delete (it stays in
// last night's backup) and text files opened in place; and SFTP for that one
// volume, off until turned on, ending by itself. Files are reached by a small
// helper container that mounts only the volume, as the part's own user.

/** The drawing's volumes and folders, per app: steady sample data. */
const FILES = {
	teme: [
		{ id: 'media', path: '/var/www/storage/app/public', parts: ['Web', 'ofelia'], gb: 2.4, tree: {
			'': [['uploads', 'dir', 2.31, 4], ['avatars', 'dir', 0.08, 12], ['favicon.ico', 'file', 0.00002, 30], ['robots.txt', 'file', 0.000001, 41]],
			uploads: [['2026', 'dir', 1.9, 1], ['2025', 'dir', 0.41, 120], ['press-kit.zip', 'file', 0.024, 60]],
			'uploads/2026': [['11', 'dir', 0.32, 1], ['10', 'dir', 0.58, 29], ['hero-winter.jpg', 'file', 0.0018, 3], ['menu.pdf', 'file', 0.0009, 11]],
		} },
		{ id: 'page-cache', path: '/var/www/storage/framework/cache', parts: ['Web'], gb: 0.18, tree: {
			'': [['data', 'dir', 0.18, 0], ['.gitignore', 'file', 0.0000001, 200]],
		} },
	],
}
const filesOf = (a) => FILES[a.id] || []

/** A size in words: "2.4 GB", "180 MB", "24 KB". */
function gbWords(g) {
	if (g >= 1) return g.toFixed(1) + ' GB'
	if (g * 1024 >= 1) return Math.round(g * 1024) + ' MB'
	return Math.max(1, Math.round(g * 1024 * 1024)) + ' KB'
}
const daysAgo = (n) => (n === 0 ? 'today' : n === 1 ? 'yesterday' : n + ' days ago')

ACT.fileVol = (id) => { S.ui.files = { vol: id, path: '' }; render() }
ACT.fileBack = () => { S.ui.files = {}; render() }
ACT.fileGo = (p) => { S.ui.files.path = p; S.ui.files.open = null; render() }
ACT.fileOpen = (n) => { S.ui.files.open = S.ui.files.open === n ? null : n; render() }
ACT.fileUpload = () => toast('Uploading 3 files to ' + (S.ui.files.path || S.ui.files.vol), 'Big files carry on if the connection drops. You can leave this page.')
ACT.fileFolder = () => toast('New folder', 'Type its name in the row that appears.', 'brand')
ACT.fileDownload = (n) => toast('Downloading ' + n, n.includes('.') ? 'As it is.' : 'The folder as ' + n + '.tar.gz.')
ACT.fileRename = (n) => toast('Rename ' + n, 'Type the new name in its row.', 'brand')
ACT.fileDelete = (n) => confirmBox({ title: 'Delete ' + n + '?', body: `It is gone from <b>${esc(S.ui.files.vol)}</b> for every part that shares it. It stays in last night's backup (02:00) for 14 days: restore it from Backups if you need it.`, cta: 'Delete', run: () => toast(n + ' deleted', 'Still in last night’s backup until 12 December.') })
ACT.fileSave = (n) => { toast(n + ' saved', 'The part reads it at once; nothing restarts.'); S.ui.files.open = null; render() }
ACT.sftpOn = (id) => { S.ui.sftp = S.ui.sftp || {}; S.ui.sftp[id] = true; toast('SFTP on for ' + id, 'Until 5 December. Every login and change is in Activity.'); render() }
ACT.sftpOff = (id) => { S.ui.sftp[id] = false; toast('SFTP off for ' + id, 'Anyone connected was disconnected.'); render() }

function tabFiles(a) {
	const vols = filesOf(a)
	const f = S.ui.files || {}
	const v = vols.find((x) => x.id === f.vol)
	if (!vols.length) return `<p class="empty">${esc(a.name)} keeps no files on the server. Its data is in its databases, which Backups keep.</p>`
	if (!v) {
		return `<p class="muted">The folders ${esc(a.name)} keeps on the server. They are kept through every deploy and backed up each night at 02:00.</p>
		<div class="lines" style="margin-top:14px">${vols.map((x) => `<button class="line fl-vol" data-act="fileVol" data-a="${x.id}">
			${ic('files', 'muted')}
			<span style="flex:1;min-width:0"><b class="mono" style="font-weight:500">${esc(x.id)}</b>
				<span class="small muted" style="display:block">${esc(x.path)} in ${x.parts.map(esc).join(' and ')}${x.parts.length > 1 ? ', shared' : ''}</span></span>
			<span class="small muted">${gbWords(x.gb)}</span>${ic('right', 'muted')}
		</button>`).join('')}</div>
		<p class="small muted" style="margin-top:12px">Open a volume to see its files. They are reached by a small helper that mounts only that volume, as the app's own user, so it works even while the app is stopped.</p>`
	}
	const segs = f.path ? f.path.split('/') : []
	const rows = (v.tree[f.path] || []).slice().sort((x, y) => (x[1] === y[1] ? x[0].localeCompare(y[0]) : x[1] === 'dir' ? -1 : 1))
	const q = (S.ui.fileQ || '').toLowerCase()
	const shown = q ? rows.filter((r) => r[0].toLowerCase().includes(q)) : rows
	const on = S.ui.sftp && S.ui.sftp[v.id]
	return `<div class="fl-bar">
			<nav class="fl-crumbs" aria-label="Folder">
				<button class="ulink" data-act="fileBack">Volumes</button><span class="muted">/</span>
				<button class="${segs.length ? 'ulink' : ''} mono" data-act="fileGo" data-a="">${esc(v.id)}</button>
				${segs.map((s, i) => `<span class="muted">/</span><button class="${i < segs.length - 1 ? 'ulink' : ''} mono" data-act="fileGo" data-a="${esc(segs.slice(0, i + 1).join('/'))}">${esc(s)}</button>`).join('')}
			</nav>
			<div class="row-flex" style="gap:6px">
				<div class="dp-find" style="width:200px">${ic('search', 'muted')}<input id="file-q" data-in="fileQ" placeholder="Find in this folder" value="${esc(S.ui.fileQ || '')}"></div>
				<button class="btn sm" data-act="fileFolder">${ic('plus')}New folder</button>
				<button class="btn sm primary" data-act="fileUpload">${ic('upload')}Upload</button>
			</div>
		</div>
		<div class="fl-table">
			<div class="fl-row fl-head small muted"><span>Name</span><span>Size</span><span class="hide-s">Changed</span><span></span></div>
			${shown.map(([n, kind, g, d]) => {
				const open = f.open === n
				const text = /\.(txt|ico)$|^\./.test(n) && n !== 'favicon.ico'
				return `<div class="fl-row ${open ? 'on' : ''}">
					<button class="fl-name" data-act="${kind === 'dir' ? 'fileGo' : 'fileOpen'}" data-a="${kind === 'dir' ? esc((f.path ? f.path + '/' : '') + n) : esc(n)}">${ic(kind === 'dir' ? 'files' : 'braces', 'muted')}<span class="${kind === 'dir' ? '' : 'mono'}">${esc(n)}</span></button>
					<span class="small muted num">${gbWords(g)}</span>
					<span class="small muted hide-s">${daysAgo(d)}</span>
					<span class="row-flex fl-acts" style="gap:2px">
						<button class="btn ghost xs icon" title="Download${kind === 'dir' ? ' as .tar.gz' : ''}" aria-label="Download ${esc(n)}" data-act="fileDownload" data-a="${esc(n)}">${ic('download')}</button>
						<button class="btn ghost xs" data-act="fileRename" data-a="${esc(n)}">Rename</button>
						<button class="btn ghost xs danger" data-act="fileDelete" data-a="${esc(n)}">Delete</button>
					</span>
				</div>
				${open ? `<div class="fl-open">${text ? `<textarea class="fl-edit mono" spellcheck="false">${n === 'robots.txt' ? 'User-agent: *\nDisallow: /admin\nSitemap: https://temecms.com/sitemap.xml' : '*\n!.gitignore'}</textarea>
					<div class="row-flex" style="gap:6px;margin-top:8px"><button class="btn sm primary" data-act="fileSave" data-a="${esc(n)}">Save</button><button class="btn sm ghost" data-act="fileOpen" data-a="${esc(n)}">Close</button><span class="small muted">Text up to 1 MB opens here; anything else downloads.</span></div>`
					: `<p class="small muted">${esc(n)} is not text, so it is not shown here. <button class="ulink" data-act="fileDownload" data-a="${esc(n)}">Download it</button>.</p>`}</div>` : ''}`
			}).join('') || `<p class="empty" style="padding:28px 0">${q ? 'Nothing here matches.' : 'This folder is empty. Drop files here, or Upload.'}</p>`}
		</div>
		<p class="small muted" style="margin-top:10px">Drop files anywhere on this list to upload them here. ${esc(v.id)} is shared by ${v.parts.map(esc).join(' and ')}: a change is seen by each at once.</p>

		<section class="sec" style="margin-top:34px">
			<div class="sec-h"><h2 class="h2">SFTP for ${esc(v.id)} ${on ? '<span class="tag ok">On until 5 December</span>' : '<span class="tag">Off</span>'}</h2>
				${on ? `<button class="btn sm" data-act="sftpOff" data-a="${v.id}">Turn off</button>` : `<button class="btn sm" data-act="sftpOn" data-a="${v.id}">Turn on for 7 days</button>`}</div>
			${on ? `<div class="kv-grid">
				<span class="muted">Host</span><span class="mono">apps-01.kraftysprouts.app</span>
				<span class="muted">Port</span><span class="mono">2222</span>
				<span class="muted">User</span><span class="mono">${esc(a.id)}-${esc(v.id)}</span>
				<span class="muted">Sign in with</span><span>Your SSH key (Kingsley's laptop) <button class="ulink small">Use a password instead</button></span>
			</div>
			<p class="small muted" style="margin-top:8px">Only ${esc(v.id)} is reachable, nothing else on the server. Every login and every change is in Activity. It turns off by itself on 5 December.</p>`
			: `<p class="muted">For FileZilla, an editor or a script. It reaches only this volume, signs in with your SSH key, and turns off by itself after 7 days.</p>`}
		</section>`
}
INPUT.fileQ = (v) => { S.ui.fileQ = v; render() }
