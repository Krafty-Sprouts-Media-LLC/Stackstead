// The part picker of the second versions of Variables, Deployments and Logs
// (#900, #901, #904; owner, 2026-11-29: "what if there are more parts?").
// Up to five parts: a row of buttons. More: one Part menu, Every part first,
// then the parts grouped as the parts map groups them, Runs its code and Keeps
// its data, each with an optional count (errors on Logs). Dokploy, Zeabur and
// ServerOS pick a part from a menu too; none keeps a button per part.

/** An app's parts for the second versions: Bingegy also gets its three worker
 * roles, as the real app has them (#722), without changing the shared data
 * the first versions draw from. */
function partsOf2(a) {
	const ps = a.parts.filter((p) => !p.external)
	if (a.id !== 'bingegy' || ps.some((p) => p.id === 'worker')) return ps
	const w = (id, name, tech) => ({ id, name, kind: 'worker', tech })
	const at = ps.findIndex((p) => p.id === 'web') + 1
	return [...ps.slice(0, at), w('worker', 'Worker', 'Core jobs'), w('worker-ed', 'Worker editorial', 'Editorial jobs'), w('worker-media', 'Worker media', 'Images and video'), ...ps.slice(at)]
}

/** The picker: buttons for five parts or fewer, a grouped menu above that.
 * act is the ACT name called with the part id (or 'all'); counts is an
 * optional { partId: number } shown beside each name. allLabel names the
 * first choice: "Every part", or "The app" on Settings (settings2.js). */
function partPick(parts, current, act, counts = {}, prefix = '', allLabel = 'Every part') {
	const label = (p) => esc(p.name) + (counts[p.id] ? ` · ${counts[p.id]}` : '')
	if (parts.length <= 5) {
		return `<div class="seg" role="group" aria-label="Part">
			<button class="${current === 'all' ? 'on' : ''}" data-act="${act}" data-a="${prefix}all">${esc(allLabel)}</button>
			${parts.map((p) => `<button class="${current === p.id ? 'on' : ''}" data-act="${act}" data-a="${prefix}${p.id}">${label(p)}</button>`).join('')}
		</div>`
	}
	const code = parts.filter((p) => isCompute(p)), data = parts.filter((p) => !isCompute(p))
	const opt = (p) => `<option value="${p.id}" ${current === p.id ? 'selected' : ''}>${label(p)}</option>`
	return `<label class="row-flex" style="gap:8px;flex-wrap:nowrap"><span class="small muted">Part</span>
		<select class="input" style="width:auto;min-width:200px;height:32px" aria-label="Part" onchange="ACT['${act}']('${prefix}' + this.value)">
			<option value="all" ${current === 'all' ? 'selected' : ''}>${esc(allLabel)}${allLabel === 'Every part' ? ' (' + parts.length + ')' : ''}</option>
			${code.length ? `<optgroup label="Runs its code">${code.map(opt).join('')}</optgroup>` : ''}
			${data.length ? `<optgroup label="Keeps its data">${data.map(opt).join('')}</optgroup>` : ''}
		</select></label>`
}
