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

// The escapes read inside double quotes, as dotenv reads them. Any other
// backslash is kept as it is, so a Windows path pasted in quotes survives.
const ESCAPES: Record<string, string> = { n: '\n', r: '\r', t: '\t', '"': '"', '\\': '\\' }

/**
 * Reads one value from `rest` (the text after `=`), going on to the following
 * lines while a quote is still open: a double-quoted value reads the escapes
 * above and may run over several lines; a single-quoted one is taken exactly
 * as written; an unquoted one ends at a space then #, which starts a comment.
 * Returns the value and how many extra lines it used.
 */
function readValue(rest: string, next: string[]): { value: string; used: number } {
	const v = rest.trimStart()
	const q = v[0]
	if (q === '"' || q === "'") {
		let out = ''
		let text = v.slice(1)
		let used = 0
		for (;;) {
			for (let i = 0; i < text.length; i++) {
				const c = text[i]
				if (q === '"' && c === '\\' && i + 1 < text.length) {
					const e = text[i + 1]
					out += ESCAPES[e] ?? c + e
					i++
				} else if (c === q) {
					return { value: out, used }
				} else {
					out += c
				}
			}
			// No closing quote on this line: the value carries on, with its new line.
			if (used >= next.length) break
			out += '\n'
			text = next[used]
			used++
		}
		// Never closed: read the first line as an unquoted value instead.
	}
	const line = v.split(/\r?\n/)[0]
	const hash = line.search(/\s#/)
	return { value: (hash >= 0 ? line.slice(0, hash) : line).trim(), used: 0 }
}

/**
 * Reads .env text. Blank lines, # comments and lines with no = are skipped;
 * `export ` is dropped; a quoted value loses its quotes and may run over
 * several lines (see readValue). A name that is not a valid variable name is
 * listed in `bad`, not changed. Later lines win over earlier ones with the
 * same name, as a shell would read them.
 */
export function parseEnv(text: string): EnvRead {
	const byName = new Map<string, string>()
	const bad: string[] = []
	const rows = text.split(/\r?\n/)
	for (let i = 0; i < rows.length; i++) {
		const line = rows[i].trim()
		if (!line || line.startsWith('#') || !line.includes('=')) continue
		const at = line.indexOf('=')
		const name = line
			.slice(0, at)
			.replace(/^export\s+/, '')
			.trim()
		const { value, used } = readValue(line.slice(at + 1), rows.slice(i + 1))
		i += used
		if (!NAME_OK.test(name)) {
			bad.push(name)
			continue
		}
		byName.set(name, value)
	}
	return { lines: [...byName].map(([name, value]) => ({ name, value })), bad }
}

/** True when a name box holds a whole .env, not one name: it has a new line or an =. */
export function looksLikeEnv(text: string): boolean {
	return /\n|=/.test(text)
}

/**
 * A value written so readValue gives back exactly the same value: as it is
 * when nothing in it needs care, otherwise in double quotes with \, ", new
 * lines, returns and tabs escaped, so it always stays on one line.
 */
function quoteValue(v: string): string {
	if (v === '' || !/[\s#"'\\=]/.test(v)) return v
	const esc = v
		.replace(/\\/g, '\\\\')
		.replace(/"/g, '\\"')
		.replace(/\n/g, '\\n')
		.replace(/\r/g, '\\r')
		.replace(/\t/g, '\\t')
	return `"${esc}"`
}

/** One part's values as .env text. Secrets are not here: they are changed in the list. */
export function formatEnv(lines: EnvLine[], secrets: string[]): string {
	const out = lines.map((l) => `${l.name}=${quoteValue(l.value)}`)
	for (const s of secrets) out.push(`# ${s} is a secret: change it in the list`)
	return out.join('\n')
}

/** A group of a file's lines, under a comment line that says where they go; '' for lines under none. */
export type EnvGroup = { heading: string; lines: EnvLine[] }

/** Groups of values as .env text, each under its heading, with an empty line between them (#2449). */
export function formatGroups(groups: EnvGroup[]): string {
	return groups
		.filter((g) => g.lines.length > 0)
		.map((g) => (g.heading ? `# ${g.heading}\n` : '') + formatEnv(g.lines, []))
		.join('\n\n')
}

/**
 * Reads back what formatGroups wrote, after someone edited it: the lines under
 * each of the headings given, and under '' those above the first. Any other
 * comment is only a comment. The same heading twice is one group.
 */
export function readGroups(text: string, headings: string[]): { groups: EnvGroup[]; bad: string[] } {
	const parts = new Map<string, string[]>([['', []]])
	let at = ''
	for (const row of text.split(/\r?\n/)) {
		const h = headings.find((x) => x && row.trim() === `# ${x}`)
		if (h) {
			at = h
			if (!parts.has(h)) parts.set(h, [])
		} else parts.get(at)?.push(row)
	}
	const bad: string[] = []
	const groups = [...parts].map(([heading, rows]) => {
		const read = parseEnv(rows.join('\n'))
		bad.push(...read.bad)
		return { heading, lines: read.lines }
	})
	return { groups, bad }
}

/** What differs between the lines a file started with and the lines it was saved with: new and changed ones. */
export function envChanges(before: EnvLine[], after: EnvLine[]): EnvLine[] {
	const had = new Map(before.map((l) => [l.name, l.value]))
	return after.filter((l) => had.get(l.name) !== l.value)
}

/** Names that usually hold a secret. */
const SECRET_NAME = /PASS|SECRET|TOKEN|KEY|PRIVATE|CREDENTIAL|AUTH|DSN|SALT|SIGNING/i

/**
 * True when a pasted variable should be kept secret: its name says so, or its
 * value is a private key, an address with a password in it, or a long random
 * string such as an API token (#989). Erring on the side of secret: a secret
 * can be shown on purpose, a value shown in clear can't be unseen.
 */
export function looksSecret(name: string, value: string): boolean {
	if (SECRET_NAME.test(name)) return true
	if (/-----BEGIN [A-Z ]*(PRIVATE KEY|CERTIFICATE)-----/.test(value)) return true
	// An address whose password is a reference, postgres://app:${DB_PASSWORD}@db,
	// is not: the server fills it in, and the value it reads is hidden if secret.
	const pass = /^[a-z][a-z0-9+.-]*:\/\/[^/\s:@]+:([^/\s@]+)@/i.exec(value)
	if (pass && !/^\$\{[A-Za-z_][A-Za-z0-9_]*\}$/.test(pass[1])) return true
	const v = value.trim()
	return (
		v.length >= 24 &&
		!/\s/.test(v) &&
		/^[A-Za-z0-9+/_=.-]+$/.test(v) &&
		/[A-Za-z]/.test(v) &&
		/\d/.test(v) &&
		!/^https?:/i.test(v) &&
		!/^\d+(\.\d+)*$/.test(v)
	)
}

/** True when a value points at localhost, which inside a part is only the part itself. */
export function pointsAtLocalhost(value: string): boolean {
	return /(^|[/@=\s])(localhost|127(\.\d{1,3}){3}|\[?::1\]?)([:/\s?]|$)/i.test(value)
}
