// One server's Logs, Terminal and Settings tabs (v6; Logs is the helper's own
// log, #880): the same head and tabs as its
// Overview (head.tsx), then the tab: the terminal (owners only: a shell on
// the server itself, as the stackstead user), or its Settings on the
// settings engine (ServerSettings.tsx).
import { useQuery } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { ServerIcon } from 'lucide-react'
import { useRef } from 'react'
import { ApiError } from '@/api/client'
import { FormError } from '@/auth/layout'
import { Empty } from '@/components/empty'
import { TerminalLayout } from '@/components/terminal/layout'
import { TerminalBox } from '@/components/terminal/Terminal'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { ServerHead, type ServerTab } from '@/routes/servers/head'
import { OwnLogs } from '@/routes/servers/OwnLogs'
import { serverQuery } from '@/routes/servers/queries'
import { ServerSettings } from '@/routes/servers/ServerSettings'
import { atLeast, useCurrentWorkspace } from '@/workspace'

export type { ServerTab }

/** The page for server id, on its Builds or Settings tab. */
export function ServerPage({ id, tab, sec }: { id: string; tab: ServerTab; sec?: string }) {
	const w = useCurrentWorkspace()
	const navigate = useNavigate()
	const server = useQuery(serverQuery(w.id, id))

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
								onClick={() => navigate({ to: '/$ws/servers', params: { ws: w.id } })}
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
		<div>
			<ServerHead
				s={s}
				tab={tab}
				onInstall={() => navigate({ href: `/${w.id}/new/server?name=${encodeURIComponent(s.name)}` })}
			/>
			<div>
				{tab === 'logs' ? (
					<OwnLogs of={{ kind: 'helper', ws: w.id, server: s.id }} who="helper" file={s.name} />
				) : tab === 'terminal' ? (
					<ServerTerminal ws={w.id} id={s.id} name={s.name} />
				) : (
					<ServerSettings s={s} sec={sec} />
				)}
			</div>
		</div>
	)
}

const TRIES = [
	{ command: 'docker ps', what: 'What runs here' },
	{ command: 'df -h', what: 'Disk' },
	{ command: 'free -m', what: 'Memory' },
	{ command: 'uptime', what: 'Load and uptime' },
]

/** The server's own terminal, owners only, under one plain warning. */
function ServerTerminal({ ws, id, name }: { ws: string; id: string; name: string }) {
	const w = useCurrentWorkspace()
	const type = useRef<((text: string) => void) | null>(null)
	if (!atLeast(w.role, 'owner'))
		return (
			<Empty
				title="Owners only"
				text={`Only owners can open a terminal on a server. Your role is ${w.role}.`}
			/>
		)
	return (
		<TerminalLayout
			warning="This is the server itself, under every app on it. What you do here goes around Stackstead, and nothing undoes it. Owners only."
			tries={TRIES}
			onTry={(c) => type.current?.(c)}
			note="Everything typed here is written to Activity. Terminals can be switched off in this server’s Settings, Security."
		>
			<TerminalBox
				ws={ws}
				query={new URLSearchParams({ server: id }).toString()}
				intro={(o) => `A shell on ${name} as the ${o.as ?? 'stackstead-term'} user. Type help.`}
				label={`Terminal on ${name}`}
				typeRef={type}
				who={
					<span className="inline-flex items-center gap-2 text-term-who">
						<ServerIcon aria-hidden="true" className="size-3.75" />
						<b className="font-semibold">{name}</b>
					</span>
				}
			/>
		</TerminalLayout>
	)
}
