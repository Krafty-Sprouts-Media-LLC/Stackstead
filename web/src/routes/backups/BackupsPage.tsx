// Backups, V7 (redesign/v7 views/lists7.js VIEWS.backups): a sentence (when, where,
// kept how long), a number line, the last 14 nights beside the restore test, and
// What is backed up: one table row per app with Back up now and Restore, Restore
// opening the app's parts' backups under the table (?app=). The download of a dump
// is not built, so it is not drawn.
// The schedule, the storages, the other policies and the recovery key are in
// Settings, Backups (the owner's ruling, 2026-11-23). Below, Deleted apps:
// their backups are kept 30 days, with Restore into a new app (#1031).
import { useQuery } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { CheckIcon, SettingsIcon } from 'lucide-react'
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
import { LinedTable } from '@/components/lined-table'
import { Go } from '@/components/link'
import { ListHead } from '@/components/list-head'
import { PageSum } from '@/components/page-sum'
import { Section } from '@/components/section'
import { Seg } from '@/components/seg'
import { StateWord } from '@/components/state'
import { BarCell } from '@/components/table-bits'
import { Button, buttonVariants } from '@/components/ui/button'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import { clock, dayLabel, size } from '@/lib/format'
import { cn } from '@/lib/utils'
import { partLabel } from '@/routes/apps/AppsPage'
import { AppTile } from '@/routes/apps/app-header'
import { useAppKey } from '@/routes/apps/PartChoice'
import { BackUpNow } from '@/routes/backups/BackUpNow'
import { DeletedApps } from '@/routes/backups/DeletedApps'
import { RestoreTestBox, RestoreTestPending } from '@/routes/backups/RestoreTestBox'
import { ServiceBackups } from '@/routes/backups/ServiceBackups'
import { keepWords, STATE_DOT, STATE_SHORT } from '@/routes/backups/shared'
import { atLeast, useCurrentWorkspace } from '@/workspace'

const DAY = 86_400_000
const count = (n: number) => `${n} ${n === 1 ? 'part' : 'parts'}`

/** A UTC "03:00" in the viewer's own time. */
function localTime(utc: string) {
	const [h, m] = utc.split(':').map(Number)
	const d = new Date()
	d.setUTCHours(h, m || 0, 0, 0)
	return clock(d.toISOString())
}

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
		<div className="mt-4 rounded-2xl px-5 py-4.5 ring-1 ring-line">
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

	if (coverage.isError)
		return (
			<div>
				<h1 className="text-title font-semibold tracking-tight">Backups</h1>
				<FormError>{coverage.error.message}</FormError>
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
	const where = ready.length === 1 ? `In ${ready[0].name}` : 'In storage'
	const openApp = withData.find((a) => !!app && (app === a.id || app === appKey(a.id)))
	return (
		<div>
			<ListHead
				title="Backups"
				lead={sentence}
				action={
					<Go href={`/${w.id}/settings/backups`} className={buttonVariants({ variant: 'outline' })}>
						<SettingsIcon aria-hidden="true" />
						Schedule and storage
					</Go>
				}
			/>
			<PageSum
				label="The backups in numbers"
				className="mt-5.5"
				items={[
					{
						label: 'Last night',
						value: lastNight.length === 0 ? '—' : failedLast > 0 ? `${failedLast} failed` : 'All finished',
						tone: lastNight.length === 0 ? undefined : failedLast > 0 ? 'text-err-ink' : 'text-ok-ink',
					},
					{ label: 'Apps backed up', value: withData.length },
					{
						label: unmeasured ? `Their data (${count(unmeasured)} not measured yet)` : 'Their data',
						value: kept ? size(kept) : '—',
					},
					{
						label: where,
						// On a phone a long storage name would push its value under the next figure's (#1948).
						narrowLabel: 'In storage',
						narrowNote: ready.length === 1 ? ready[0].name : undefined,
						value: ready.length > 0 ? size(used) : '—',
					},
				]}
			/>

			<div className="mt-5.5 grid grid-cols-1 gap-3.5 bk:grid-cols-2">
				<div className="grid content-start gap-2.5 rounded-card px-5 py-4 ring-1 ring-line ring-inset">
					<p className="text-note text-ink-3">The last 14 nights</p>
					<ol aria-label="The last 14 nights" className="flex gap-1">
						{ns.map((n) => (
							<Tooltip key={n.label}>
								<TooltipTrigger
									render={
										<li
											aria-label={n.say}
											className={cn(
												'block h-7.5 w-4 rounded-night',
												n.tone === 'ok' && 'bg-ok opacity-85',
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
					<p className="text-note text-ink-3">
						{missed
							? `${missed} with a failure.`
							: ns.some((n) => n.tone === 'ok')
								? 'None missed.'
								: 'Nothing has run yet.'}
						{finished && ` Last night every one finished by ${clock(finished)}.`}
					</p>
				</div>
				{tests.data?.last ? (
					<RestoreTestBox last={tests.data.last} next={tests.data.next} />
				) : tests.data ? (
					<RestoreTestPending setting={tests.data.setting} />
				) : null}
			</div>

			<div className="mt-7">
				<Section title="What is backed up" count={withData.length}>
					{coverage.isPending ? (
						<p role="status" className="text-ink-2">
							Looking at what is backed up…
						</p>
					) : withData.length === 0 ? (
						<p className="text-ink-2">No app keeps data on a server yet, so there is nothing to back up.</p>
					) : (
						<LinedTable
							label="What is backed up"
							rows={withData}
							rowKey={(a) => a.id}
							empty=""
							cols={[
								{
									id: 'app',
									role: 'name',
									h: 'App',
									w: 'minmax(200px, 1.3fr)',
									cell: (a) => (
										<Go
											href={`/${w.id}/apps/${appKey(a.id)}`}
											className="group flex min-w-0 items-center gap-2.5 text-ink"
										>
											<AppTile name={a.name} row />
											<b className="font-semibold group-hover:text-brand">{a.name}</b>
										</Go>
									),
								},
								{
									id: 'what',
									h: 'What',
									w: 'minmax(200px, 1.6fr)',
									cell: (a) => (
										<span className="block">
											{a.parts
												.map((p) => {
													const s = summary.get(p.serviceId)
													return s ? partLabel(s) : p.name
												})
												.join(', ')}
											{a.parts
												.filter((p) => p.kind === 'database' && p.engine === 'postgres')
												.map((p) => (
													<PITRLine key={p.serviceId} ws={w.id} id={p.serviceId} />
												))}
											{/* The reason goes here, where there is room; Last night keeps a short word. */}
											{(() => {
												const wait = waitingOf(a)
												const bad = a.parts.find((p) => p.state !== 'covered')
												const why = wait ? wait.reason : bad?.reason
												if (!why) return null
												return (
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
												)
											})()}
										</span>
									),
								},
								{
									id: 'last',
									h: 'Last night',
									w: '110px',
									cell: (a) => {
										if (waitingOf(a))
											return (
												<StateWord tone="warn" className="text-note">
													Waiting for key
												</StateWord>
											)
										const going = progressOf(a)
										if (going != null)
											return (
												<BarCell pct={going} tone="brand" label={`${a.name} backup`}>
													{going}%
												</BarCell>
											)
										const bad = a.parts.find((p) => p.state !== 'covered')
										const last = lastOkOf(a)
										if (bad)
											return (
												<StateWord tone={STATE_DOT[bad.state]} className="text-note">
													{STATE_SHORT[bad.state]}
												</StateWord>
											)
										return last ? (
											<span className="inline-flex items-center gap-1.5">
												<CheckIcon className="size-3.75 text-ok" aria-hidden="true" />
												{clock(last)}
											</span>
										) : (
											<span className="text-ink-3">Not yet</span>
										)
									},
								},
								{
									id: 'size',
									h: 'Size',
									w: '110px',
									cell: (a) => {
										const b = sizeOf(a)
										const added = addedOf(a)
										const rest = unmeasuredOf(a)
										return (
											<span className="tabular-nums">
												{b ? size(b) : '—'}
												{b > 0 && added > 0 && (
													<span className="block text-note text-ink-3">{size(added)} new</span>
												)}
												{rest > 0 && (
													<span className="block text-note text-ink-3">{count(rest)} not measured yet</span>
												)}
											</span>
										)
									},
								},
								{
									id: 'actions',
									role: 'end',
									h: '',
									hLabel: 'Back up now and Restore',
									w: '250px',
									// On a phone the buttons get their own row under the name (#1948).
									narrowBelow: true,
									className: 'flex items-center justify-end gap-0.5 @max-row:justify-start',
									cell: (a) => (
										<>
											{dev && (
												<BackUpNow
													ws={w.id}
													parts={a.parts}
													name={a.name}
													seeHref={`/${w.id}/backups?app=${a.id}`}
													button={(b) => (
														<Button size="sm" variant="ghost" disabled={b.disabled} onClick={b.onClick}>
															{b.label}
														</Button>
													)}
												/>
											)}
											<Button
												size="sm"
												variant="ghost"
												aria-expanded={openApp?.id === a.id}
												onClick={() =>
													navigate({
														href:
															openApp?.id === a.id
																? `/${w.id}/backups`
																: `/${w.id}/backups?app=${appKey(a.id)}`,
													})
												}
											>
												{openApp?.id === a.id ? 'Close' : 'Restore'}
											</Button>
										</>
									),
								},
							]}
						/>
					)}
					{openApp && <AppBackups parts={openApp.parts} part={part} />}
					{without.length > 0 && (
						<p className="mt-2.5 text-note text-ink-3">
							Nothing to back up for {without.map((a) => a.name).join(', ')}: they keep no data on the server.
						</p>
					)}
				</Section>
			</div>
			<DeletedApps ws={w.id} admin={atLeast(w.role, 'admin')} />
		</div>
	)
}
