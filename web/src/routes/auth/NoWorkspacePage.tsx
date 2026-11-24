// Shown to someone signed in who belongs to no workspace: they left or were
// removed from their last one, or have not been invited anywhere yet.
import { Empty } from '@/components/empty'

/** The page. */
export function NoWorkspacePage() {
	return (
		<div className="mx-auto max-w-270 py-3">
			<h1 className="text-title font-semibold tracking-tight">No workspace yet</h1>
			<div className="mt-7">
				<Empty
					title="You are not in any workspace"
					text="Ask a workspace owner to invite you. Their invite link brings you straight in."
				/>
			</div>
		</div>
	)
}
