// Turns a link from one guide to another, written as its file ("backups.md#restore",
// so it also works when the guide is read on GitHub), into its address on the site.
export function guideLinks(base) {
	const visit = (node, ctx) => {
		const m = /^([a-z0-9-]+)\.md(#.*)?$/.exec(node.url)
		if (m) ctx.setProperty(node, 'url', `${base}/${m[1] === 'index' ? '' : `${m[1]}/`}${m[2] ?? ''}`)
	}
	return { name: 'guide-links', link: visit, definition: visit }
}
