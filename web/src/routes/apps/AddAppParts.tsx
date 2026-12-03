// The parts of Add an app, step 2 (redesign/v6/views/add-app.js): "What it is",
// one row per part with its memory, and "Left out, the Stackstead way", one
// card per part Stackstead already does the job of, with each thing it did and
// where that goes now.
import {
	ArrowRightIcon,
	BanIcon,
	BoxIcon,
	CheckIcon,
	DatabaseIcon,
	GlobeIcon,
	ListChecksIcon,
	ShieldCheckIcon,
} from 'lucide-react'
import type { ReactNode } from 'react'
import { Seg } from '@/components/seg'
import { Tag } from '@/components/tag'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import { cn } from '@/lib/utils'
import { type Part, size } from '@/routes/apps/add-app-queries'

/** The memory choices a part offers, as the drawing does. */
const MEMORY = [128, 256, 384, 512, 768, 1024, 2048]

/** A found line's `code` as code. */
export function plain(s: string): ReactNode[] {
	return s.split('`').map((x, i) =>
		i % 2 ? (
			<code key={x} className="rounded-sm bg-fill px-1 text-note">
				{x}
			</code>
		) : (
			x
		),
	)
}

/** A part that was left out and is kept anyway: the app's exception. */
export const isException = (p: Part) => p.kind !== 'left-out' && p.what.startsWith('Left out')

function PartIcon({ part }: { part: Part }) {
	const Icon = part.public ? GlobeIcon : part.kind === 'database' ? DatabaseIcon : BoxIcon
	return (
		<span className="grid size-7.5 shrink-0 place-items-center rounded-full bg-fill text-ink-3">
			<Icon className="size-4" aria-hidden="true" />
		</span>
	)
}

/** One part under "What it is": its name and mark, what it is, and how much memory it gets. */
export function PartRow({
	part,
	suggested,
	askPort,
	room,
	onChange,
}: {
	part: Part
	/** The memory Stackstead suggested, to mark it while it is still chosen. */
	suggested: number | undefined
	/** The port was not found in the repository, so it is asked for. */
	askPort: boolean
	/** The most memory this part may take on the chosen server, or null while none is chosen. */
	room: number | null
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
	const sizes = MEMORY.filter((m) => room === null || m <= room || m === p.memoryMb)
	if (!sizes.includes(p.memoryMb)) sizes.push(p.memoryMb)
	sizes.sort((a, b) => a - b)
	return (
		<li className="flex items-start gap-3.5 py-3.5">
			<PartIcon part={p} />
			<div className="min-w-0 flex-1">
				<p className="flex flex-wrap items-center gap-2">
					<b className="font-semibold">{p.kind === 'database' ? engineName(p) : p.name}</b>
					<Tag
						className={
							exception
								? 'bg-warn-soft text-warn-ink'
								: p.kind === 'database'
									? 'bg-ok-soft text-ok'
									: undefined
						}
					>
						{mark}
					</Tag>
				</p>
				<p className="mt-0.5 text-note text-ink-3">{plain(p.what)}</p>
				<div className="mt-2 flex flex-wrap items-center gap-x-4 gap-y-2 text-note">
					<span className="flex items-center gap-2">
						<span className="text-ink-3">Memory</span>
						<Seg
							small
							label={`Memory for ${p.name}`}
							value={String(p.memoryMb)}
							options={sizes.map((m) => [String(m), size(m)])}
							onChange={(v) => onChange({ memoryMb: Number(v) })}
						/>
						{p.memoryMb === suggested && <Tag className="bg-brand-soft text-brand">suggested</Tag>}
					</span>
					{p.kind === 'build' && askPort && (
						<label htmlFor={`port-${p.name}`} className="flex items-center gap-2">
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
				{(p.kind === 'database' || (p.kind === 'image' && p.engine)) && (
					<Choice
						label={`Run ${p.name} as a plain part`}
						text="Run it as a plain part: no backups, its password is yours to keep"
						on={p.kind === 'image'}
						onChange={(on) => onChange({ kind: on ? 'image' : 'database' })}
					/>
				)}
				{p.kind === 'image' && !exception && (
					<Choice
						label={`Leave ${p.name} out`}
						text="Leave it out (for parts used only in development)"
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

/** Where a thing a left-out part did goes now, as the icon the drawing gives that place. */
function goes(where: string): ReactNode {
	const cls = 'size-4 shrink-0'
	if (/to do/i.test(where)) return <ListChecksIcon className={cn(cls, 'text-brand')} aria-hidden="true" />
	if (/address/i.test(where)) return <GlobeIcon className={cn(cls, 'text-ok-ink')} aria-hidden="true" />
	if (/stackstead/i.test(where))
		return <ShieldCheckIcon className={cn(cls, 'text-ok-ink')} aria-hidden="true" />
	return <CheckIcon className={cn(cls, 'text-ink-3')} aria-hidden="true" />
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
		<div className="flex items-start gap-3.5 py-2">
			<span className="grid size-7.5 shrink-0 place-items-center rounded-lg bg-warn-soft text-warn">
				<BanIcon className="size-4" aria-hidden="true" />
			</span>
			<div className="min-w-0 flex-1">
				<div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-1">
					<p>
						<b className="font-semibold">{part.name}</b>{' '}
						<span className="text-ink-3">{kept ? 'kept anyway, as an exception' : 'left out'}</span>
					</p>
					<span className="flex items-center gap-2 text-note">
						Keep it anyway
						<Switch aria-label={`Keep ${part.name} anyway`} checked={kept} onCheckedChange={onKeep} />
					</span>
				</div>
				<p className="text-note text-ink-3">{why}</p>
				{!kept && lines.length > 0 && (
					<ul className="mt-3 rounded-2xl bg-fill px-4 py-2" aria-label={`What ${part.name} did`}>
						{lines.map(({ job, where }) => (
							<li
								key={job}
								className="flex items-center gap-2.5 border-t border-line py-2 text-ui first:border-t-0"
							>
								<span className="min-w-0 basis-2/5">{job}</span>
								{where && (
									<>
										<ArrowRightIcon className="size-4 shrink-0 text-ink-3" aria-hidden="true" />
										<span className="flex min-w-0 flex-1 items-center gap-2">
											{goes(where)}
											{where}
										</span>
									</>
								)}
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
		<div className="flex items-start gap-3.5 py-2">
			<span className="grid size-7.5 shrink-0 place-items-center rounded-lg bg-fill text-ink-3">
				<BoxIcon className="size-4" aria-hidden="true" />
			</span>
			<div className="min-w-0 flex-1">
				<div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-1">
					<p>
						<b className="font-semibold">{part.name}</b>{' '}
						<span className="text-ink-3">
							{kept ? 'kept' : 'left out'}, in the {(part.profiles ?? []).join(', ')} profile
						</span>
					</p>
					<span className="flex items-center gap-2 text-note">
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
