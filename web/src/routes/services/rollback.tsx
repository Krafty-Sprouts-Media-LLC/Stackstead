// The rollback mark on a deployment's row: a rollback is said so in every
// deployment list, with the version it went back to, so it does not read like
// any other deploy. Other deployments show nothing here.
import { Undo2Icon } from 'lucide-react'
import { deployVersion } from '@/lib/version'

/** The mark for a rollback, or nothing for any other deployment. */
export function RollbackTag({
	d,
}: {
	d: { trigger: string; tag: string; source?: string; commit?: string | null }
}) {
	if (d.trigger !== 'rollback') return null
	return (
		<span className="inline-flex items-center gap-1 font-medium text-ink-2">
			<Undo2Icon className="size-3" aria-hidden="true" />
			Rollback to {deployVersion(d)}
		</span>
	)
}
