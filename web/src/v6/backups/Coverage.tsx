// Backups, Coverage: the numbers, what needs attention, what each service has
// backed up and where, and the storages. A count is the storages that hold a
// fresh copy; a schedule alone never earns one.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import {
	coverageQuery,
	fullness,
	PART_LABEL,
	post,
	type ServiceCoverage,
	STATE_LABEL,
	storagesQuery,
	usedOf,
} from '@/api/backups'
import { Button } from '@/components/ui/button'
import { ago, gb } from '@/lib/format'
import { atLeast, useCurrentWorkspace } from '@/workspace'
import { Figures } from '../figures'
import { Go } from '../link'
import { Problem } from '../problem'
import { MORE, Section } from '../section'
import { StateWord } from '../state'
import { Table } from '../table'
import { LINK_BUTTON, STATE_DOT, serviceBackups } from './shared'

/** "2 of 2", "1 of 2" or "none yet", for a part. */
function held(c: ServiceCoverage, part: string) {
	const p = c.parts.find((x) => x.part === part || (part === 'volumes' && x.part === 'files'))
	if (!p) return <span className="text-ink-3">–</span>
	const tone = p.held === p.wanted ? 'ok' : p.held > 0 ? 'warn' : 'err'
	return (
		<StateWord tone={tone}>{p.held === 0 && !p.lastAt ? 'none yet' : `${p.held} of ${p.wanted}`}</StateWord>
	)
}

export function Coverage() {
	const w = useCurrentWorkspace()
	const qc = useQueryClient()
	const coverage = useQuery(coverageQuery(w.id))
	const storages = useQuery(storagesQuery(w.id))
	const dev = atLeast(w.role, 'developer')
	const admin = atLeast(w.role, 'admin')
	const now = useMutation({
		mutationFn: (c: ServiceCoverage) =>
			post<{ queued: number; alreadyQueued?: boolean }>(
				`/api/v1/workspaces/${w.id}/services/${c.serviceId}/backup/run`,
			),
		onSuccess: (r, c) => {
			toast.success(
				r.alreadyQueued
					? `A backup of ${c.name} is already on its way.`
					: `Backing up ${c.name}: it starts within a minute.`,
			)
			qc.invalidateQueries({ queryKey: ['backups', w.id] })
		},
		onError: (e) => toast.error(e.message),
	})

	if (coverage.isError)
		return <p className="text-ink-2">Coverage could not be read. {coverage.error.message}</p>
	if (!coverage.data) return <p className="text-ink-2">Looking at what is protected…</p>
	const services = coverage.data.filter((c) => c.kind !== 'platform')
	const platform = coverage.data.find((c) => c.kind === 'platform')
	const covered = services.filter((c) => c.state === 'covered').length
	const lastOk = services
		.map((c) => c.lastOk)
		.filter((x): x is string => !!x)
		.sort()
		.at(-1)
	const kept = storages.data ?? []
	const stored = kept.reduce((n, s) => n + s.usedBytes, 0)
	const trouble = services.filter(
		(c) => c.state === 'one-place' || c.state === 'late' || c.state === 'failing',
	)
	const full = kept.filter((s) => fullness(s) >= 80)

	return (
		<div className="grid grid-cols-1 gap-10">
			<Figures
				items={[
					{
						label: 'Fully covered',
						value: `${covered} / ${services.length}`,
						note:
							services.length - covered ? (
								<StateWord tone="warn">{`${services.length - covered} not in every storage`}</StateWord>
							) : undefined,
					},
					{ label: 'Last good backup', value: lastOk ? ago(lastOk) : 'none yet' },
					{
						label: 'Stored',
						value: gb(stored),
						note: `In ${kept.length} storage${kept.length === 1 ? '' : 's'}`,
					},
					...(platform
						? [
								{
									label: 'Stackstead itself',
									value: platform.lastOk ? ago(platform.lastOk) : 'none yet',
									note: <StateWord tone={STATE_DOT[platform.state]}>{STATE_LABEL[platform.state]}</StateWord>,
									hint: "The control server's own database, backed up like a service.",
								},
							]
						: []),
				]}
			/>

			{(trouble.length > 0 || full.length > 0) && (
				<Section title="Needs attention" count={trouble.length + full.length}>
					{trouble.map((c) => (
						<Problem
							key={c.serviceId}
							tone={c.state === 'one-place' ? 'warn' : 'err'}
							title={`${c.name}: ${STATE_LABEL[c.state].toLowerCase()}`}
							cause={c.reason}
						>
							<Go href={serviceBackups(w.id, c)} className={LINK_BUTTON}>
								Open its backups
							</Go>
						</Problem>
					))}
					{full.map((s) => (
						<Problem
							key={s.id}
							tone={fullness(s) >= 95 ? 'err' : 'warn'}
							title={`${s.name} is ${fullness(s)}% full`}
							cause={`It holds ${usedOf(s)}. When it is full, new backups to it fail.`}
						>
							<Go href={`/w/${w.id}/backups/storage`} className={LINK_BUTTON}>
								Open storage
							</Go>
						</Problem>
					))}
				</Section>
			)}

			<Section
				title="What is protected"
				count={services.length}
				hint="A count is the storages that hold a fresh copy. A schedule alone never earns one."
			>
				<Table
					label="What is protected"
					rows={services}
					rowKey={(c) => c.serviceId}
					empty="No services yet. A service is backed up as soon as it exists and a storage works."
					cols={[
						{
							id: 'name',
							h: 'Service',
							cell: (c) => (
								<div className="min-w-0">
									<Go href={serviceBackups(w.id, c)} className="font-medium hover:underline" title={c.name}>
										{c.name}
									</Go>
									<div className="text-note text-ink-3">
										{c.project} · {c.env}
									</div>
								</div>
							),
						},
						{
							id: 'state',
							h: 'State',
							cell: (c) => <StateWord tone={STATE_DOT[c.state]}>{STATE_LABEL[c.state]}</StateWord>,
						},
						{ id: 'database', h: PART_LABEL.database, cell: (c) => held(c, 'database') },
						{ id: 'files', h: PART_LABEL.volumes, cell: (c) => held(c, 'volumes') },
						{ id: 'settings', h: PART_LABEL.settings, cell: (c) => held(c, 'settings') },
						{ id: 'last', h: 'Last good copy', cell: (c) => (c.lastOk ? ago(c.lastOk) : 'none yet') },
						{
							id: 'policy',
							h: 'Policy',
							cell: (c) => c.policy || <span className="text-ink-3">none</span>,
						},
						...(dev
							? [
									{
										id: 'now',
										h: <span className="sr-only">Back up</span>,
										className: 'text-right',
										cell: (c: ServiceCoverage) =>
											c.policyId ? (
												<Button
													size="sm"
													variant="outline"
													disabled={now.isPending}
													onClick={() => now.mutate(c)}
												>
													Back up now
												</Button>
											) : null,
									},
								]
							: []),
					]}
				/>
			</Section>

			<Section
				title="Where backups are kept"
				count={kept.length}
				action={
					admin ? (
						<Go href={`/w/${w.id}/backups/storage`} className={MORE}>
							Manage storage
						</Go>
					) : undefined
				}
			>
				{storages.isError ? (
					<p className="text-ink-2">Storages could not be read. {storages.error.message}</p>
				) : (
					<Table
						label="Where backups are kept"
						rows={kept}
						rowKey={(s) => s.id}
						empty={
							admin
								? 'No storage yet. Add an S3 bucket (Backblaze B2, Cloudflare R2, Wasabi, AWS) in Storage, and every service starts backing up daily.'
								: 'No storage yet. An admin adds one, and every service starts backing up daily.'
						}
						cols={[
							{ id: 'name', h: 'Storage', cell: (s) => <span className="font-medium">{s.name}</span> },
							{ id: 'used', h: 'Holds', cell: (s) => usedOf(s) },
							{
								id: 'state',
								h: 'State',
								cell: (s) =>
									s.ready ? (
										<StateWord tone="ok">Working</StateWord>
									) : (
										<StateWord tone={s.checkError ? 'err' : 'off'}>
											{s.checkError ? 'Failing' : 'Not tested'}
										</StateWord>
									),
							},
							{ id: 'checked', h: 'Last checked', cell: (s) => ago(s.checkedAt) },
						]}
					/>
				)}
			</Section>
		</div>
	)
}
