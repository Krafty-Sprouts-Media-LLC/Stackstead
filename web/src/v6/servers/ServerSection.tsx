// One server's Terminal and Settings tabs (v6): the same head and tabs as its
// Overview (head.tsx), then the tab: the terminal (coming soon), or its
// Settings on the settings engine (ServerSettings.tsx).
import { useQuery } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { useState } from 'react'
import { ApiError } from '@/api/client'
import { FormError } from '@/auth/layout'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { serverQuery } from '@/routes/servers/queries'
import { useCurrentWorkspace } from '@/workspace'
import { Empty } from '../empty'
import { AddServerDialog } from './AddServerDialog'
import { ServerHead, type ServerTab } from './head'
import { ServerSettings } from './ServerSettings'

export type { ServerTab }

/** The page for server id, on its Builds or Settings tab. */
export function ServerPage({ id, tab, sec }: { id: string; tab: ServerTab; sec?: string }) {
	const w = useCurrentWorkspace()
	const navigate = useNavigate()
	const server = useQuery(serverQuery(w.id, id))
	const [install, setInstall] = useState(false)

	if (server.isPending)
		return (
			<div className="mx-auto max-w-270 space-y-3 py-3" role="status" aria-label="Loading server">
				<Skeleton className="h-8 w-60" />
				<Skeleton className="h-16 w-full" />
				<Skeleton className="h-40 w-full" />
			</div>
		)
	if (server.isError) {
		const gone = server.error instanceof ApiError && server.error.status === 404
		return (
			<div className="mx-auto max-w-270 py-3">
				<h1 className="mb-5 text-title font-semibold tracking-tight">Server</h1>
				{gone ? (
					<Empty
						title="Server not found"
						text="It may belong to another workspace, or it was removed."
						action={
							<Button
								size="sm"
								variant="outline"
								onClick={() => navigate({ to: '/w/$ws/servers', params: { ws: w.id } })}
							>
								All servers
							</Button>
						}
					/>
				) : (
					<div className="space-y-3">
						<FormError>{server.error.message}</FormError>
						<Button size="sm" variant="outline" onClick={() => server.refetch()}>
							Try again
						</Button>
					</div>
				)}
			</div>
		)
	}

	const s = server.data
	return (
		<div className="mx-auto max-w-270 py-3">
			<ServerHead s={s} tab={tab} onInstall={() => setInstall(true)} />
			<div className="mt-7">
				{tab === 'terminal' ? (
					<Empty
						title="A terminal on this server: coming soon"
						text={`A shell on ${s.name} from the browser, as the stackstead user, with everything typed written to Activity.`}
					/>
				) : (
					<ServerSettings s={s} sec={sec} />
				)}
			</div>
			<AddServerDialog ws={w.id} open={install} onOpenChange={setInstall} name={s.name} />
		</div>
	)
}
