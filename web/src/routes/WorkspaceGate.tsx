// Wraps every page inside a workspace. The route guard checks membership on
// the way in; this keeps checking while the page is open, because a person can
// be removed (or leave) while looking at it. They then see a plain sentence
// instead of a broken page.
import { Outlet, useNavigate, useParams } from '@tanstack/react-router'
import { useMe } from '@/auth/session'
import { EmptyState, PageHeader } from '@/components/kit'
import { Button } from '@/components/ui/button'

/** Renders the page while the person is a member, else says they no longer are. */
export function WorkspaceGate() {
	const { ws } = useParams({ from: '/shell/w/$ws' })
	const me = useMe()
	const navigate = useNavigate()
	const member = me.data?.workspaces.some((w) => w.id === ws)
	if (me.data && !member)
		return (
			<>
				<PageHeader title="Not in this workspace" />
				<EmptyState
					icon="ph-users"
					title="You are no longer in this workspace"
					text="You left it, or an owner or admin removed you. Ask them to invite you again if you need it."
					action={
						<Button size="sm" variant="outline" onClick={() => navigate({ to: '/' })}>
							Go to your workspaces
						</Button>
					}
				/>
			</>
		)
	return <Outlet />
}
