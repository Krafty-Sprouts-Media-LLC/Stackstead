// The parts of Add an app, step 2 (redesign/v7/views/add-app.js .a-part, .out-box): "What it is",
// one row per part with its memory, and "Left out, the Stackstead way", one
// card per part Stackstead already does the job of, with each thing it did and
// where that goes now.
import type { ReactNode } from 'react'
import { Glyph, type GlyphName } from '@/components/glyph'
import { Seg } from '@/components/seg'
import { Tag } from '@/components/tag'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import { bookMb, type Part, size } from '@/routes/apps/add-app-queries'

/** The memory choices a part offers, as the drawing does. */
const MEMORY = [128, 256, 384, 512, 768, 1024, 2048]
/** Larger choices, offered only once a server is chosen and can give them (#1720). */
const LARGE = [3072, 4096, 6144, 8192, 12288, 16384]

/** A found line's `code` as code. */
export function plain(s: string): ReactNode[] {
	return s.split('`').map((x, i) =>
		i % 2 ? (
			<code key={x} className="rounded-5 bg-fill px-1.25 py-px font-mono text-mono">
				{x}
			</code>
		) : (
			x
		),
	)
}

/** A part that was left out and is kept anyway: the app's exception. */
export const isException = (p: Part) => p.kind !== 'left-out' && p.what.startsWith('Left out')

/** A part's icon, as the drawing gives each kind (partIcon). */
function PartIcon({ part }: { part: Part }) {
	const name: GlyphName = part.public
		? 'globe'
		: part.kind === 'database'
			? part.engine === 'redis' || part.engine === 'valkey'
				? 'zap'
				: 'database'
			: 'box'
	return (
		<span className="grid size-7.5 flex-none place-items-center rounded-9 bg-fill text-ink-2">
			<Glyph name={name} className="size-4" />
		</span>
	)
}

/** One part under "What it is": its name and mark, what it is, and how much memory it gets. */
export function PartRow({
	part,
	suggested,
	askPort,
	room,
	beside = false,
	onChange,
}: {
	part: Part
	/** The memory Stackstead suggested, to mark it while it is still chosen. */
	suggested: number | undefined
	/** The port was not found in the repository, so it is asked for. */
	askPort: boolean
	/** Whether the chosen server has room for this part at a memory ceiling of mb (#1619), or null while none is chosen. */
	room: ((mb: number) => boolean) | null
	/** A part built here beside Compose parts that all run images: it may be left out (#1686). */
	beside?: boolean
	onChange: (c: Partial<Part>) => void
}) {
	const p = part
	const exception = isException(p)
	const mark = p.public
		? 'Public'
		: p.kind === 'database'
			? 'Run by Stackstead'
			: exception
				? 'Exception'
				: 'Private'
	// Shared memory counts inside the limit: no size at or under it is offered (#1719).
	const holds = (m: number) => !p.shmMb || m > p.shmMb
	const sizes = [
		...MEMORY.filter((m) => holds(m) && (room === null || room(m) || m === p.memoryMb)),
		...(room === null ? [] : LARGE.filter((m) => holds(m) && room(m))),
	]
	if (!sizes.includes(p.memoryMb)) sizes.push(p.memoryMb)
	sizes.sort((a, b) => a - b)
	return (
		<li data-v7="part" className="flex items-start gap-3.5 border-t border-line py-3.5 first:border-t-0">
			<PartIcon part={p} />
			<div className="min-w-0 flex-1">
				<p>
					<b className="font-bold">{p.kind === 'database' ? engineName(p) : p.name}</b>{' '}
					<Tag
						className={
							exception ? 'bg-warn-soft text-warn' : p.kind === 'database' ? 'bg-ok-soft text-ok' : undefined
						}
					>
						{mark}
					</Tag>
				</p>
				<p data-v7="part-line" className="mt-0.5 text-note text-ink-3">
					{plain(p.what)}
				</p>
				<div className="mt-2 flex flex-wrap items-center gap-2 text-note">
					<span className="text-ink-3">Memory</span>
					<Seg
						small
						label={`Memory for ${p.name}`}
						value={String(p.memoryMb)}
						options={sizes.map((m) => [String(m), size(m)])}
						onChange={(v) => onChange({ memoryMb: Number(v) })}
					/>
					{p.memoryMb === suggested && (
						<Tag brand className="h-4.5">
							suggested
						</Tag>
					)}
					{p.kind === 'build' && askPort && (
						<label htmlFor={`port-${p.name}`} className="ml-2 flex items-center gap-2">
							Port
							<Input
								id={`port-${p.name}`}
								className="h-8 w-24"
								inputMode="numeric"
								value={p.port || ''}
								placeholder="3000"
								onChange={(e) => onChange({ port: Number(e.target.value) || 0 })}
							/>
						</label>
					)}
				</div>
				{!!p.shmMb && (
					<p className="mt-1 text-note text-ink-3">
						{`Its ${size(p.shmMb)} of shared memory counts inside this: pick more than ${size(p.shmMb)}${p.shmVar ? `, or lower ${p.shmVar}` : ''}.`}
					</p>
				)}
				<p data-v7="part-books" className="mt-1 text-note text-ink-3">
					{booksLine(p)}
				</p>
				{(p.kind === 'database' || (p.kind === 'image' && p.engine)) && (
					<Choice
						label={`Run ${p.name} as a plain part`}
						text="Run it as a plain part: no backups, its password is yours to keep"
						on={p.kind === 'image'}
						onChange={(on) => onChange({ kind: on ? 'image' : 'database' })}
					/>
				)}
				{(p.kind === 'image' || (p.kind === 'build' && beside)) && !exception && (
					<Choice
						label={`Leave ${p.name} out`}
						text={
							p.kind === 'build'
								? 'Leave it out: the Compose parts run images and need nothing built here'
								: 'Leave it out (for parts used only in development)'
						}
						on={false}
						onChange={(on) => on && onChange({ kind: 'left-out', what: `Left out. ${p.what}` })}
					/>
				)}
			</div>
		</li>
	)
}

/** A switch with its sentence, under a part. */
function Choice({
	label,
	text,
	on,
	onChange,
}: {
	label: string
	text: string
	on: boolean
	onChange: (on: boolean) => void
}) {
	return (
		<span className="mt-2 flex items-center gap-2 text-note text-ink-2">
			<Switch aria-label={label} checked={on} onCheckedChange={onChange} />
			{text}
		</span>
	)
}

/** Where a thing a left-out part did goes now, as the icon the drawing gives that place (goesIcon). */
function goes(where: string): ReactNode {
	if (/to do/i.test(where)) return <Glyph name="list" size="sm" className="text-brand" />
	if (/address/i.test(where)) return <Glyph name="globe" size="sm" className="text-ok-ink" />
	if (/stackstead/i.test(where)) return <Glyph name="shield" size="sm" className="text-ok-ink" />
	return <Glyph name="check" size="sm" className="text-ink-3" />
}

/**
 * One left-out part: why it is left out, a switch to keep it anyway, and each
 * thing it did beside where that goes now. The server writes each thing as
 * "what it did: where it goes".
 */
export function LeftOutCard({ part, onKeep }: { part: Part; onKeep: (keep: boolean) => void }) {
	const kept = part.kind !== 'left-out'
	const why = part.what.replace(/^Left out[.:]\s*/, '')
	const lines = (part.did ?? []).map((d) => {
		const i = d.indexOf(': ')
		return i < 0 ? { job: d, where: '' } : { job: d.slice(0, i), where: d.slice(i + 2) }
	})
	return (
		<div data-v7="out" className="flex items-start gap-3.5 pt-3.5 pb-1">
			<span className="grid size-7.5 flex-none place-items-center rounded-9 bg-warn-soft text-warn">
				<Glyph name="ban" className="size-4" />
			</span>
			<div className="min-w-0 flex-1">
				<div className="flex flex-wrap items-center justify-between gap-2.5">
					<p>
						<b className="font-bold">{part.name}</b>{' '}
						<span className="text-ink-3">{kept ? 'kept anyway, as an exception' : 'left out'}</span>
					</p>
					<span className="flex flex-wrap items-center gap-2 text-note">
						Keep it anyway
						<Switch aria-label={`Keep ${part.name} anyway`} checked={kept} onCheckedChange={onKeep} />
					</span>
				</div>
				<p className="text-note text-ink-3">{why}</p>
				{!kept && lines.length > 0 && (
					<ul
						data-v7="out-box"
						className="mt-3 rounded-14 bg-fill px-4 py-3.5"
						aria-label={`What ${part.name} did`}
					>
						{lines.map(({ job, where }) => (
							<li
								key={job}
								data-v7="out-row"
								className="grid grid-cols-1 items-center gap-0.5 border-t border-line py-1.75 text-more first:border-t-0 page:grid-cols-out page:gap-2.5"
							>
								<span>
									<span className="mt-0.5 block text-note text-ink-3">{job}</span>
								</span>
								{where ? (
									<>
										<Glyph name="arrow" className="text-ink-3 max-page:hidden" />
										<span className="flex flex-nowrap items-center gap-1.75">
											{goes(where)}
											<span>{where}</span>
										</span>
									</>
								) : null}
							</li>
						))}
					</ul>
				)}
			</div>
		</div>
	)
}

/** A database by what it is, as the drawing names it: "Redis 8", "PostgreSQL 18". */
function engineName(p: Part): string {
	const names: Record<string, string> = {
		postgres: 'PostgreSQL',
		redis: 'Redis',
		valkey: 'Valkey',
		mysql: 'MySQL',
		mariadb: 'MariaDB',
		mongo: 'MongoDB',
	}
	const n = p.engine ? (names[p.engine] ?? p.engine) : p.name
	return p.version ? `${n} ${p.version.split('.')[0]}` : n
}

/**
 * A service only in a Compose profile, which `docker compose up` does not
 * start: left out unless kept, with what it needs kept beside it (#1278).
 */
export function ProfiledCard({ part, onKeep }: { part: Part; onKeep: (keep: boolean) => void }) {
	const kept = part.kind !== 'left-out'
	return (
		<div className="flex items-start gap-3.5 pt-3.5 pb-1">
			<span className="grid size-7.5 flex-none place-items-center rounded-9 bg-fill text-ink-2">
				<Glyph name="box" className="size-4" />
			</span>
			<div className="min-w-0 flex-1">
				<div className="flex flex-wrap items-center justify-between gap-2.5">
					<p>
						<b className="font-bold">{part.name}</b>{' '}
						<span className="text-ink-3">
							{(part.profiles ?? []).length > 0
								? `${kept ? 'kept' : 'left out'}, in the ${(part.profiles ?? []).join(', ')} profile`
								: kept
									? 'kept, to try a Railpack build'
									: 'left out: no app code was found'}
						</span>
					</p>
					<span className="flex flex-wrap items-center gap-2 text-note">
						Keep it
						<Switch aria-label={`Keep ${part.name}`} checked={kept} onCheckedChange={onKeep} />
					</span>
				</div>
				{part.needs && part.needs.length > 0 && (
					<p className="text-note text-ink-3">Needs {part.needs.join(', ')}, kept with it.</p>
				)}
			</div>
		</div>
	)
}

/** What a new part books of its server's memory, and why (#1619): the ceiling above is only its most. */
export function booksLine(p: Part): string {
	const b = bookMb(p)
	const why =
		b.why === 'kind'
			? "Stackstead's measured figure for this kind of part."
			: b.why === 'half'
				? 'half its ceiling, until it has run a day.'
				: 'it has no ceiling, until it has run a day.'
	const each = (p.copies ?? 1) > 1 ? ` Each of its ${p.copies} copies books this.` : ''
	return `Books about ${size(b.mb)}: ${why}${each}`
}
