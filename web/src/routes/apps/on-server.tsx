// What one copy of an app has on its server (#2493; the drawing redesign/ids), in words, each with the
// name the server uses: its running copies, its files and data with their sizes, and its network. Opened
// from Settings, About this app, and from a search for one of these names, which is then marked.
import { queryOptions, useQuery } from '@tanstack/react-query'
import { useNavigate, useRouterState } from '@tanstack/react-router'
import { type ReactNode, useEffect, useRef, useState } from 'react'
import { api } from '@/api/client'
import { FormError } from '@/auth/layout'
import { CodeCopy } from '@/components/code-copy'
import { SidePanel } from '@/components/side-panel'
import { Button } from '@/components/ui/button'
import { gb } from '@/lib/format'
import { cn } from '@/lib/utils'
import { diskQuery } from '@/routes/servers/queries'

/** GET .../environments/{id}/on-server. */
export interface OnServer {
	/** The copy's own ID: its volumes and its network carry it. */
	id: string
	parts: { id: string; name: string; code: string }[]
	copies: { part: string; name: string; state: string }[]
	/** False while the server is not connected: what runs is not known. */
	copiesKnown: boolean
	volumes: { what: string; part: string; name: string }[]
	network: string
}

export const onServerQuery = (ws: string, env: string) =>
	queryOptions({
		queryKey: ['on-server', ws, env],
		queryFn: () => api<OnServer>(`/api/v1/workspaces/${ws}/environments/${env}/on-server`),
	})

const HEAD =
	'mt-5 mb-1 flex items-baseline justify-between text-sec leading-start font-panel tracking-say first:mt-0'

function Row({ what, name, right, hit }: { what: string; name: string; right?: ReactNode; hit?: boolean }) {
	const row = useRef<HTMLLIElement>(null)
	useEffect(() => {
		if (hit) row.current?.scrollIntoView?.({ block: 'center' })
	}, [hit])
	return (
		<li
			ref={row}
			data-match="has"
			aria-current={hit || undefined}
			className={cn(
				'flex justify-between gap-3.5 border-t border-line py-2.25 text-more',
				hit && '-mx-2 rounded-8 border-transparent bg-brand-soft px-2',
			)}
		>
			<div className="min-w-0">
				<b className="block font-medium wrap-anywhere">{what}</b>
				<CodeCopy text={name} quiet />
			</div>
			{right && <span className="shrink-0 text-ink-2 tabular-nums">{right}</span>}
		</li>
	)
}

/** The panel; `shows` is the name a search was for. */
export function OnServerPanel({
	ws,
	app,
	slug,
	env,
	server,
	shows,
	onClose,
}: {
	ws: string
	app: string
	slug: string
	env: { id: string; serverId: string }
	server: string
	shows?: string
	onClose: () => void
}) {
	const q = useQuery(onServerQuery(ws, env.id))
	// The sizes are the disk page's: the server measures them, which can take a while.
	const disk = useQuery({ ...diskQuery(ws, env.serverId), enabled: !!env.serverId })
	const sizes = new Map(
		(disk.data?.at ? (disk.data.apps ?? []) : []).flatMap((a) =>
			a.items.map((x) => [x.name ?? '', x.bytes] as const),
		),
	)
	const d = q.data
	const total = d?.volumes.reduce((n, v) => n + (sizes.get(v.name) ?? 0), 0) ?? 0
	return (
		<SidePanel
			open
			onOpenChange={(o) => !o && onClose()}
			icon="server"
			context={d ? `ID ${d.id}` : undefined}
			title={`What ${app} has on ${server}`}
		>
			{q.isError ? (
				<FormError>{q.error.message}</FormError>
			) : !d ? (
				<p role="status" className="text-ink-2">
					Looking…
				</p>
			) : (
				<>
					<h3 data-match="has-head" className={HEAD}>
						Running copies
					</h3>
					<ul className="m-0 list-none p-0">
						{d.copies.map((c) => (
							<Row
								key={c.name}
								what={c.part}
								name={c.name}
								right={c.state === 'running' ? undefined : c.state}
								hit={c.name === shows}
							/>
						))}
						{d.copies.length === 0 && (
							<li className="border-t border-line py-2.25 text-more text-ink-2">
								{d.copiesKnown ? 'Nothing is running.' : `${server} is not connected, so this is not known.`}
							</li>
						)}
					</ul>
					<h3 data-match="has-head" className={HEAD}>
						Files and data
						{total > 0 && <small className="font-normal text-ink-3 tabular-nums">{gb(total)}</small>}
					</h3>
					<ul className="m-0 list-none p-0">
						{d.volumes.map((v) => (
							<Row
								key={v.name}
								what={`${v.part}, ${v.what}`}
								name={v.name}
								right={
									sizes.has(v.name)
										? gb(sizes.get(v.name) ?? 0)
										: disk.isPending || disk.data?.measuring
											? 'Measuring…'
											: undefined
								}
								hit={v.name === shows}
							/>
						))}
						{d.volumes.length === 0 && (
							<li className="border-t border-line py-2.25 text-more text-ink-2">
								It keeps nothing on the server.
							</li>
						)}
					</ul>
					<h3 data-match="has-head" className={HEAD}>
						Network
					</h3>
					<ul className="m-0 list-none p-0">
						<Row what="Joins its parts, closed to everyone else" name={d.network} hit={d.network === shows} />
					</ul>
					<div data-match="has-how" className="mt-5.5 rounded-10 bg-bg px-4 py-3.5 text-more">
						<b className="font-name">In the server’s terminal</b>
						<p className="mt-0.75 mb-1.75 text-ink-2">
							What it runs carries its name from its next deploy on, so you can list it by name.
						</p>
						<CodeCopy text={`docker ps --filter label=stackstead.app=${slug}`} />
					</div>
				</>
			)}
		</SidePanel>
	)
}

/** See it all, on Settings; open at once when the address names one of them (?onserver=). */
export function OnServerButton(props: {
	ws: string
	app: string
	slug: string
	env: { id: string; serverId: string }
	server: string
}) {
	const navigate = useNavigate()
	const shows = useRouterState({ select: (s) => (s.location.search as { onserver?: string }).onserver })
	const [open, setOpen] = useState(false)
	const close = () => {
		setOpen(false)
		if (shows)
			navigate({
				to: '.',
				search: ((s: Record<string, unknown>) => ({ ...s, onserver: undefined })) as never,
				replace: true,
				resetScroll: false,
			})
	}
	return (
		<>
			<Button size="sm" variant="outline" onClick={() => setOpen(true)}>
				See it all
			</Button>
			{(open || shows) && <OnServerPanel {...props} shows={shows} onClose={close} />}
		</>
	)
}
