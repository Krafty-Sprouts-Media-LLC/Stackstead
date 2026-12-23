// Shown to someone signed in who belongs to no workspace: they left or were
// removed from their last one, or have not been invited anywhere yet.
import { Empty } from '@/components/empty'
import { PageHead } from '@/components/page-head'
import { Panel } from '@/components/panel'

/** The page. */
export function NoWorkspacePage() {
	return (
		<div className="tracking-body">
			<PageHead title="No workspace yet" />
			<Panel label="No workspace yet" className="px-5.5">
				<Empty
					title="You are not in any workspace"
					text="Ask a workspace owner to invite you. Their invite link brings you straight in."
				/>
			</Panel>
		</div>
	)
}
