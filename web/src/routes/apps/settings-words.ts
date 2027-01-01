// The words an app's Settings use (redesign/app-settings, #2463): each setting by its key, named for
// what it does, with the name developers know it by beside it for the search and for experts. The
// settings themselves, who may change them and how they save are the lines of AppSettings.tsx; a line
// that is not here keeps its own words.
import type { GlyphName } from '@/components/glyph'
import type { Line, SettingsSection } from '@/routes/settings/engine'

interface Words {
	label: string
	/** One plain sentence, in place of the line's own. The line's own goes behind the ⓘ. */
	hint?: string
	/** What developers call it. */
	also?: string
	/** Folded under "for experts". */
	expert?: boolean
}

/** What the whole app shares. */
export const APP_WORDS: Record<string, Words> = {
	icon: { label: 'Icon', hint: 'Shown wherever the app is.' },
	appName: { label: 'Name', hint: 'What everyone sees.' },
	what: { label: 'What it is', hint: 'One line, shown under its name.', also: 'Description' },
	server: { label: 'Where it runs', hint: 'To move it, open the server and choose Move an app here.' },
	id: {
		label: 'Its ID',
		hint: 'What it is called on the server. It stays the same when you rename or move it.',
		also: 'Environment ID',
	},
	onServer: {
		label: 'What it has on the server',
		hint: 'Its running copies, its files and data, and its network.',
		also: 'Volumes, containers, network, docker',
	},
	source: { label: 'Where the code comes from', also: 'Source' },
	repo: { label: 'Where the code comes from', also: 'Repository, Dockerfile, build folder, watch paths' },
	image: { label: 'Image it runs', hint: 'Its name, as whoever publishes it gives it.', also: 'Image' },
	tag: { label: 'Version it runs', also: 'Tag' },
	login: { label: 'Sign-in for a private image', also: 'Registry login', expert: true },
	branch: { label: 'Branch it follows', also: 'Git branch' },
	tags: {
		label: 'Only marked versions',
		hint: 'Such as v*. Empty means every push.',
		also: 'Deploy only tagged versions',
		expert: true,
	},
	where: {
		label: 'Where it is built',
		hint: 'Building on GitHub spares your server.',
		also: 'Build',
		expert: true,
	},
	checks: {
		label: 'Wait for GitHub’s tests',
		hint: 'Only goes online once they pass.',
		also: 'Checks',
		expert: true,
	},
	ci: {
		label: 'Let your own build put it online',
		hint: 'For a repository that builds its own image.',
		also: 'Deploy from CI',
		expert: true,
	},
	release: {
		label: 'Command to run before each new version',
		hint: 'Often prepares the database.',
		also: 'Release command, migrations',
		expert: true,
	},
	zero: {
		label: 'Change versions without a break',
		hint: 'Turn off only if two may never run at once.',
		also: 'No downtime',
		expert: true,
	},
	group: {
		label: 'Parts that change together',
		hint: 'Parts made from the same code go online as one.',
		also: 'Deploy group, before and after commands',
		expert: true,
	},
	self: {
		label: 'This app may update itself',
		hint: 'For an app with its own Update button, such as Teme.',
		also: 'Self-update, updater, deploy token',
	},
	selfPart: {
		label: 'Which part updates it',
		hint: 'The one its maker says. Only one can.',
		also: 'Updater',
		expert: true,
	},
	selfVar: {
		label: 'Where it reads its key',
		hint: 'The name the app’s maker chose.',
		also: 'Deploy token variable',
		expert: true,
	},
	plan: {
		label: 'Plan',
		hint: 'Its databases and files are copied together. Plans are made on Backups.',
		also: 'Backup schedule',
	},
	incl: { label: 'What is copied', also: 'Includes', expert: true },
	now: { label: 'Back up now' },
	nWhere: { label: 'When it stops working', also: 'Its outages go to' },
	nLess: {
		label: 'It can wait for the morning',
		hint: 'For an app whose trouble need not wake you.',
		also: 'This app matters less',
	},
	nPeople: { label: 'Who else is told', also: 'Also tell' },
	nAddLimit: {
		label: 'My own alerts',
		hint: 'Such as: memory over 80% for 5 minutes.',
		also: 'Limits',
	},
	nProd: {
		label: 'Which copy is the real one',
		hint: 'The one your visitors use.',
		also: 'Production',
		expert: true,
	},
}

/** What only one part has. */
export const PART_WORDS: Record<string, Words> = {
	memory: {
		label: 'Memory',
		hint: 'The most it may use. Above it, it is restarted.',
		also: 'RAM, memory limit',
	},
	mem: { label: 'Memory', hint: 'The most it may use. Its data stays.', also: 'RAM, memory limit' },
	cpu: {
		label: 'Processor',
		hint: 'The most it may use, so it cannot slow the others.',
		also: 'CPU limit',
		expert: true,
	},
	copies: {
		label: 'Copies running at once',
		hint: 'Two or more share the visitors, and one can fail without anyone noticing.',
		also: 'Replicas',
	},
	shm: {
		label: 'Memory for a built-in browser',
		hint: 'Only for apps that open web pages themselves, to make pictures or PDFs.',
		also: 'Shared memory, /dev/shm',
		expert: true,
	},
	check: {
		label: 'How Stackstead checks it',
		hint: 'Visitors only get a new version that passes.',
		also: 'Health check',
	},
	path: { label: 'Page to open', hint: 'If it answers, the part works.', also: 'Health check path' },
	wait: {
		label: 'Time it gets to start',
		hint: 'After that, the old version stays.',
		also: 'Timeout',
		expert: true,
	},
	after: { label: 'Start it after', hint: 'Parts that must work first.', also: 'Start order', expert: true },
	zero: APP_WORDS.zero,
	partName: { label: 'Its name', hint: 'The other parts find it by this name.' },
	id: {
		label: 'ID of this part',
		hint: 'What it is called on the server. It never changes.',
		also: 'Service ID',
	},
	schedule: {
		label: 'Run it only at certain times',
		hint: 'It starts, does its work and stops until the next time.',
		also: 'Schedule, cron',
	},
	command: {
		label: 'Command that starts it',
		hint: 'Empty means the usual one.',
		also: 'Start command',
		expert: true,
	},
	port: { label: 'Door it listens on', hint: 'A number the app’s maker chose.', also: 'Port', expert: true },
	user: { label: 'Run it as', hint: 'Empty means the image’s own user.', also: 'Run as user', expert: true },
	grace: {
		label: 'Time to finish before it stops',
		hint: 'So it can end what it is doing.',
		also: 'Stop grace period',
		expert: true,
	},
	volumes: {
		label: 'Folders it keeps',
		hint: 'Files here stay when a new version goes online.',
		also: 'Volumes',
	},
	ports: {
		label: 'Doors that are not a website',
		hint: 'For mail or devices. Websites do not need one.',
		also: 'Published ports',
		expert: true,
	},
	private: { label: 'Visitors', expert: true },
	domains: { label: 'Its addresses', hint: 'They are on Addresses.' },
	img: { label: 'What it runs', also: 'Image' },
	bk: { label: 'Its backups', hint: 'Copied with the rest of the app.' },
	protect: {
		label: 'Protect it from deletion',
		hint: 'While this is on, nobody can delete it.',
	},
	engine: {
		label: 'Database',
		hint: 'Small updates are offered, never installed by themselves.',
		also: 'Engine',
	},
	'own-logs': {
		label: 'Heavy logs about itself',
		hint: 'They take memory your apps need. Off is best.',
		also: 'metric_log, trace_log, text_log, system logs',
	},
	'exact-version': { label: 'Version', hint: 'Read from the running database.', also: 'Exact version' },
	version: {
		label: 'Move to a newer version',
		hint: 'Tried on a copy first. The old data is kept 7 days.',
		also: 'Major version, line',
		expert: true,
	},
	pgvector: {
		label: 'Search by meaning',
		hint: 'For apps with AI search. Once on, it stays on.',
		also: 'pgvector',
		expert: true,
	},
	redisMemory: {
		label: 'How much it may keep',
		hint: 'Before what is below applies. A change restarts it once.',
		also: 'maxmemory, Redis memory limit',
	},
	redisPolicy: {
		label: 'When it is full',
		hint: 'Refusing new data is safest. A change restarts it once.',
		also: 'maxmemory policy, noeviction, allkeys-lru',
	},
	redisPersistence: {
		label: 'What it keeps after a restart',
		hint: 'A change restarts it once.',
		also: 'Persistence, aof, rdb',
	},
	tunnel: {
		label: 'Developers may open it from their computer',
		hint: 'Owners and admins always can.',
		also: 'Tunnel',
	},
	'reach-from-computer': {
		label: 'Open it from your computer',
		hint: 'For a database program. A private way in; each use is in Activity.',
		also: 'Tunnel, connect',
	},
}

/** A line in the page's words: its own sentence is kept behind the ⓘ, and its own name for the search. */
export function plain(l: Line, words: Record<string, Words>): Line {
	const w = words[l.k]
	if (!w) return l
	// Its old name too, unless one of the two already says it.
	const said = `${w.label}, ${w.also ?? ''}`.toLowerCase().includes(l.label.toLowerCase())
	const also = [w.also, said ? undefined : l.label].filter(Boolean).join(', ')
	return {
		...l,
		label: w.label,
		// What a line says about its own state (where a value comes from, why it waits) is never hidden.
		hint: l.hint ?? w.hint,
		tip: l.tip,
		also: also || undefined,
		expert: w.expert,
	}
}

/** A group under its new name, in the order the page shows them. Groups named alike become one. */
interface Place {
	/** The groups of AppSettings.tsx it holds. */
	from: string[]
	id: string
	name: string
	glyph: GlyphName
}

const APP_PLACES: Place[] = [
	{ from: ['general'], id: 'general', name: 'About this app', glyph: 'info' },
	{ from: ['code', 'deploys'], id: 'code', name: 'New versions', glyph: 'rocket' },
	{ from: ['backups'], id: 'backups', name: 'Backups', glyph: 'download' },
	{ from: ['notify'], id: 'notify', name: 'Tell me when', glyph: 'bell' },
	{ from: ['danger'], id: 'danger', name: '', glyph: 'alert' },
]
const PART_PLACES: Place[] = [
	{ from: ['size'], id: 'size', name: 'Size', glyph: 'chart' },
	{ from: ['health'], id: 'health', name: 'Checking that it works', glyph: 'check' },
	{ from: ['run', 'visitors'], id: 'run', name: 'How it runs', glyph: 'cog' },
	{ from: ['engine', 'image', 'manage'], id: 'engine', name: 'What runs', glyph: 'database' },
	{ from: ['users'], id: 'users', name: 'Who can use it', glyph: 'users' },
	{ from: ['code', 'deploys'], id: 'code', name: 'New versions', glyph: 'rocket' },
	{ from: ['backups'], id: 'backups', name: 'Its backups', glyph: 'download' },
	{ from: ['danger'], id: 'danger', name: '', glyph: 'alert' },
]

/**
 * The groups as the page shows them. A group no place names comes last under its own name, so a
 * setting added later is never lost. The list of an app's parts is left out: the choice at the top
 * is that list.
 */
export function arrange(of: 'app' | 'part', secs: SettingsSection[]): SettingsSection[] {
	const places = of === 'app' ? APP_PLACES : PART_PLACES
	const words = of === 'app' ? APP_WORDS : PART_WORDS
	const put = (s: SettingsSection) => ({ ...s, lines: s.lines?.map((l) => plain(l, words)) })
	const placed = places.flatMap((at) => {
		const mine = at.from.flatMap((id) => secs.filter((s) => s.id === id)).map(put)
		const lines = mine.filter((s) => !s.custom)
		// A group that draws itself keeps its own card; the others with its name become one.
		return [
			...mine.filter((s) => s.custom).map((s) => ({ ...s, name: at.name || s.name, glyph: at.glyph })),
			...(lines.length
				? [
						{
							...lines[0],
							id: at.id,
							name: at.name || lines[0].name,
							glyph: at.glyph,
							alias: lines.flatMap((s) => [s.name, ...(s.alias ?? [])]),
							lines: lines.flatMap((s) => s.lines ?? []),
						},
					]
				: []),
		]
	})
	const known = new Set([...places.flatMap((x) => x.from), ...(of === 'app' ? ['parts'] : [])])
	return [...placed, ...secs.filter((s) => !known.has(s.id)).map(put)]
}

/** Where the group an older address names is now. */
export const placeOf = (of: 'app' | 'part', id?: string) =>
	(of === 'app' ? APP_PLACES : PART_PLACES).find((x) => x.from.includes(id ?? ''))?.id ?? id

/** Stop, or Start: of the app (stop-<id>) or of a database (stop). */
export const isStop = (l: Line) => l.type === 'action' && /^stop(-|$)/.test(l.k)

/** The groups without Stop, which is a button at the top; what is left of the last one is named for it. */
export function withoutStop(secs: SettingsSection[], name: string): SettingsSection[] {
	return secs.flatMap((s) => {
		const lines = s.lines ?? []
		// Someone who may not stop it still sees why, where the setting was.
		if (!lines.some((l) => isStop(l) && l.run)) return [s]
		const left = lines.filter((l) => !isStop(l))
		if (left.length === 0 && !s.custom) return []
		if (!s.danger) return [{ ...s, lines: left }]
		const deletes = left.some((l) => l.danger)
		return [
			{
				...s,
				lines: left,
				name: deletes ? `Delete ${name}` : 'Keeping it safe',
				glyph: deletes ? s.glyph : ('lock' as const),
				danger: deletes,
				caution: deletes ? s.caution : undefined,
			},
		]
	})
}
