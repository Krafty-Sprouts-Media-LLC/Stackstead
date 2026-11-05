// The start page until the real Home lands (#14): it proves the dashboard,
// the API client and the control server are wired together.
import { useQuery } from '@tanstack/react-query'
import { api } from '@/api/client'
import type { SetupStatus } from '@/api/types'
import { PageHeader, Panel, Status } from '@/components/kit'

/** Shows whether the control server answers and whether setup is still needed. */
export function HomePage() {
	const setup = useQuery({
		queryKey: ['setup-status'],
		queryFn: () => api<SetupStatus>('/api/v1/setup/status'),
	})
	return (
		<>
			<PageHeader title="Home" desc="The state of this control server." />
			<Panel title="Control server">
				{setup.isPending && <Status tone="run">Checking</Status>}
				{setup.isError && (
					<div className="space-y-1">
						<Status tone="err">Not answering</Status>
						<p className="text-[13px] text-muted-foreground">{setup.error.message}</p>
					</div>
				)}
				{setup.data && (
					<div className="space-y-1">
						<Status tone={setup.data.needed ? 'warn' : 'ok'}>
							{setup.data.needed ? 'Waiting for setup' : 'Running'}
						</Status>
						<p className="text-[13px] text-muted-foreground">
							{setup.data.needed
								? 'The control server is running and waiting for first-time setup. Open the setup link printed by the installer.'
								: 'The control server is running and set up.'}
						</p>
					</div>
				)}
			</Panel>
		</>
	)
}
