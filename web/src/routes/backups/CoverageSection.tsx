// Backups, Coverage (redesign/v3/backups.html): the numbers, what needs
// attention, what each service has backed up and where, and the storages.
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
import { Issue, Issues, Numbers, Panel, SimpleTable, Status } from '@/components/kit'
import { Button } from '@/components/ui/button'
import { ago, gb } from '@/lib/format'
import { HrefLink } from '@/shell/thing-nav'
import { atLeast, useCurrentWorkspace } from '@/workspace'
import { STATE_TONE } from './BackupsPage'

/** Where a service's backups are, on its own page. */
export const serviceBackups = (ws: string, c: Pick<ServiceCoverage, 'kind' | 'serviceId'>) =>
	`/w/${ws}/${c.kind === 'database' ? 'databases' : 'services'}/${c.serviceId}/backups`

/** "2 of 2", "1 of 2" or "none yet", for a part. */
function held(c: ServiceCoverage, part: string) {
	const p = c.parts.find((x) => x.part === part || (part === 'volumes' && x.part === 'files'))
	if (!p) return <span className="text-ink-3">–</span>
	const tone = p.held === p.wanted ? 'ok' : p.held > 0 ? 'warn' : 'err'
	return <Status tone={tone}>{p.held === 0 && !p.lastAt ? 'none yet' : `${p.held} of ${p.wanted}`}</Status>
}

export function CoverageSection() {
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
	const list = coverage.data ?? []
	const services = list.filter((c) => c.kind !== 'platform')
	const platform = list.find((c) => c.kind === 'platform')
	const covered = services.filter((c) => c.state === 'covered').length
	const lastOk = services
		.map((c) => c.lastOk)
		.filter((x): x is string => !!x)
		.sort()
		.at(-1)
	const stored = (storages.data ?? []).reduce((n, s) => n + s.usedBytes, 0)
	const trouble = services.filter(
		(c) => c.state === 'one-place' || c.state === 'late' || c.state === 'failing',
	)
	const full = (storages.data ?? []).filter((s) => fullness(s) >= 80)

	return (
		<div className="grid gap-5">
			<Numbers
				items={[
					{
						label: 'Fully covered',
						value: `${covered} / ${services.length}`,
						note: services.length - covered ? `${services.length - covered} not in every storage` : undefined,
						tone: covered < services.length ? 'warn' : undefined,
					},
					{ label: 'Last good backup', value: lastOk ? ago(lastOk) : 'none yet' },
					{
						label: 'Stored',
						value: gb(stored),
						note: `In ${storages.data?.length ?? 0} storage${storages.data?.length === 1 ? '' : 's'}`,
					},
					...(platform
						? [
								{
									label: 'Stackstead itself',
									value: platform.lastOk ? ago(platform.lastOk) : 'none yet',
									note: STATE_LABEL[platform.state],
									tone: STATE_TONE[platform.state] === 'ok' ? undefined : STATE_TONE[platform.state],
								},
							]
						: []),
				]}
			/>

			{(trouble.length > 0 || full.length > 0) && (
				<Issues>
					{trouble.map((c) => (
						<Issue
							key={c.serviceId}
							tone={STATE_TONE[c.state]}
							icon="shield-check"
							title={`${c.name}: ${STATE_LABEL[c.state].toLowerCase()}`}
							body={c.reason}
							action={
								<HrefLink
									href={serviceBackups(w.id, c)}
									className="rounded-lg border bg-surface px-3 py-1.5 text-[13px] font-medium"
								>
									Open its backups
								</HrefLink>
							}
						/>
					))}
					{full.map((s) => (
						<Issue
							key={s.id}
							tone={fullness(s) >= 95 ? 'err' : 'warn'}
							icon="database"
							title={`${s.name} is ${fullness(s)}% full`}
							body={`It holds ${usedOf(s)}. When it is full, new backups to it fail.`}
							action={
								<HrefLink
									href={`/w/${w.id}/backups/storage`}
									className="rounded-lg border bg-surface px-3 py-1.5 text-[13px] font-medium"
								>
									Open storage
								</HrefLink>
							}
						/>
					))}
				</Issues>
			)}

			<Panel title="What is protected" note={`${services.length} services`} pad={false}>
				<div className="overflow-x-auto">
					<SimpleTable
						rows={services}
						rowKey={(c) => c.serviceId}
						empty="No services yet. A service is backed up as soon as it exists and a storage works."
						cols={[
							{
								id: 'name',
								h: 'Service',
								cell: (c) => (
									<div className="min-w-0">
										<HrefLink href={serviceBackups(w.id, c)} className="font-medium" title={c.name}>
											{c.name}
										</HrefLink>
										<div className="text-[12px] text-ink-3">
											{c.project} · {c.env}
										</div>
									</div>
								),
							},
							{
								id: 'state',
								h: 'State',
								cell: (c) => <Status tone={STATE_TONE[c.state]}>{STATE_LABEL[c.state]}</Status>,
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
											h: '',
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
				</div>
				<p className="border-t px-5 py-2.5 text-[12.5px] text-ink-3">
					A count is the storages that hold a fresh copy. A schedule alone never earns one.
				</p>
			</Panel>

			<Panel
				title="Where backups are kept"
				actions={
					admin ? (
						<HrefLink href={`/w/${w.id}/backups/storage`} className="pr-2 text-[13px] font-medium text-ink-2">
							Manage storage
						</HrefLink>
					) : undefined
				}
				pad={false}
			>
				<SimpleTable
					rows={storages.data ?? []}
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
									<Status tone="ok">Working</Status>
								) : (
									<Status tone={s.checkError ? 'err' : 'idle'}>
										{s.checkError ? 'Failing' : 'Not tested'}
									</Status>
								),
						},
						{ id: 'checked', h: 'Last checked', cell: (s) => ago(s.checkedAt) },
					]}
				/>
			</Panel>
		</div>
	)
}
