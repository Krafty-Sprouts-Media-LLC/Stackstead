// Shown to someone signed in who belongs to no workspace: they left or were
// removed from their last one, or have not been invited anywhere yet.
import { EmptyState, PageHeader } from '@/components/kit'

/** The page. */
export function NoWorkspacePage() {
	return (
		<>
			<PageHeader title="No workspace yet" />
			<EmptyState
				icon="ph-users"
				title="You are not in any workspace"
				text="Ask a workspace owner to invite you. Their invite link brings you straight in."
			/>
		</>
	)
}
