// One database: connection, linked apps, connect from your computer, settings.
// Placeholder: the page itself lands in Task 26.
import { PageHeader } from '@/components/kit'
/** A database page tab. */
export type DatabaseTab = 'overview' | 'settings'

/** One database. */
export function DatabasePage({ id, tab }: { id: string; tab: DatabaseTab }) {
	return <PageHeader title="Database" desc={`${id} ${tab}`} />
}
