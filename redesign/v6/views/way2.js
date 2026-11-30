// The Stackstead way, second version (owner, 2026-11-29: "why this has been in
// the list of tab ... i want to know its function and purpose as well"; folding
// it into Overview approved with the settings structure, see redesign/README.md).
//
// Its purpose: how an app fits what Stackstead expects of an app (To do), what
// it keeps doing its own way on purpose (Exceptions), and what Stackstead does
// for it. Something to look at now and then, not every day, so it is not a tab:
// - the tab leaves the row;
// - Overview's existing card says what is next and opens the page;
// - the page says in one line what it is for, with a way back to Overview.
// Opens at #/app/<app>/overview-3 (Overview with the card) and #/app/<app>/way-2.

/** The tabs this version hides. */
const WAY2_TABS = ['overview-3', 'way-2']

/** Overview v2 with the card saying what is next. */
function tabOverview3(a, r) {
	const todo = a.todo.filter((t) => !t.done)
	const next = todo[0]
	const card = `<div class="blk"><p class="lbl">The Stackstead way ${hint('How ' + a.name + ' fits what Stackstead expects of an app, and what Stackstead does for it. Something to finish once, not to watch.')}</p>
		<div class="row-flex" style="gap:10px;flex-wrap:nowrap">${ring(a.todo.length - todo.length, a.todo.length).replace('class="ring"', 'class="ring" style="width:34px;height:34px"')}<p class="val">${todo.length ? plural(todo.length, 'To do', 'To do') + ' left' : 'Follows it'}${a.exceptions.length ? ', ' + plural(a.exceptions.length, 'exception') : ''}</p></div>
		${next ? `<p class="note" style="margin-top:6px">Next: ${esc(next.t)}</p>` : a.exceptions.length ? `<p class="note" style="margin-top:6px">Kept on purpose: ${esc(a.exceptions[0].t)}</p>` : ''}
		<a class="link small" href="#/app/${a.id}/way-2">Open</a></div>`
	return tabOverview2(a, r).replace(/<div class="blk"><p class="lbl">The Stackstead way<\/p>[\s\S]*?<a class="link small" href="#\/app\/[^"]*\/way">Open<\/a><\/div>/, card)
}

/** The page the card opens: what it is for, then the first version's content. */
function tabWay2(a, r) {
	return `<a class="link small row-flex" style="gap:6px;display:inline-flex" href="#/app/${a.id}/overview-3">${ic('back', 'sm')}Overview</a>
		<h2 class="h2" style="margin-top:10px">The Stackstead way</h2>
		<p class="muted" style="max-width:640px;margin:4px 0 22px">How ${esc(a.name)} fits what Stackstead expects of an app. Each To do done is one less thing that can break on a deploy.</p>
		${tabWay(a, r)}`
}
