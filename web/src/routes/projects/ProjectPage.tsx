// One project: its environments and their services.
// Placeholder: the page itself lands in Task 24.
import { PageHeader } from '@/components/kit'
/** One project; env is the environment name from the address. */
export function ProjectPage({ id, env }: { id: string; env?: string }) {
	return <PageHeader title="Project" desc={`${id} ${env ?? ''}`} />
}
