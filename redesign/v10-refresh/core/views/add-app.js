// App creation draft state, capacity and repository readings for the offline preview.
VIEWS.new=r=>r.id==='server'?VIEWS.joinServer():createApp10()
function resetAdd() {
	S.add = { source:'gh', owner:'', image:'', port:'', compose:'', q: '', repo: null, shown: 0, server: null, from: null, keep: {}, mem: {}, vals: {}, addr: 'stackstead', own: '', auto: true, gate: true, backup: null, phase: 'pick', dep: null }
}
resetAdd()
INPUT.addQ = (v) => { S.add.q = v; render() }
INPUT.addVal = (v, el) => { S.add.vals[el.dataset.k] = v; drawSummary() }
INPUT.addOwn = (v) => { S.add.own = v; drawSummary() }

function chosenRead() { return S.add.custom || (S.add.repo ? READS[S.add.repo] : null) }
function addParts() {
	const rd = chosenRead()
	if (!rd) return []
	const out = rd.parts.map((p) => ({ ...p, mem: S.add.mem[p.id] || p.mem }))
	for (const lo of rd.leftOut) if (S.add.keep[lo.id]) out.push({ id: lo.id, name: lo.name, kind: 'proxy', line: 'Kept anyway: an exception', mem: S.add.mem[lo.id] || lo.mem, kept: true })
	return out
}
const addTotal = () => sum(addParts(), (p) => p.mem)
function bestServer() {
	const need = addTotal()
	const fits = hosts().filter((h) => freeMb(h) >= need)
	if (!fits.length) return null
	return fits.find((h) => h.id === 'test-01' && need <= 512) || fits.sort((x, y) => freeMb(y) - freeMb(x))[0]
}
ACT.pickRepo = (id) => {
	const r = S.repos.find((x) => x.id === id)
	if (r.added) { go('app/' + r.added); return }
	const pending=pendingMove10(id)
	if(pending)return go('move/'+pending.id)
	const draft=S.add; S.add.repo = id; S.add.shown = 0; S.add.phase = 'reading'; S.add.keep = {}; S.add.mem = {}; S.add.vals = {}; S.add.error = null
	render()
	const step = () => {
		if (draft!==S.add || S.add.repo !== id || S.add.phase !== 'reading') return
		S.add.shown++
		if (S.add.shown >= READS[id].found.length) {
			S.add.phase = 'ready'
			const fit = bestServer()
			S.add.server = S.add.from && freeMb(srvOf(S.add.from)) >= addTotal() ? S.add.from : fit ? fit.id : null
			S.add.backup = READS[id].data
			render()
			startReview10()
			return
		}
		render()
		setTimeout(step, 255)
	}
	setTimeout(step, 255)
}
ACT.addAnother = () => backToSources10()
ACT.addKeep = (id) => { S.add.keep[id] = !S.add.keep[id]; const best = bestServer(); if (!S.add.server || freeMb(srvOf(S.add.server)) < addTotal()) S.add.server = best ? best.id : null; render() }
ACT.addServer = (id) => { if (freeMb(srvOf(id)) < addTotal()) return; S.add.server = id; render() }
ACT.addAddr = (v) => { S.add.addr = v; render() }
ACT.addMem = (v) => { const [pid, mb] = v.split(':'); S.add.mem[pid] = +mb; render() }
ACT.addFlag = (k) => { S.add[k] = !S.add[k]; render() }

function nameOf() { if(S.add.custom)return S.add.custom.name; const r = S.repos.find((x) => x.id === S.add.repo); return r ? r.name : '' }
function missing() { const rd = chosenRead(); return rd ? rd.vars.filter((v) => v.to === 'need' && !(S.add.vals[v.k] || '').trim()) : [] }

// The identity editor wraps completion so that draft icons follow the new app.
function addFinish(){completeDeployment10()}
