// Make it a managed database (#1567; decision 0020 section 7): a MariaDB or
// MySQL image run as an app part becomes a database Stackstead runs. An
// admin opens the sheet: Stackstead looks inside the part (its databases,
// their size, the line it would run, the downtime), names the apps that stop
// while it copies, and asks which database each app is given. The copy runs
// in the background; the part's Settings say how it went.
import { queryOptions, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import type { ServiceSummary } from '@/api/apps'
import { api } from '@/api/client'
import { Confirm, Pick } from '@/components/confirm'
import { Checkbox } from '@/components/ui/checkbox'
import { Spinner } from '@/components/ui/spinner'
import { size, when } from '@/lib/format'
import type { Line } from '@/routes/settings/engine'

/** An app that uses the part, by its variables. */
export interface ConvertApp {
	id: string
	name: string
	/** Its variables that name the part; the link fills them at the switch. */
	names: string[]
	/** The database its variables name, when they name one. */
	database?: string
}

/** What the sheet shows: the plan, then what the look inside found. */
export interface ConvertLook {
	partId: string
	name: string
	engine: string
	rootKnown: boolean
	apps: ConvertApp[] | null
	/** Why it cannot, one sentence each: nothing can start while any is here. */
	refused: string[] | null
	newName: string
	version?: string
	line?: string
	databases: { name: string; bytes: number }[] | null
	bytes?: number
	/** The downtime, about. */
	minutes?: number
}

/** The part's latest conversion, if any. */
export interface ConvertRun {
	id: string
	state: 'running' | 'passed' | 'failed'
	step: number
	stepName: string
	reason: string
	newName: string
	startedAt: string
	endedAt: string | null
	keptUntil: string | null
	/** An undone run whose old part is not writable again yet (#1541). */
	writableLeft?: boolean
}

/** A MariaDB or MySQL image the conversion takes, by its last path segment without tag (databases.mysqlImageEngine). */
export function sqlImage(image: string): boolean {
	const name = (image.split('/').pop() ?? '').split(/[:@]/)[0].toLowerCase()
	return ['mariadb', 'mysql', 'mysql-server', 'percona-server'].includes(name)
}

export const convertRunQuery = (ws: string, id: string) =>
	queryOptions({
		queryKey: ['convert-run', ws, id],
		queryFn: () => api<{ run: ConvertRun | null }>(`/api/v1/workspaces/${ws}/services/${id}/convert`),
		// While it runs, follow it.
		refetchInterval: (q) => (q.state.data?.run?.state === 'running' ? 3000 : false),
	})

const engineWord = (engine: string) => (engine === 'mysql' ? 'MySQL' : 'MariaDB')

/**
 * The line on the part's Settings: what the part is now, and the button.
 * A conversion running, done or undone is said in place of the button's hint.
 */
export function convertLine({
	run,
	admin,
	owner = false,
	open,
	writable,
}: {
	run: ConvertRun | null | undefined
	admin: boolean
	owner?: boolean
	open: () => void
	/** An owner says the old part is writable again (#1541). */
	writable?: () => void
}): Line {
	const tip =
		'Managed, Stackstead runs the database itself: it backs it up every night as a dump, tests that the backups restore, and gives each app its own user. Its data is copied over while its apps stop for a few minutes; this part is then kept stopped with its data.'
	const base: Line = {
		k: 'convert',
		label: 'Make it a managed database',
		type: 'action',
		cta: 'Make it managed…',
		tip,
		hint: 'It runs as an app now: Stackstead dumps it before each backup, and nothing more.',
		readonly: admin ? undefined : 'An owner or admin makes it a managed database.',
		run: admin ? open : undefined,
	}
	if (!run) return base
	if (run.state === 'running')
		return {
			...base,
			cta: undefined,
			type: 'info',
			text: (
				<span className="inline-flex items-center gap-2">
					<Spinner />
					Becoming {run.newName}
				</span>
			),
			note: `${run.stepName || 'Starting'}…`,
			hint: undefined,
		}
	if (run.state === 'passed')
		return {
			...base,
			label: 'Its database',
			type: 'info',
			cta: undefined,
			run: undefined,
			text: 'Done',
			note: `Became the managed database ${run.newName} ${when(run.endedAt ?? run.startedAt)}`,
			hint: run.keptUntil
				? `This part is kept stopped with its data. Without restore points it is removed ${when(run.keptUntil)}; with them, it goes with its app.`
				: 'This part is kept stopped with its data.',
		}
	if (run.writableLeft)
		return {
			...base,
			label: 'Writable again',
			cta: 'It is writable again…',
			tip: 'Its last conversion was undone, but Stackstead could not let it run and take writes again. Stackstead keeps trying, at most once an hour. If you made it writable yourself (it runs and its apps can write), say so: Stackstead stops trying, and it can be made managed again.',
			hint: `Not writable again yet: ${run.reason}`,
			readonly: owner ? undefined : 'An owner says it is writable again.',
			run: owner ? writable : undefined,
		}
	return {
		...base,
		cta: 'Try again…',
		hint: `The last try was undone: ${run.reason}`,
	}
}

/**
 * The line after an undone conversion that is not waiting to be made writable
 * (#1574): its helper may still hold the old part stopped, with nothing left
 * to send the release. An owner asks it to let go; null when it does not fit.
 */
export function releaseLine({
	run,
	owner,
	release,
}: {
	run: ConvertRun | null | undefined
	owner: boolean
	release?: () => void
}): Line | null {
	if (run?.state !== 'failed' || run.writableLeft) return null
	return {
		k: 'convert-release',
		label: 'Held stopped',
		type: 'action',
		cta: 'Let the helper start it…',
		tip: 'After an undone conversion, the helper on its server keeps the old part stopped until it is told to let go. If the part is still stopped and nothing else will start it, ask the helper to let go. It then runs again if it is meant to run; its apps still need starting.',
		hint: 'If it is still stopped after the undo, ask its helper to let go of it.',
		readonly: owner ? undefined : 'An owner asks the helper to let go.',
		run: owner ? release : undefined,
	}
}

/** The confirm sheet: looks inside the part when it opens. */
export function ConvertDialog({
	ws,
	part,
	others,
	open,
	onOpenChange,
}: {
	ws: string
	part: { id: string; name: string }
	/** The environment's other parts that run code: extra apps that may stop. */
	others: ServiceSummary[]
	open: boolean
	onOpenChange: (o: boolean) => void
}) {
	const qc = useQueryClient()
	const look = useQuery({
		queryKey: ['convert-look', ws, part.id],
		queryFn: () =>
			api<ConvertLook>(`/api/v1/workspaces/${ws}/services/${part.id}/convert/look`, {
				method: 'POST',
				body: {},
			}),
		enabled: open,
		staleTime: 0,
		gcTime: 0,
		retry: false,
	})
	const [given, setGiven] = useState<Record<string, string>>({})
	const [extra, setExtra] = useState<Record<string, boolean>>({})
	const l = look.data
	const dbs = l?.databases ?? []
	const apps = l?.apps ?? []
	const refused = l?.refused ?? []
	// Each app's database: chosen, else the one its variables name, else the only one.
	const dbOf = (a: ConvertApp) =>
		given[a.id] ??
		(a.database && dbs.some((d) => d.name === a.database) ? a.database : dbs.length === 1 ? dbs[0].name : '')
	const unassigned = apps.filter((a) => !dbOf(a))
	const extraApps = others.filter((o) => o.id !== part.id && !apps.some((a) => a.id === o.id))
	const ready = !!l && refused.length === 0 && dbs.length > 0 && unassigned.length === 0

	const start = async () => {
		const databases: Record<string, string[]> = {}
		for (const a of apps) {
			const db = dbOf(a)
			databases[db] = [...(databases[db] ?? []), a.id]
		}
		await api(`/api/v1/workspaces/${ws}/services/${part.id}/convert`, {
			method: 'POST',
			body: { databases, stop: Object.keys(extra).filter((k) => extra[k]) },
		})
		await qc.invalidateQueries({ queryKey: ['convert-run', ws, part.id] })
	}

	const stopping = [...apps.map((a) => a.name), ...extraApps.filter((o) => extra[o.id]).map((o) => o.name)]
	let body: React.ReactNode
	if (look.isLoading) {
		body = (
			<p className="mt-4 inline-flex items-center gap-2 text-ui text-ink-2">
				<Spinner /> Looking inside {part.name}: its databases and their size…
			</p>
		)
	} else if (look.isError) {
		body = (
			<p className="mt-4 text-ui text-err-ink">
				{look.error instanceof Error ? look.error.message : 'The look failed.'}
			</p>
		)
	} else if (l && refused.length > 0) {
		body = (
			<ul className="mt-4 grid gap-1.5 text-ui">
				{refused.map((r) => (
					<li key={r} className="text-err-ink">
						{r}
					</li>
				))}
			</ul>
		)
	} else if (l) {
		body = (
			<div className="mt-4 grid gap-4 text-ui">
				<p className="text-ink-2">
					{[engineWord(l.engine), l.version].filter(Boolean).join(' ')} becomes the managed database{' '}
					<span className="font-medium text-ink">{l.newName}</span>
					{l.line ? `, ${engineWord(l.engine)} ${l.line}` : ''}. {size(l.bytes ?? 0)} to copy
					{l.minutes ? `, about ${l.minutes} minutes` : ''}.
				</p>
				{dbs.length > 0 && (
					<div className="grid gap-2">
						<div className="font-medium">Each app is given its database</div>
						{apps.length === 0 && <p className="text-ink-2">No app's variables name {part.name}.</p>}
						{apps.map((a) => (
							<div key={a.id} className="flex items-center justify-between gap-3">
								<span>
									{a.name} <span className="text-ink-3">({a.names.join(', ')})</span>
								</span>
								<Pick
									label={`${a.name}'s database`}
									value={dbOf(a)}
									onChange={(v) => setGiven((g) => ({ ...g, [a.id]: v }))}
									options={dbs.map((d) => [d.name, `${d.name} · ${size(d.bytes)}`])}
								/>
							</div>
						))}
					</div>
				)}
				{extraApps.length > 0 && (
					<div className="grid gap-2">
						<div className="font-medium">Also stop while it copies</div>
						{extraApps.map((o) => (
							<div key={o.id} className="flex items-center gap-2">
								<Checkbox
									id={`convert-stop-${o.id}`}
									checked={!!extra[o.id]}
									onCheckedChange={(c) => setExtra((x) => ({ ...x, [o.id]: c === true }))}
								/>
								<label htmlFor={`convert-stop-${o.id}`}>{o.name}</label>
							</div>
						))}
					</div>
				)}
				<p className="text-ink-2">
					{stopping.length > 0 ? `${stopping.join(', ')} stop until it is done.` : 'Nothing else stops.'} If
					any check fails, everything is put back as it was.
				</p>
			</div>
		)
	}

	return (
		<Confirm
			open={open}
			onOpenChange={(o) => {
				if (!o) {
					setGiven({})
					setExtra({})
				}
				onOpenChange(o)
			}}
			title={`Make ${part.name} a managed database`}
			desc="Stackstead copies its data into a database it runs, checks every table, then switches its apps to it. This part is kept stopped with its data."
			body={body}
			action="Make it managed"
			destructive={false}
			blocked={!ready}
			onConfirm={start}
		/>
	)
}
