// A part's Backups section (redesign/v3/service-backups.html): what its
// backup holds and where, its policy, the moments you can go back to, and
// Restore: into a test copy (developers), or replacing the live data directly
// (admins, after typing its name). A PostgreSQL part also lists the snapshots
// taken before its deploys, next to its backups (ruling 2026-11-24). One
// that keeps every change can also go back to a second it chooses, or to a
// named moment (Phase 9 point-in-time, task 6).
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { useState } from 'react'
import { toast } from 'sonner'
import { serviceQuery } from '@/api/apps'
import {
	type BackupRun,
	type BucketPlace,
	backupsPath,
	coverageQuery,
	PART_LABEL,
	policiesQuery,
	post,
	restorePasswords,
	testsQuery,
} from '@/api/backups'
import { dayTime, momentsQuery, pitrQuery, refuseSecond, utcEcho, windowSentence } from '@/api/pitr'
import { FormError } from '@/auth/layout'
import { Confirm, useLast } from '@/components/confirm'
import { Choice } from '@/components/form'
import { Section } from '@/components/section'
import { Table } from '@/components/table'
import { Button } from '@/components/ui/button'
import {
	Dialog,
	DialogContent,
	DialogDescription,
	DialogFooter,
	DialogHeader,
	DialogTitle,
} from '@/components/ui/dialog'
import { ago, when } from '@/lib/format'
import { databaseOf } from '@/routes/apps/part/database/Connect'
import { SnapshotsSection } from '@/routes/apps/part/database/Snapshots'
import { ToneWord } from '@/routes/apps/part/tone'
import { BackUpNow } from '@/routes/backups/BackUpNow'
import { RestoreTestBox } from '@/routes/backups/RestoreTestBox'
import { RunsTable } from '@/routes/backups/Runs'
import {
	askedToConfirm,
	nextWords,
	removesIn,
	STATE_DOT as STATE_TONE,
	scheduleWords,
} from '@/routes/backups/shared'
import { atLeast, useCurrentWorkspace } from '@/workspace'

/**
 * Where in the bucket a part's backups are (#1097), so a person can find
 * them by hand: the restic folder and the host its restore points carry,
 * and the folder of every change. Each folder has a README.txt saying how
 * to restore without Stackstead.
 */
export function BucketPlaces({ places }: { places: BucketPlace[] }) {
	return (
		<div className="border-t px-5 py-3">
			<div className="text-note text-ink-3">Where in the bucket</div>
			<ul className="mt-1 grid gap-1 text-ui">
				{places.map((p) => (
					<li key={p.storageId}>
						<span className="text-ink-2">{p.storage}: </span>
						<code className="font-mono text-note break-all">{p.folder}</code>
						<span className="text-ink-3"> (restic host </span>
						<code className="font-mono text-note break-all">{p.host}</code>
						<span className="text-ink-3">)</span>
						{p.wal && (
							<>
								<span className="text-ink-3">; every change in </span>
								<code className="font-mono text-note break-all">{p.wal}</code>
							</>
						)}
					</li>
				))}
			</ul>
			<p className="mt-1 text-note text-ink-3">
				Each folder has a README.txt that names its apps and parts and says how to restore them without
				Stackstead.
			</p>
		</div>
	)
}

/** The parts a kind of service can back up. */
const partsOf = (kind: string) => (kind === 'database' ? ['database', 'settings'] : ['volumes', 'settings'])

/** Restore a point: into a test copy, or straight over the live data. */
export function RestoreDialog({
	run,
	service,
	kind,
	postgres,
	onOpenChange,
}: {
	run: BackupRun | null
	service: { id: string; name: string }
	kind: string
	postgres: boolean
	onOpenChange: (o: boolean) => void
}) {
	const w = useCurrentWorkspace()
	const navigate = useNavigate()
	const admin = atLeast(w.role, 'admin')
	const data = kind === 'database' ? 'database' : 'volumes'
	const [parts, setParts] = useState<string[]>([data])
	const [error, setError] = useState('')
	const [replacing, setReplacing] = useState(false)
	const at = run?.finishedAt ?? run?.queuedAt
	// v6 names the point "last night" when it is from the last day or so.
	const lastNight = !!at && Date.now() - Date.parse(at) < 36 * 60 * 60 * 1000
	const win = useQuery({ ...pitrQuery(w.id, service.id), enabled: postgres && !!run })
	const moments = useQuery({
		...momentsQuery(w.id, service.id),
		enabled: postgres && !!run && !!win.data?.on,
	})
	const reachable = (moments.data ?? []).filter((m) => m.reachable)
	const canGoBack = !!win.data?.on && !!win.data.from && !!win.data.to
	const [point, setPoint] = useState<'backup' | 'second' | 'moment'>('backup')
	const [second, setSecond] = useState('')
	const [moment, setMoment] = useState('')
	const chosen = second ? new Date(second) : null
	const refused =
		point === 'second' && win.data
			? chosen && !Number.isNaN(chosen.getTime())
				? refuseSecond(win.data, chosen)
				: 'Choose a date and a time.'
			: point === 'moment' && !moment
				? 'Choose a named moment.'
				: ''
	const input =
		point === 'second'
			? { serviceId: service.id, storageId: run?.storageId, point, at: chosen?.toISOString(), parts }
			: point === 'moment'
				? { serviceId: service.id, storageId: run?.storageId, point, moment, parts }
				: { serviceId: service.id, storageId: run?.storageId, at, parts }
	const start = useMutation({
		mutationFn: () => post<{ id: string; password: string }>(`${backupsPath(w.id)}/restores`, input),
		onSuccess: (r) => {
			restorePasswords.set(r.id, r.password)
			onOpenChange(false)
			navigate({ href: `/${w.id}/backups/restores/${r.id}` })
		},
		onError: (e) => setError(e.message),
	})
	return (
		<>
			<Dialog open={!!run} onOpenChange={onOpenChange}>
				<DialogContent className="sm:max-w-lg">
					<DialogHeader>
						<DialogTitle>
							{point === 'backup'
								? `Restore ${service.name} from ${lastNight ? 'last night' : at ? when(at) : 'this point'}?`
								: `Restore ${service.name} to ${point === 'second' ? 'the second you choose' : 'a named moment'}?`}
						</DialogTitle>
						<DialogDescription>
							{point !== 'backup'
								? 'Its kept changes, replayed onto a backup'
								: lastNight
									? "Last night's backup"
									: `The backup from ${at ? when(at) : 'this point'}`}
							, in {run?.storage}. Into a test copy first: it opens beside the live one, on its own network,
							so you can look before anything live changes. Replacing the live data is one more step from
							there, after an undo point is taken.
							{kind !== 'database' &&
								' The databases linked to it are restored with it, into copies of their own.'}
						</DialogDescription>
					</DialogHeader>
					{canGoBack && win.data && (
						<fieldset className="grid gap-1.5">
							<legend className="mb-1 text-ui font-medium">When</legend>
							<label className="flex items-center gap-2 text-ui">
								<input
									type="radio"
									name="point"
									checked={point === 'backup'}
									onChange={() => setPoint('backup')}
								/>
								This backup{at ? `, from ${when(at)}` : ''}
							</label>
							<label className="flex items-center gap-2 text-ui">
								<input
									type="radio"
									name="point"
									checked={point === 'second'}
									onChange={() => setPoint('second')}
								/>
								A moment you choose
							</label>
							{point === 'second' && (
								<div className="ml-6 grid gap-1 text-note">
									<p className="text-ink-3">{windowSentence(win.data)}</p>
									<input
										type="datetime-local"
										step={1}
										aria-label="The second to go back to"
										className="w-fit rounded-md border border-line bg-surface px-2 py-1 text-ui"
										value={second}
										onChange={(e) => setSecond(e.target.value)}
									/>
									{chosen && !Number.isNaN(chosen.getTime()) && !refused && (
										<p className="text-ink-2">{utcEcho(chosen)}</p>
									)}
								</div>
							)}
							{reachable.length > 0 && (
								<label className="flex items-center gap-2 text-ui">
									<input
										type="radio"
										name="point"
										checked={point === 'moment'}
										onChange={() => setPoint('moment')}
									/>
									A named moment
								</label>
							)}
							{point === 'moment' && (
								<select
									aria-label="The named moment"
									className="ml-6 w-fit rounded-md border border-line bg-surface px-2 py-1 text-ui"
									value={moment}
									onChange={(e) => setMoment(e.target.value)}
								>
									<option value="">Choose…</option>
									{reachable.map((m) => (
										<option key={m.id} value={m.id}>
											{m.name}, {dayTime(m.at)}
										</option>
									))}
								</select>
							)}
							{refused && second !== '' && <p className="ml-6 text-note text-err-ink">{refused}</p>}
						</fieldset>
					)}
					<fieldset className="grid gap-1.5">
						<legend className="mb-1 text-ui font-medium">What to restore</legend>
						{partsOf(kind).map((p) => (
							<label key={p} className="flex items-center gap-2 text-ui">
								<input
									type="checkbox"
									checked={parts.includes(p)}
									onChange={(e) => setParts((x) => (e.target.checked ? [...x, p] : x.filter((y) => y !== p)))}
								/>
								{PART_LABEL[p]}
								{p === 'settings' && (
									<span className="text-ink-3">(comes back as changes for you to review)</span>
								)}
							</label>
						))}
					</fieldset>
					{error && <FormError>{error}</FormError>}
					<DialogFooter className="flex-wrap gap-2">
						<Button variant="ghost" onClick={() => onOpenChange(false)}>
							Cancel
						</Button>
						{admin && (
							<Button
								variant="ghost"
								disabled={parts.length === 0 || point !== 'backup'}
								onClick={() => setReplacing(true)}
							>
								Replace the live data directly…
							</Button>
						)}
						<Button
							disabled={parts.length === 0 || start.isPending || !!refused}
							onClick={() => start.mutate()}
						>
							Restore into a test copy
						</Button>
					</DialogFooter>
				</DialogContent>
			</Dialog>
			<Confirm
				open={replacing}
				onOpenChange={setReplacing}
				typed={service.name}
				title={`Replace ${service.name}'s live data?`}
				desc="This skips the test copy: an undo point is taken, then the live service moves to the restored data. Changes made since this backup are put aside for 7 days, where Undo can bring them back. Use it when the live data is clearly broken."
				action="Replace"
				onConfirm={async () => {
					const r = await post<{ id: string }>(`${backupsPath(w.id)}/replace`, {
						...input,
						confirmName: service.name,
					})
					setReplacing(false)
					onOpenChange(false)
					navigate({ href: `/${w.id}/backups/restores/${r.id}` })
				}}
			/>
		</>
	)
}

/**
 * What to know when a volume holds a database engine's files (#599): they
 * are copied while the app runs, and a server engine's copy may not start.
 */
export function liveDbNote(engine: string): string {
	if (engine === 'SQLite')
		return 'A volume holds a SQLite database file. Files are copied while the app runs, so a copy can catch it mid-write. A database service backs up safely; pausing the app during the copy comes later.'
	return `A volume holds a running ${engine} database's files. Copied while it runs, they may not start again, and the restore test only counts files, so it cannot tell. Back it up with a dump the app makes on a schedule${engine === 'PostgreSQL' ? ', or move it to a Stackstead database, which backs up safely' : ''}.`
}

/**
 * What a MySQL, MariaDB, PostgreSQL or ClickHouse (#2061) app part's files backup did about
 * its database (#1428), or "" when there is nothing to say. file is where the dump is when it
 * is not stackstead-dump.sql.
 */
export function dumpNote(dump: string | undefined, postgres = false, file?: string): string {
	if (dump === 'dump' && file)
		return `Its database is backed up with its own BACKUP command before its files are copied. Each restore point holds ${file} in the data folder: a whole copy that loads even if the copied files do not start.`
	if (dump === 'dump')
		return `Its database is dumped before its files are copied. Each restore point holds stackstead-dump.sql in the data folder: a whole copy that loads even if the copied files do not start.${postgres ? ' TimescaleDB, a PostgreSQL add-on, needs two extra steps to load it: see the backups guide.' : ''}`
	if (dump === 'stopped') return 'It was stopped at its last backup, so its files were copied whole.'
	if (dump === 'one')
		return 'Only its own database is dumped before its files are copied: its user can read no other, and no admin password is set. Any other database in it is in the copied files only, which may not start again. Set POSTGRESQL_POSTGRES_PASSWORD on this part to dump them all.'
	if (dump === 'missing')
		return "Its database files were copied while it ran, without a dump first, so this copy may not restore. Update this server's helper: the next backup dumps it first."
	return ''
}

/** A part's backups and, for PostgreSQL, its snapshots from before deploys. */
export function ServiceBackups({ id, name, kind }: { id: string; name: string; kind: string }) {
	const w = useCurrentWorkspace()
	const qc = useQueryClient()
	const svc = useQuery({ ...serviceQuery(w.id, id), enabled: kind === 'database' })
	const postgres = databaseOf(svc.data)?.engine === 'postgres'
	const coverage = useQuery(coverageQuery(w.id))
	const policies = useQuery(policiesQuery(w.id))
	const tests = useQuery(testsQuery(w.id))
	const dev = atLeast(w.role, 'developer')
	const admin = atLeast(w.role, 'admin')
	const c = coverage.data?.find((x) => x.serviceId === id)
	const [restoring, setRestoring] = useState<BackupRun | null>(null)
	// A policy that keeps fewer points removes some of the part's points at
	// its next backup: the server says how many, and it is asked first (#1271).
	const [moving, setMoving] = useState<{ policyId: string; words: string } | null>(null)
	const lastMoving = useLast(moving)
	const attachTo = (policyId: string, confirmedWords?: string) =>
		post(
			`/api/v1/workspaces/${w.id}/services/${id}/backup`,
			policyId
				? {
						policyId,
						parts: partsOf(kind),
						confirmLower: confirmedWords !== undefined,
						confirmedRemoves: confirmedWords === undefined ? undefined : removesIn(confirmedWords),
					}
				: { policyId: null },
			'PUT',
		)
	const attached = () => {
		toast.success('Saved.')
		qc.invalidateQueries({ queryKey: ['backups', w.id] })
	}
	const attach = useMutation({
		mutationFn: (policyId: string) => attachTo(policyId),
		onSuccess: attached,
		onError: (e, policyId) => {
			const words = askedToConfirm(e)
			if (words) setMoving({ policyId, words })
			else toast.error(e.message)
		},
	})

	const policy = policies.data?.find((p) => p.id === c?.policyId)
	return (
		<div className="mt-5 grid gap-5">
			{/* This part's own restore test, its reason when it failed: where its alert points (#1943). */}
			{(tests.data?.parts ?? [])
				.filter((t) => t.serviceId === id)
				.map((t) => (
					<RestoreTestBox key={t.part} last={t} next={tests.data?.next ?? null} />
				))}
			{/* When it is backed up: its policy, with the schedule, apart from restoring (#1098). */}
			<Section
				title="When it is backed up"
				note={
					policy
						? `${scheduleWords(policy)}${nextWords(policy.next) ? `. ${nextWords(policy.next)}` : ''}`
						: undefined
				}
			>
				<div className="flex flex-wrap items-center gap-3 px-5 py-3 text-ui">
					{admin ? (
						<div className="w-64">
							<Choice
								label="Policy"
								value={c?.policyId ?? ''}
								onChange={(v) => attach.mutate(v)}
								options={[
									['', 'No policy: not backed up'],
									...(policies.data ?? []).map((p): [string, string] => [p.id, p.name]),
								]}
							/>
						</div>
					) : (
						<span className="text-ink-2">Policy: {c?.policy || 'none'}</span>
					)}
				</div>
			</Section>

			<Section
				title={`What a backup of ${name} holds`}
				note={
					c ? (
						<ToneWord wrap tone={STATE_TONE[c.state]}>
							{c.reason || c.state}
						</ToneWord>
					) : undefined
				}
				action={
					dev && c?.policyId ? (
						<span className="flex flex-wrap items-center justify-end gap-2">
							<BackUpNow
								ws={w.id}
								parts={[c]}
								name={name}
								seeHref={`/${w.id}/backups?app=${c.projectId}`}
								button={(b) => (
									<Button size="sm" variant="outline" disabled={b.disabled} onClick={b.onClick}>
										{b.label}
									</Button>
								)}
							/>
						</span>
					) : undefined
				}
			>
				<Table
					label={`What a backup of ${name} holds`}
					empty=""
					rows={partsOf(kind).map((p) => ({ p, cov: c?.parts.find((x) => x.part === p) }))}
					rowKey={(r) => r.p}
					cols={[
						{ id: 'part', h: 'Part', cell: (r) => <span className="font-medium">{PART_LABEL[r.p]}</span> },
						{
							id: 'held',
							h: 'Fresh copies',
							cell: (r) =>
								r.cov ? (
									<ToneWord tone={r.cov.held === r.cov.wanted ? 'ok' : r.cov.held ? 'warn' : 'err'}>
										{`${r.cov.held} of ${r.cov.wanted} storages`}
									</ToneWord>
								) : (
									<span className="text-ink-3">
										{r.p === 'volumes' ? 'No volumes to copy' : 'Not backed up'}
									</span>
								),
						},
						{
							id: 'last',
							h: 'Last good copy',
							cell: (r) => (r.cov?.lastAt ? ago(r.cov.lastAt) : 'none yet'),
						},
					]}
				/>
				{dumpNote(c?.dump, postgres, c?.dumpFile) && (
					<div className="border-t px-5 py-3">
						<p
							className={
								c?.dump === 'missing' || c?.dump === 'one'
									? 'text-note text-warn-ink'
									: 'text-note text-ink-3'
							}
						>
							{dumpNote(c?.dump, postgres, c?.dumpFile)}
						</p>
					</div>
				)}
				{c?.sqliteHint && (
					<div className="border-t px-5 py-3">
						<p className="text-note text-ink-3">{liveDbNote(c.liveDbHint || 'SQLite')}</p>
					</div>
				)}
				{c?.places && c.places.length > 0 && <BucketPlaces places={c.places} />}
			</Section>

			<Section title="Moments you can go back to" note="Every backup of this service, newest first.">
				<RunsTable service={id} limit={50} onRestore={dev ? setRestoring : undefined} />
			</Section>
			{postgres && <SnapshotsSection id={id} name={name} />}
			<RestoreDialog
				run={restoring}
				service={{ id, name }}
				kind={kind}
				postgres={postgres}
				onOpenChange={(o) => !o && setRestoring(null)}
			/>
			<Confirm
				open={!!moving}
				onOpenChange={(o) => !o && setMoving(null)}
				title="Keep fewer restore points?"
				desc={lastMoving?.words ?? ''}
				action="Change policy"
				onConfirm={async () => {
					if (!moving) return
					try {
						await attachTo(moving.policyId, moving.words)
					} catch (e) {
						// More points would go than when asked: say the new count, ask again (#1290).
						const words = askedToConfirm(e)
						if (!words) throw e
						setMoving({ policyId: moving.policyId, words })
						throw new Error('')
					}
					attached()
					setMoving(null)
				}}
			/>
		</div>
	)
}
