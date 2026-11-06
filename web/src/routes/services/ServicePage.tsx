// One service: overview, deployments, logs, settings, and runs for scheduled jobs.
// Placeholder: the page itself lands in Task 25.
import { PageHeader } from '@/components/kit'
/** A service page tab. */
export type ServiceTab = 'overview' | 'deployments' | 'logs' | 'settings' | 'runs'

/** One service. */
export function ServicePage({ id, tab }: { id: string; tab: ServiceTab }) {
	return <PageHeader title="Service" desc={`${id} ${tab}`} />
}
