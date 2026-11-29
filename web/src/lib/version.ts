// A version as people read it, in every list, header and dialog: the tag,
// then the digest shortened like a commit ("latest · e831a13"). A deploy built
// from Git shows its commit instead. The full digest stays in the title, so it
// can be read on hover.

/**
 * The version of a deployment: its commit when it was built from Git, else
 * its tag. An image deploy can carry a stale commit field, so the source is
 * checked, as the deployment list does.
 */
export function deployVersion(d: { tag: string; source?: string; commit?: string | null }): string {
	return versionLabel(d.tag, d.source === 'git' ? d.commit : null)
}

/** The short form of a deploy's version. `tag` is `name@sha256:digest` or just `name`. */
export function versionLabel(tag: string, commit?: string | null): string {
	if (commit) return commit.slice(0, 7)
	const at = tag.indexOf('@')
	const name = at < 0 ? tag : tag.slice(0, at)
	const digest = at < 0 ? '' : tag.slice(at + 1).replace(/^sha256:/, '')
	if (!digest) return name
	const short = digest.slice(0, 7)
	return name ? `${name} · ${short}` : short
}
