// Wraps every page inside a workspace. The route guard checks membership on
// the way in; this keeps checking while the page is open, because a person can
// be removed (or leave) while looking at it. They then see a plain sentence
// instead of a broken page.
import { Outlet, useNavigate, useParams } from '@tanstack/react-router'
import { useMe } from '@/auth/session'
import { Empty } from '@/components/empty'
import { Button } from '@/components/ui/button'

/** Renders the page while the person is a member, else says they no longer are. */
export function WorkspaceGate() {
	const { ws } = useParams({ from: '/shell/$ws' })
	const me = useMe()
	const navigate = useNavigate()
	const member = me.data?.workspaces.some((w) => w.id === ws)
	if (me.data && !member)
		return (
			<div className="mx-auto max-w-270 py-3">
				<h1 className="text-title font-semibold tracking-tight">Not in this workspace</h1>
				<div className="mt-7">
					<Empty
						title="You are no longer in this workspace"
						text="You left it, or an owner or admin removed you. Ask them to invite you again if you need it."
						action={
							<Button size="sm" variant="outline" onClick={() => navigate({ to: '/' })}>
								Go to your workspaces
							</Button>
						}
					/>
				</div>
			</div>
		)
	return <Outlet />
}
