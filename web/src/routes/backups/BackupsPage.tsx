// Backups, v6 (redesign/v6 views/more.js VIEWS.backups): one page. A
// sentence (when, where, kept how long, when last night's finished), the last
// 14 nights, the restore test, and What is backed up: one line per app with
// Back up now and Restore, each opening its parts' backups in place (?app=).
// The schedule, the storages, the other policies and the recovery key are in
// Settings, Backups (the owner's ruling, 2026-11-23).
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { ArrowRightIcon, DownloadIcon } from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'
import { projectsQuery } from '@/api/apps'
import {
	type BackupRun,
	coverageQuery,
	policiesQuery,
	post,
	runsQuery,
	type ServiceCoverage,
	storagesQuery,
	testsQuery,
} from '@/api/backups'
import { pitrQuery, windowLine } from '@/api/pitr'
import { FormError } from '@/auth/layout'
import { Dot } from '@/components/dot'
import { Go } from '@/components/link'
import { MORE, Section } from '@/components/section'
import { Seg } from '@/components/seg'
import { StateWord } from '@/components/state'
import { Button } from '@/components/ui/button'
import { cn } from '@/lib/utils'
import { partLabel } from '@/routes/apps/AppsPage'
import { AppTile } from '@/routes/apps/app-header'
import { useAppKey } from '@/routes/apps/PartChoice'
import { RestoreTestBox, RestoreTestPending } from '@/routes/backups/RestoreTestBox'
import { ServiceBackups } from '@/routes/backups/ServiceBackups'
import { keepWords, STATE_DOT } from '@/routes/backups/shared'
import { atLeast, useCurrentWorkspace } from '@/workspace'

const DAY = 86_400_000
const clock = (iso: string) => new Date(iso).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
const size = (b: number) =>
	b >= 1024 ** 3 ? `${+(b / 1024 ** 3).toFixed(1)} GB` : `${Math.max(1, Math.round(b / 1024 ** 2))} MB`

/** A UTC "03:00" in the viewer's own time. */
function localTime(utc: string) {
	const [h, m] = utc.split(':').map(Number)
	const d = new Date()
	d.setUTCHours(h, m || 0, 0, 0)
	return d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
}

/** How far a PostgreSQL part can go back, under its app's line (design 4). */
function PITRLine({ ws, id }: { ws: string; id: string }) {
	const q = useQuery(pitrQuery(ws, id))
	const line = q.data && windowLine(q.data)
	if (!line) return null
	return (
		<p className="mt-0.5 flex items-center gap-1.5 text-note text-ink-2">
			<Dot tone={line.tone === 'ok' ? 'ok' : line.tone === 'warn' ? 'warn' : 'off'} />
			{line.text}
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
		const label = new Date(from).toLocaleDateString([], { weekday: 'short', day: 'numeric', month: 'short' })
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
	const qc = useQueryClient()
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
	const now = useMutation({
		mutationFn: (ids: string[]) =>
			Promise.all(ids.map((id) => post(`/api/v1/workspaces/${w.id}/services/${id}/backup/run`))),
		onSuccess: () => {
			toast.success('Backing up: it starts within a minute.')
			qc.invalidateQueries({ queryKey: ['backups', w.id] })
		},
		onError: (e) => toast.error(e.message),
	})

	if (coverage.isError)
		return (
			<div className="mx-auto max-w-270 py-3">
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

	// What each service's latest successful backup weighs, newest run first in the list.
	const lastSize = new Map<string, number>()
	for (const r of runs.data ?? [])
		if (r.status === 'succeeded' && r.bytes && !lastSize.has(r.serviceId)) lastSize.set(r.serviceId, r.bytes)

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
	const kept = withData.reduce(
		(n, a) => n + a.parts.reduce((m, p) => m + (lastSize.get(p.serviceId) ?? 0), 0),
		0,
	)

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
			if (finished) sentence += ` Last night every one finished by ${clock(finished)}.`
		}
	}

	return (
		<div className="mx-auto max-w-270 py-3">
			<header>
				<h1 className="text-title font-semibold tracking-tight">Backups</h1>
				<p className="mt-1.5 text-ink-2">{sentence}</p>
			</header>

			<div className="mt-6 flex flex-wrap items-center gap-x-3 gap-y-2">
				<ol aria-label="The last 14 nights" className="flex gap-1">
					{ns.map((n) => (
						<li
							key={n.label}
							title={n.say}
							aria-label={n.say}
							className={cn(
								'h-7.5 w-4 rounded-sm',
								n.tone === 'ok' && 'bg-ok',
								n.tone === 'err' && 'bg-err',
								n.tone === 'off' && 'bg-fill-2',
							)}
						/>
					))}
				</ol>
				<span className="text-note text-ink-3">
					14 nights
					{missed ? `, ${missed} with a failure` : ns.some((n) => n.tone === 'ok') ? ', none missed' : ''}.
					{ready.length > 0 && ` ${size(used)} in ${ready.map((s) => s.name).join(' and ')}.`}
				</span>
			</div>

			{tests.data?.last ? (
				<RestoreTestBox last={tests.data.last} next={tests.data.next} />
			) : tests.data ? (
				<RestoreTestPending setting={tests.data.setting} />
			) : null}

			<div className="mt-9">
				<Section
					title="What is backed up"
					badge={
						<span className="text-ui font-normal text-ink-3 tabular-nums">
							{withData.length} app{withData.length === 1 ? '' : 's'}
							{kept ? `, ${size(kept)}` : ''}
						</span>
					}
					action={
						<Go href={`/${w.id}/settings/backups`} className={MORE}>
							Schedule and storage
							<ArrowRightIcon className="size-3.5" aria-hidden="true" />
						</Go>
					}
				>
					{coverage.isPending ? (
						<p role="status" className="text-ink-2">
							Looking at what is backed up…
						</p>
					) : withData.length === 0 ? (
						<p className="text-ink-2">No app keeps data on a server yet, so there is nothing to back up.</p>
					) : (
						<ul className="divide-y divide-line">
							{withData.map((a) => {
								const open = !!app && (app === a.id || app === appKey(a.id))
								const ids = a.parts.map((p) => p.serviceId)
								const bad = a.parts.find((p) => p.state !== 'covered')
								const last = a.parts.reduce<string | null>(
									(m, p) => (p.lastOk && (!m || p.lastOk > m) ? p.lastOk : m),
									null,
								)
								const bytes = (runs.data ?? [])
									.filter(
										(r) =>
											ids.includes(r.serviceId) &&
											r.status === 'succeeded' &&
											last &&
											r.finishedAt &&
											r.finishedAt <= last &&
											new Date(last).getTime() - new Date(r.finishedAt).getTime() < DAY,
									)
									.reduce((n, r) => n + r.bytes, 0)
								return (
									<li key={a.id} className="py-3">
										<div className="flex flex-wrap items-center gap-x-3.5 gap-y-2">
											<AppTile name={a.name} />
											<div className="min-w-50 flex-1">
												<Go href={`/${w.id}/apps/${appKey(a.id)}`} className="font-semibold hover:underline">
													{a.name}
												</Go>
												<p className="text-note text-ink-3">
													{a.parts
														.map((p) => {
															const b = lastSize.get(p.serviceId)
															const s = summary.get(p.serviceId)
															const n = s ? partLabel(s) : p.name
															return b ? `${n} ${size(b)}` : n
														})
														.join(', ')}
												</p>
												{a.parts
													.filter((p) => p.kind === 'database' && p.engine === 'postgres')
													.map((p) => (
														<PITRLine key={p.serviceId} ws={w.id} id={p.serviceId} />
													))}
											</div>
											{bad && (
												<StateWord tone={STATE_DOT[bad.state]} className="text-note">
													{bad.reason || 'Needs you'}
												</StateWord>
											)}
											<span className="text-note text-ink-3 tabular-nums max-sm:hidden">
												{last ? `${clock(last)}${bytes ? `, ${size(bytes)}` : ''}` : 'Not yet'}
											</span>
											<span className="flex gap-1">
												{dev && (
													<Button
														size="sm"
														variant="ghost"
														disabled={now.isPending || !a.parts.some((p) => p.policyId)}
														onClick={() =>
															now.mutate(a.parts.filter((p) => p.policyId).map((p) => p.serviceId))
														}
													>
														Back up now
													</Button>
												)}
												<Button
													size="sm"
													variant="ghost"
													aria-expanded={open}
													onClick={() =>
														navigate({
															href: open ? `/${w.id}/backups` : `/${w.id}/backups?app=${appKey(a.id)}`,
														})
													}
												>
													{open ? 'Close' : 'Restore'}
												</Button>
												{a.parts.some((p) => p.kind === 'database') && (
													<Button
														size="icon-sm"
														variant="ghost"
														disabled
														aria-label={`Download a dump of ${a.name}, coming soon`}
														title="Coming soon: last night's backup as a plain pg_dump file."
													>
														<DownloadIcon />
													</Button>
												)}
											</span>
										</div>
										{open && <AppBackups parts={a.parts} part={part} />}
									</li>
								)
							})}
						</ul>
					)}
					{without.length > 0 && (
						<p className="mt-3 text-note text-ink-3">
							Nothing to back up for {without.map((a) => a.name).join(', ')}: they keep no data on the server.
						</p>
					)}
				</Section>
			</div>
		</div>
	)
}
