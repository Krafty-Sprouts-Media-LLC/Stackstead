// Plain .env text for an app's Variables (#969): reading a pasted file into
// name and value pairs, writing a part's values back out as a file, and the
// check for a value that points at localhost. No React here, so each rule is
// tested on its own.

/** The shape the server accepts for a variable name. */
export const NAME_OK = /^[A-Za-z_][A-Za-z0-9_]*$/

/** One line of a .env file. */
export type EnvLine = { name: string; value: string }

/** What reading a .env gave: the lines that are usable, and the names that are not. */
export type EnvRead = { lines: EnvLine[]; bad: string[] }

/** Takes off one matching pair of quotes, and reads \n inside double quotes as the text uses it. */
function unquote(raw: string): string {
	const v = raw.trim()
	if (v.length >= 2 && v[0] === v[v.length - 1] && (v[0] === '"' || v[0] === "'")) return v.slice(1, -1)
	// An unquoted value ends at a space then #, which starts a comment.
	const hash = v.search(/\s#/)
	return hash >= 0 ? v.slice(0, hash).trim() : v
}

/**
 * Reads .env text. Blank lines, # comments and lines with no = are skipped;
 * `export ` is dropped; one pair of quotes round a value is dropped. A name
 * that is not a valid variable name is listed in `bad`, not changed.
 * Later lines win over earlier ones with the same name, as a shell would read them.
 */
export function parseEnv(text: string): EnvRead {
	const byName = new Map<string, string>()
	const bad: string[] = []
	for (const raw of text.split(/\r?\n/)) {
		const line = raw.trim()
		if (!line || line.startsWith('#') || !line.includes('=')) continue
		const at = line.indexOf('=')
		const name = line
			.slice(0, at)
			.replace(/^export\s+/, '')
			.trim()
		if (!NAME_OK.test(name)) {
			bad.push(name)
			continue
		}
		byName.set(name, unquote(line.slice(at + 1)))
	}
	return { lines: [...byName].map(([name, value]) => ({ name, value })), bad }
}

/** True when a name box holds a whole .env, not one name: it has a new line or an =. */
export function looksLikeEnv(text: string): boolean {
	return /\n|=/.test(text)
}

/** A value to write on one line: quoted when it has spaces, quotes, # or no content to keep. */
function quoteValue(v: string): string {
	if (v === '' || !/[\s#"'\\]/.test(v)) return v
	return `"${v.replace(/\\/g, '\\\\').replace(/"/g, '\\"')}"`
}

/** One part's values as .env text. Secrets are not here: they are changed in the list. */
export function formatEnv(lines: EnvLine[], secrets: string[]): string {
	const out = lines.map((l) => `${l.name}=${quoteValue(l.value)}`)
	for (const s of secrets) out.push(`# ${s} is a secret: change it in the list`)
	return out.join('\n')
}

/** What differs between the lines a file started with and the lines it was saved with: new and changed ones. */
export function envChanges(before: EnvLine[], after: EnvLine[]): EnvLine[] {
	const had = new Map(before.map((l) => [l.name, l.value]))
	return after.filter((l) => had.get(l.name) !== l.value)
}

/** True when a value points at localhost, which inside a part is only the part itself. */
export function pointsAtLocalhost(value: string): boolean {
	return /(^|[/@=\s])(localhost|127(\.\d{1,3}){3}|\[?::1\]?)([:/\s?]|$)/i.test(value)
}
