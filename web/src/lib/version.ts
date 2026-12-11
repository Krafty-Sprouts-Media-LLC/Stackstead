// A version as people read it, in every list, header and dialog: the tag,
// then the digest shortened like a commit ("latest · e831a13"). A deploy built
// from Git shows its commit instead. The full digest stays in the title, so it
// can be read on hover.

/**
 * The version of a deployment: its commit when it was built from Git, else
 * its tag. An image deploy can carry a stale commit field, so the source is
 * checked, as the deployment list does.
 */
export function deployVersion(d: {
	tag: string
	source?: string
	commit?: string | null
	label?: string | null
	status?: string
	state?: string
}): string {
	// An image update says what it did, never a version number or commit (#1638).
	return updateWords(d) ?? versionLabel(d.tag, d.source === 'git' ? d.commit : null)
}

/**
 * A tag as people read it: a built part's tag is `<40-character sha>@sha256:...`
 * (#1800) and reads as the sha's first 7 characters; any other tag loses only
 * its digest. The digest stays in a title, where one is given.
 */
export function shortTag(tag: string): string {
	const name = tag.split('@')[0]
	return isBuiltTag(name) ? name.slice(0, 7) : name
}

/** Whether a tag is a built part's: its commit (40 hex characters), alone or pinned with its digest (#1800). */
export function isBuiltTag(tag: string): boolean {
	return /^[0-9a-f]{40}(@|$)/i.test(tag)
}

/** The short form of a deploy's version. `tag` is `name@sha256:digest` or just `name`. */
export function versionLabel(tag: string, commit?: string | null): string {
	if (commit) return commit.slice(0, 7)
	const at = tag.indexOf('@')
	const name = at < 0 ? tag : tag.slice(0, at)
	if (isBuiltTag(name)) return name.slice(0, 7)
	const digest = at < 0 ? '' : tag.slice(at + 1).replace(/^sha256:/, '')
	if (!digest) return name
	const short = digest.slice(0, 7)
	return name ? `${name} · ${short}` : short
}

/**
 * The words for an image update of a database part (internal/deploys
 * dbupdate.go labels it "Update Redis 8.12.1 → 8.12.2"; before 1.13.4,
 * "Updated to Redis 8.12.2"), or null for any other deploy. An update
 * changes no code, so it shows these and never a commit (#1638). state is
 * the deploy's status or state.
 */
export function updateWords(d: { label?: string | null; state?: string; status?: string }): string | null {
	const label = d.label ?? ''
	const from = /^Update (.+?) (\S+) → (\S+)$/.exec(label)
	const to = from ? null : /^Updated to (.+) (\S+)$/.exec(label)
	if (!from && !to) return null
	const name = from ? from[1] : (to as RegExpExecArray)[1]
	const version = from ? from[3] : (to as RegExpExecArray)[2]
	const state = d.state ?? d.status ?? ''
	if (['succeeded', 'partial'].includes(state)) return `Updated ${name} to ${version}`
	if (['queued', 'running', 'waiting'].includes(state)) return from ? label : `Updating ${name} to ${version}`
	return from ? label : `Update ${name} to ${version}`
}

/** What Home says of a running image update ("is updating Redis 8.12.1 → 8.12.2"), or null for any other deploy. */
export function isUpdatingWords(label?: string | null): string | null {
	const words = updateWords({ label, state: 'running' })
	return words ? `is ${words.replace(/^Updat(?:ing|e) /, 'updating ')}` : null
}

/** What a top-bar pill says of one running deploy: "Updating Redis" for an image update, else "<app> deploying". */
export function runningWords(d: { projectName: string; label?: string | null; status?: string }): string {
	const words = updateWords({ label: d.label, state: 'running' })
	const m = words && /^Updat(?:ing|e) (.+?)(?: to \S+| \S+ → \S+)$/.exec(words)
	return m ? `Updating ${m[1]}` : `${d.projectName} deploying`
}
