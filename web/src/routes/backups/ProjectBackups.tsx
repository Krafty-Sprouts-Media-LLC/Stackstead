// A project's Backups section (redesign/v3/project-backups.html): how its
// services are covered, and the policy a new service here starts with.
import { useQuery } from '@tanstack/react-query'
import { coverageQuery, policiesQuery, STATE_LABEL } from '@/api/backups'
import { Panel, SimpleTable, Status } from '@/components/kit'
import { ago } from '@/lib/format'
import { HrefLink } from '@/shell/thing-nav'
import { useCurrentWorkspace } from '@/workspace'
import { STATE_TONE } from './BackupsPage'
import { serviceBackups } from './CoverageSection'
import { keepWords, scheduleWords } from './PoliciesSection'

export function ProjectBackups({ projectId }: { projectId: string }) {
	const w = useCurrentWorkspace()
	const coverage = useQuery(coverageQuery(w.id))
	const policies = useQuery(policiesQuery(w.id))
	const rows = (coverage.data ?? []).filter((c) => c.projectId === projectId)
	const def = policies.data?.find((p) => p.isDefault)
	return (
		<div className="grid gap-5">
			<Panel
				title="What is covered"
				note={`${rows.filter((c) => c.state === 'covered').length} of ${rows.length} services`}
				pad={false}
			>
				{coverage.isError ? (
					<p className="px-5 py-4 text-ink-2">Coverage could not be read. {coverage.error.message}</p>
				) : (
					<SimpleTable
						rows={rows}
						rowKey={(c) => c.serviceId}
						empty="No services in this project yet."
						cols={[
							{
								id: 'name',
								h: 'Service',
								cell: (c) => (
									<HrefLink href={serviceBackups(w.id, c)} className="font-medium">
										{c.name}
									</HrefLink>
								),
							},
							{ id: 'env', h: 'Environment', cell: (c) => c.env },
							{
								id: 'state',
								h: 'State',
								cell: (c) => <Status tone={STATE_TONE[c.state]}>{STATE_LABEL[c.state]}</Status>,
							},
							{ id: 'last', h: 'Last good copy', cell: (c) => (c.lastOk ? ago(c.lastOk) : 'none yet') },
							{ id: 'policy', h: 'Policy', cell: (c) => c.policy || 'none' },
						]}
					/>
				)}
			</Panel>
			<Panel title="What a new service here starts with">
				<p className="text-ink-2">
					{def
						? `The ${def.name} policy: ${scheduleWords(def).toLowerCase()}, keeping ${keepWords(def)}.`
						: 'Nothing yet: new services start backing up once a storage passes its test.'}
				</p>
			</Panel>
		</div>
	)
}
