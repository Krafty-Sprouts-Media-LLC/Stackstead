// Backups, v10 (redesign/v10 management.js VIEWS.backups, opened with ?now=1): the last 14 nights
// with the schedule, where it goes and how long it is kept, beside the restore test; then What is
// backed up: one row per app with its parts, its last backup, its size, Back up now and Restore,
// narrowed to databases or files and found by name. Restore opens the app's parts' backups under
// its row (?app=). The download of a dump is not built, so it is not drawn. The schedule, the
// storages, the other policies and the recovery key are in Settings, Backups (the owner's ruling,
// 2026-11-23). Below, Deleted apps: their backups are kept 30 days, with Restore into a new app (#1031).
import { useQuery } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { useState } from 'react'
import { projectsQuery } from '@/api/apps'
import {
	type BackupRun,
	coverageQuery,
	policiesQuery,
	runsQuery,
	type ServiceCoverage,
	storagesQuery,
	testsQuery,
} from '@/api/backups'
import { pitrQuery, windowLine } from '@/api/pitr'
import { FormError } from '@/auth/layout'
import { Dot } from '@/components/dot'
import { FindBox } from '@/components/find-box'
import { Glyph } from '@/components/glyph'
import { Go } from '@/components/link'
import { PageHead, PanelNote } from '@/components/page-head'
import { Panel, StateBadge } from '@/components/panel'
import { Seg } from '@/components/seg'
import { StateWord } from '@/components/state'
import { BarCell } from '@/components/table-bits'
import { Button, buttonVariants } from '@/components/ui/button'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import { clock, dayLabel, size } from '@/lib/format'
import { cn } from '@/lib/utils'
import { AppTile } from '@/routes/apps/app-header'
import { partLabel } from '@/routes/apps/app-state'
import { useAppKey } from '@/routes/apps/PartChoice'
import { BackUpNow } from '@/routes/backups/BackUpNow'
import { DeletedApps } from '@/routes/backups/DeletedApps'
import { RestoreTestBox, RestoreTestPending } from '@/routes/backups/RestoreTestBox'
import { ServiceBackups } from '@/routes/backups/ServiceBackups'
import { keepWords, localTime, STATE_DOT, STATE_SHORT } from '@/routes/backups/shared'
import { atLeast, useCurrentWorkspace } from '@/workspace'

const DAY = 86_400_000
const count = (n: number) => `${n} ${n === 1 ? 'part' : 'parts'}`

/** How far a PostgreSQL part can go back, under its app's line (design 4). */
function PITRLine({ ws, id }: { ws: string; id: string }) {
	const q = useQuery(pitrQuery(ws, id))
	const line = q.data && windowLine(q.data)
	if (!line) return null
	return (
		// The dot sits on the first line when the sentence wraps, as on a phone (#1948).
		<p className="mt-0.5 flex items-start gap-1.5 text-note text-ink-2">
			<span className="flex h-lh shrink-0 items-center">
				<Dot tone={line.tone === 'ok' ? 'ok' : line.tone === 'warn' ? 'warn' : 'off'} />
			</span>
			<span className="min-w-0">{line.text}</span>
		</p>
	)
}

/** What the list can be narrowed to (redesign/v10 restoreScope82). */
type Scope = 'all' | 'database' | 'volume'

/** One app's backed-up parts. */
type AppLine = { id: string; name: string; parts: ServiceCoverage[] }

/** The last 14 nights, oldest first: every scheduled run of that day, all good, any failed, or none. */
function nights(runs: BackupRun[]) {
	const start = new Date()
	start.setHours(0, 0, 0, 0)
	return Array.from({ length: 14 }, (_, i) => {
		const from = start.getTime() - (13 - i) * DAY
		const day = runs.filter((r) => {
			const t = new Date(r.queuedAt).getTime()
			return r.trigger === 'schedule' && t >= from && t < from + DAY
		})
		const failed = day.filter((r) => r.status === 'failed').length
		const ok = day.filter((r) => r.status === 'succeeded').length
		const label = dayLabel(new Date(from).toISOString())
		return {
			label,
			tone: failed ? 'err' : ok ? 'ok' : 'off',
			say: failed
				? `${label}: ${failed} failed`
				: ok
					? `${label}: all ${ok} finished`
					: `${label}: nothing ran`,
		} as const
	})
}

/** One app's line, opened: its parts' backups, one part at a time; part (a name or id) is chosen first. */
function AppBackups({ parts, part }: { parts: ServiceCoverage[]; part?: string }) {
	const [chosen, setChosen] = useState(
		(parts.find((x) => x.name === part || x.serviceId === part) ?? parts[0])?.serviceId ?? '',
	)
	const p = parts.find((x) => x.serviceId === chosen) ?? parts[0]
	if (!p) return null
	return (
		<div className="border-t border-line bg-fill px-5.5 py-5 @max-dash-m/page:px-4">
			{parts.length > 1 && (
				<div className="mb-5">
					<Seg
						label="Part"
						small
						value={p.serviceId}
						options={parts.map((x) => [x.serviceId, x.name] as [string, string])}
						onChange={setChosen}
					/>
				</div>
			)}
			<ServiceBackups key={p.serviceId} id={p.serviceId} name={p.name} kind={p.kind} />
		</div>
	)
}

/** The Backups page; app (its short name or id) opens that app's line in place, with part chosen. */
export function BackupsPage({ app, part }: { app?: string; part?: string }) {
	const w = useCurrentWorkspace()
	const appKey = useAppKey()
	const navigate = useNavigate()
	const dev = atLeast(w.role, 'developer')
	const coverage = useQuery(coverageQuery(w.id))
	const policies = useQuery(policiesQuery(w.id))
	const storages = useQuery(storagesQuery(w.id))
	const runs = useQuery(runsQuery(w.id, { limit: 500 }))
	const tests = useQuery(testsQuery(w.id))
	// A part's engine and version (PostgreSQL 18), as v6 names it, from the app's services.
	const projects = useQuery(projectsQuery(w.id))
	const summary = new Map(
		(projects.data ?? []).flatMap((p) =>
			p.environments.flatMap((e) => e.services.map((s) => [s.id, s] as const)),
		),
	)

	const [scope, setScope] = useState<Scope>('all')
	const [find, setFind] = useState('')
	const head = (
		<PageHead title="Backups">
			<Go
				href={`/${w.id}/settings/backups`}
				data-match="schedule"
				className={buttonVariants({ variant: 'outline' })}
			>
				<Glyph name="gear" size="sm" />
				Schedule and storage
			</Go>
		</PageHead>
	)

	if (coverage.isError)
		return (
			<div className="@container/page tracking-body">
				{head}
				<Panel label="Backups">
					<PanelNote>
						<div className="grid justify-items-center gap-3">
							<FormError>{coverage.error.message}</FormError>
							<Button size="sm" variant="outline" onClick={() => coverage.refetch()}>
								Try again
							</Button>
						</div>
					</PanelNote>
				</Panel>
			</div>
		)

	const def = (policies.data ?? []).find((p) => p.isDefault)
	const ready = (storages.data ?? []).filter((s) => s.ready)
	const list = (runs.data ?? []).filter((r) => r.trigger === 'schedule')
	const lastNight = list.filter((r) => r.finishedAt && Date.now() - new Date(r.queuedAt).getTime() < DAY)
	const finished = lastNight.reduce<string | null>(
		(m, r) => (r.finishedAt && (!m || r.finishedAt > m) ? r.finishedAt : m),
		null,
	)
	const used = ready.reduce((n, s) => n + s.usedBytes, 0)
	const ns = nights(runs.data ?? [])
	const missed = ns.filter((n) => n.tone === 'err').length

	const apps = new Map<string, AppLine>()
	for (const c of coverage.data ?? []) {
		// Only a part that keeps something (a database, volumes) is a line here; a web part with no data is not "not backed up".
		if (c.kind === 'platform' || !(c.kind === 'database' || c.policyId || c.parts.length > 0)) continue
		const a = apps.get(c.projectId) ?? { id: c.projectId, name: c.project, parts: [] }
		a.parts.push(c)
		apps.set(c.projectId, a)
	}
	// An app keeps data when one of its parts has something to back up (a database, volumes).
	const withData = [...apps.values()]
	const without = (coverage.data ?? [])
		.filter((c) => c.kind !== 'platform' && !apps.has(c.projectId))
		.map((c) => ({ id: c.projectId, name: c.project }))
		.filter((a, i, l) => l.findIndex((x) => x.id === a.id) === i)
	// Sizes come from the server, from the newest backup of each part (#1947).
	const sizeOf = (a: AppLine) => a.parts.reduce((n, p) => n + (p.sizeBytes ?? 0), 0)
	const addedOf = (a: AppLine) => a.parts.reduce((n, p) => n + (p.addedBytes ?? 0), 0)
	const unmeasuredOf = (a: AppLine) => a.parts.reduce((n, p) => n + (p.unmeasured ?? 0), 0)
	const kept = withData.reduce((n, a) => n + sizeOf(a), 0)
	const unmeasured = withData.reduce((n, a) => n + unmeasuredOf(a), 0)

	let sentence = 'Looking at the backups…'
	if (coverage.data && storages.data && policies.data) {
		if (ready.length === 0)
			sentence = 'Nothing is backed up yet: there is no place to keep backups. Add one in Settings, Backups.'
		else if (!def)
			sentence = 'Backups have a place to go, but no schedule yet. Choose one in Settings, Backups.'
		else {
			const when = def.every === 'hour' ? 'Every hour' : `Every night at ${localTime(def.at)} your time`
			const where = ready.map((s) => s.name).join(' and ')
			// v6: a nightly policy that keeps only daily copies reads "kept 14 nights".
			const onlyNights =
				def.every === 'day' && def.keepDaily > 0 && !def.keepHourly && !def.keepWeekly && !def.keepMonthly
			const kept = onlyNights
				? `${def.keepDaily} ${def.keepDaily === 1 ? 'night' : 'nights'}`
				: keepWords(def)
			sentence = `${when}, to ${where}, kept ${kept || 'as the policy says'}.`
		}
	}

	// A backup under way: how many of the app's parts have finished their copy, as a share (#1095's `now`).
	// Every running part waits for its server to be given the backup key (#1629): said at once, not as 0%.
	const waitingOf = (a: AppLine) => {
		const going = a.parts.filter((p) => p.now?.state === 'running')
		return going.length > 0 && going.every((p) => p.now?.waitingForKey) ? going[0].now : undefined
	}
	const progressOf = (a: AppLine) => {
		const going = a.parts.filter((p) => p.now?.state === 'running').length
		if (going === 0) return null
		const done = a.parts.filter((p) => p.now?.state === 'done').length
		return Math.round((done / (done + going)) * 100)
	}
	const lastOkOf = (a: AppLine) =>
		a.parts.reduce<string | null>((m, p) => (p.lastOk && (!m || p.lastOk > m) ? p.lastOk : m), null)
	const failedLast = lastNight.filter((r) => r.status === 'failed').length
	const openApp = withData.find((a) => !!app && (app === a.id || app === appKey(a.id)))
	const partName = (p: ServiceCoverage) => {
		const x = summary.get(p.serviceId)
		return x ? partLabel(x) : p.name
	}
	const query = find.trim().toLowerCase()
	const shown = withData.filter(
		(a) =>
			(scope === 'all' || a.parts.some((p) => (p.kind === 'database') === (scope === 'database'))) &&
			(!query ||
				[a.name, ...a.parts.flatMap((p) => [p.name, partName(p)])].join(' ').toLowerCase().includes(query)),
	)
	return (
		<div className="@container/page tracking-body">
			{head}
			<div className="grid min-w-0 grid-cols-1 gap-5 max-page:gap-3.75">
				<div className="grid min-w-0 grid-cols-pair items-start gap-5 @max-dash-m/page:grid-cols-pair-m @max-dash-m/page:gap-3.5 @max-pair/page:grid-cols-1 max-page:gap-3.75">
					<Panel
						title={def?.every === 'hour' ? 'Hourly backups' : 'Nightly backups'}
						match="nightly"
						action={
							lastNight.length > 0 && (
								<StateBadge tone={failedLast > 0 ? 'err' : 'ok'}>
									{failedLast > 0 ? `${failedLast} failed last night` : 'All finished last night'}
								</StateBadge>
							)
						}
					>
						<div className="grid gap-2.5 px-5.5 pb-4.25 text-more leading-relaxed text-ink-3 @max-dash-m/page:px-4">
							<ol
								aria-label="The last 14 nights"
								data-match="nights"
								className="m-0 mb-1 flex list-none gap-1 p-0"
							>
								{ns.map((n) => (
									<Tooltip key={n.label}>
										<TooltipTrigger
											render={
												<li
													aria-label={n.say}
													className={cn(
														'block h-7.25 min-w-0 flex-1 rounded-night',
														n.tone === 'ok' && 'bg-ok',
														n.tone === 'err' && 'bg-err',
														n.tone === 'off' && 'bg-fill-2',
													)}
												/>
											}
										/>
										<TooltipContent>{n.say}</TooltipContent>
									</Tooltip>
								))}
							</ol>
							<p>
								The last 14 nights:{' '}
								{missed
									? `${missed} with a failure.`
									: ns.some((n) => n.tone === 'ok')
										? 'none missed.'
										: 'nothing has run yet.'}
								{finished && failedLast === 0 && ` Last night every one finished by ${clock(finished)}.`}
							</p>
							<p>{sentence}</p>
							{ready.length > 0 && (
								<p data-match="stored">
									{size(used)} in {ready.length === 1 ? ready[0].name : 'storage'}
									{kept > 0 && ` · ${size(kept)} of app data`}
									{unmeasured > 0 && ` (${count(unmeasured)} not measured yet)`}
								</p>
							)}
						</div>
					</Panel>
					{tests.data?.last ? (
						<RestoreTestBox last={tests.data.last} next={tests.data.next} />
					) : tests.data ? (
						<RestoreTestPending setting={tests.data.setting} />
					) : null}
				</div>

				<Panel
					title="What is backed up"
					count={coverage.isSuccess ? shown.length : undefined}
					match="backups"
					className="overflow-hidden"
					action={
						withData.length > 0 && (
							<FindBox
								label="Find an app or database"
								value={find}
								onChange={setFind}
								className="w-55 @max-perf-s:w-full"
							/>
						)
					}
				>
					{coverage.isPending ? (
						<PanelNote status>Looking at what is backed up…</PanelNote>
					) : withData.length === 0 ? (
						<PanelNote>No app keeps data on a server yet, so there is nothing to back up.</PanelNote>
					) : (
						<>
							<div
								data-match="backups-bar"
								className="flex flex-wrap items-center justify-between gap-3 border-t border-line px-5.5 py-3 @max-dash-m/page:px-4"
							>
								<Seg
									label="Show"
									value={scope}
									onChange={setScope}
									small
									options={[
										['all', 'All apps'],
										['database', 'Databases'],
										['volume', 'File storage'],
									]}
								/>
							</div>
							{shown.length === 0 && (
								<PanelNote>No matching backups. Try All apps or clear the search.</PanelNote>
							)}
							{shown.map((a) => {
								const isOpen = openApp?.id === a.id
								const wait = waitingOf(a)
								const bad = a.parts.find((p) => p.state !== 'covered')
								const why = wait ? wait.reason : bad?.reason
								const b = sizeOf(a)
								const added = addedOf(a)
								const rest = unmeasuredOf(a)
								return (
									<article
										key={a.id}
										aria-label={a.name}
										data-match="backup"
										className="border-t border-line"
									>
										<div
											data-match="backup-row"
											className="grid grid-cols-backup items-center gap-3.75 px-5.5 py-3.75 text-more @max-dash-m/page:px-4 @max-host:grid-cols-backup-m @max-perf-s:grid-cols-backup-s @max-perf-s:items-start @max-perf-s:gap-3"
										>
											<div className="flex min-w-0 items-center gap-3 @max-perf-s:items-start @max-perf-s:gap-2">
												<AppTile name={a.name} mark />
												<div className="min-w-0">
													<Go
														href={`/${w.id}/apps/${appKey(a.id)}`}
														className="font-name wrap-anywhere text-ink hover:text-brand"
													>
														{a.name}
													</Go>
													<small className="mt-1 block text-fine wrap-anywhere text-ink-3">
														{a.parts.map(partName).join(', ')}
													</small>
													{a.parts
														.filter((p) => p.kind === 'database' && p.engine === 'postgres')
														.map((p) => (
															<PITRLine key={p.serviceId} ws={w.id} id={p.serviceId} />
														))}
													{/* The reason goes here, where there is room; the state beside it keeps a short word. */}
													{why && (
														<span
															className={cn(
																'mt-1 block text-note',
																wait
																	? 'text-warn-ink'
																	: bad && STATE_DOT[bad.state] === 'err'
																		? 'text-err-ink'
																		: 'text-ink-2',
															)}
														>
															{why}
														</span>
													)}
												</div>
											</div>
											<div data-match="backup-last" className="min-w-0 tabular-nums">
												<LastNight a={a} wait={!!wait} going={progressOf(a)} bad={bad} last={lastOkOf(a)} />
												<small className="mt-1 block text-fine text-ink-3">
													{b > 0 && `${size(b)} saved`}
													{b > 0 && added > 0 && `, ${size(added)} new`}
													{rest > 0 && `${b > 0 ? ', ' : ''}${count(rest)} not measured yet`}
												</small>
											</div>
											<div className="flex flex-wrap items-center justify-end gap-2 @max-host:col-span-full @max-host:justify-start">
												{dev && (
													<BackUpNow
														ws={w.id}
														parts={a.parts}
														name={a.name}
														seeHref={`/${w.id}/backups?app=${a.id}`}
														button={(x) => (
															<Button size="sm" variant="outline" disabled={x.disabled} onClick={x.onClick}>
																{x.label}
															</Button>
														)}
													/>
												)}
												<Button
													size="sm"
													variant="outline"
													aria-expanded={isOpen}
													onClick={() =>
														navigate({
															href: isOpen ? `/${w.id}/backups` : `/${w.id}/backups?app=${appKey(a.id)}`,
														})
													}
												>
													{isOpen ? 'Close' : 'Restore'}
												</Button>
											</div>
										</div>
										{isOpen && <AppBackups parts={a.parts} part={part} />}
									</article>
								)
							})}
						</>
					)}
				</Panel>
				{without.length > 0 && (
					<p className="text-note text-ink-3">
						Nothing to back up for {without.map((a) => a.name).join(', ')}: they keep no data on the server.
					</p>
				)}
				<DeletedApps ws={w.id} admin={atLeast(w.role, 'admin')} />
			</div>
		</div>
	)
}

/** How an app's last backup went: waiting, how far, what is wrong, or when it finished. */
function LastNight({
	a,
	wait,
	going,
	bad,
	last,
}: {
	a: AppLine
	wait: boolean
	going: number | null
	bad?: ServiceCoverage
	last: string | null
}) {
	if (wait) return <StateWord tone="warn">Waiting for key</StateWord>
	if (going != null)
		return (
			<BarCell pct={going} tone="brand" label={`${a.name} backup`}>
				{going}%
			</BarCell>
		)
	if (bad) return <StateWord tone={STATE_DOT[bad.state]}>{STATE_SHORT[bad.state]}</StateWord>
	if (!last) return <span className="text-ink-3">Not yet</span>
	return (
		<span className="inline-flex items-center gap-1.5">
			<Glyph name="check" size="sm" className="text-ok-ink" />
			{clock(last)}
		</span>
	)
}
