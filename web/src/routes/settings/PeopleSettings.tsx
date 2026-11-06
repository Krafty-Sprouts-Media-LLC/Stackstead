// Settings, Platform, People (instance admins): every account on this
// installation, with how many workspaces each is in (never which), and the
// account-level fixes: reset two-step sign-in, a password link, and instance
// admin on or off.
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { CopyIcon, EllipsisIcon } from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'
import { api } from '@/api/client'
import type { Account } from '@/api/types'
import { FormError } from '@/auth/layout'
import { meQuery, useMe } from '@/auth/session'
import { Confirm, useLast } from '@/components/confirm'
import { Hint, Panel, SimpleTable, Status, Tag } from '@/components/kit'
import { Button } from '@/components/ui/button'
import {
	Dialog,
	DialogContent,
	DialogDescription,
	DialogFooter,
	DialogHeader,
	DialogTitle,
} from '@/components/ui/dialog'
import {
	DropdownMenu,
	DropdownMenuContent,
	DropdownMenuItem,
	DropdownMenuSeparator,
	DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { Skeleton } from '@/components/ui/skeleton'
import { ago } from '@/lib/format'
import { useCurrentWorkspace } from '@/workspace'
import { copy } from '../servers/AddServerDialog'

const usersQuery = {
	queryKey: ['admin', 'users'],
	queryFn: () => api<{ users: Account[] }>('/api/v1/admin/users').then((r) => r.users),
}

/** The section. */
export function PeopleSettings() {
	const qc = useQueryClient()
	const navigate = useNavigate()
	const w = useCurrentWorkspace()
	const me = useMe()
	const users = useQuery(usersQuery)
	const [reset, setReset] = useState<Account | null>(null)
	const [admin, setAdmin] = useState<Account | null>(null)
	const [link, setLink] = useState<{ email: string; link: string; expiresAt: string } | null>(null)
	const [linkError, setLinkError] = useState('')
	const myId = me.data?.user.id
	const lastReset = useLast(reset)
	const lastAdmin = useLast(admin)
	const lastLink = useLast(link)
	const refresh = () => qc.invalidateQueries({ queryKey: usersQuery.queryKey })

	return (
		<div className="space-y-5">
			<Panel
				title={`People on this installation${users.data ? ` (${users.data.length})` : ''}`}
				hint="Every account on this installation. You see how many workspaces each person is in, never which ones. Only instance admins see this."
				pad={false}
			>
				{users.isPending ? (
					<div className="space-y-2 p-4" role="status" aria-label="Loading people">
						<Skeleton className="h-8 w-full" />
						<Skeleton className="h-8 w-full" />
					</div>
				) : users.isError ? (
					<div className="space-y-3 p-4">
						<FormError>{users.error.message}</FormError>
						<Button size="sm" variant="outline" onClick={() => users.refetch()}>
							Try again
						</Button>
					</div>
				) : (
					<div className="overflow-x-auto">
						<SimpleTable
							rows={users.data}
							rowKey={(a) => a.id}
							cols={[
								{
									id: 'person',
									h: 'Person',
									cell: (a) => (
										<span className="inline-flex items-center gap-1.5">
											<span className="font-medium">{a.email}</span>
											{a.id === myId && <Tag>You</Tag>}
										</span>
									),
								},
								{ id: 'ws', h: 'Workspaces', className: 'tabular-nums', cell: (a) => a.workspaces },
								{
									id: '2fa',
									h: 'Two-step',
									cell: (a) =>
										a.totpEnabled ? <Status tone="ok">On</Status> : <Status tone="warn">Off</Status>,
								},
								{
									id: 'admin',
									h: 'Instance admin',
									cell: (a) =>
										a.instanceAdmin ? (
											<Tag>Instance admin</Tag>
										) : (
											<span className="text-muted-foreground">No</span>
										),
								},
								{
									id: 'last',
									h: 'Last sign-in',
									cell: (a) => (
										<span className="whitespace-nowrap">{a.lastLoginAt ? ago(a.lastLoginAt) : 'Never'}</span>
									),
								},
								{
									id: 'actions',
									h: <span className="sr-only">Actions</span>,
									className: 'w-10 text-right',
									cell: (a) => (
										<DropdownMenu>
											<DropdownMenuTrigger
												render={
													<Button variant="ghost" size="icon-sm" aria-label={`Actions for ${a.email}`} />
												}
											>
												<EllipsisIcon />
											</DropdownMenuTrigger>
											<DropdownMenuContent align="end" className="min-w-56">
												{a.totpEnabled && (
													<DropdownMenuItem onClick={() => setReset(a)}>
														Reset two-step sign-in
													</DropdownMenuItem>
												)}
												<DropdownMenuItem
													onClick={async () => {
														setLinkError('')
														try {
															const r = await api<{ link: string; expiresAt: string }>(
																`/api/v1/admin/users/${a.id}/password-link`,
																{ method: 'POST' },
															)
															setLink({ email: a.email, ...r })
														} catch (err) {
															setLinkError(
																err instanceof Error ? err.message : 'Could not create a password link.',
															)
														}
													}}
												>
													Password link
												</DropdownMenuItem>
												<DropdownMenuSeparator />
												<DropdownMenuItem onClick={() => setAdmin(a)}>
													{a.instanceAdmin ? 'Remove instance admin' : 'Make instance admin'}
												</DropdownMenuItem>
											</DropdownMenuContent>
										</DropdownMenu>
									),
								},
							]}
						/>
					</div>
				)}
			</Panel>
			<FormError>{linkError}</FormError>
			<Hint>
				Instance admins manage the installation: people, workspaces and the control server. Being an instance
				admin gives no access to a workspace's apps; that still needs a role in the workspace.
			</Hint>

			<Confirm
				open={reset != null}
				onOpenChange={(o) => !o && setReset(null)}
				title={`Reset two-step sign-in for ${lastReset?.email}?`}
				desc="Their authenticator app stops working and they are signed out everywhere. They sign in with their password and can set up two-step sign-in again. Do this only after checking it is really them."
				action="Reset two-step sign-in"
				onConfirm={async () => {
					if (!reset) return
					await api(`/api/v1/admin/users/${reset.id}/reset-2fa`, { method: 'POST' })
					if (reset.id === myId) {
						// Every session of yours just ended, this one included.
						qc.clear()
						toast.success('Two-step sign-in reset. Sign in again with your password.')
						navigate({ to: '/signin' })
						return
					}
					await refresh()
					toast.success(`Two-step sign-in reset for ${reset.email}.`)
				}}
			/>
			<Confirm
				open={admin != null}
				onOpenChange={(o) => !o && setAdmin(null)}
				destructive={Boolean(lastAdmin?.instanceAdmin)}
				title={
					lastAdmin?.instanceAdmin
						? `Remove ${lastAdmin.email} as instance admin?`
						: `Make ${lastAdmin?.email} an instance admin?`
				}
				desc={
					lastAdmin?.instanceAdmin
						? 'They keep their workspace roles, but can no longer manage people, workspaces or the control server.'
						: 'They can see every account on this installation, reset two-step sign-in, create password links, create workspaces and manage the control server.'
				}
				action={lastAdmin?.instanceAdmin ? 'Remove instance admin' : 'Make instance admin'}
				onConfirm={async () => {
					if (!admin) return
					const on = !admin.instanceAdmin
					await api(`/api/v1/admin/users/${admin.id}`, { method: 'PATCH', body: { instanceAdmin: on } })
					await refresh()
					toast.success(
						on
							? `${admin.email} is now an instance admin.`
							: `${admin.email} is no longer an instance admin.`,
					)
					// Removing yourself: this section is no longer yours to see.
					if (!on && admin.id === myId) {
						await qc.invalidateQueries({ queryKey: meQuery.queryKey })
						navigate({ to: '/w/$ws/settings', params: { ws: w.id } })
					}
				}}
			/>
			<Dialog open={link != null} onOpenChange={(o) => !o && setLink(null)}>
				<DialogContent className="sm:max-w-lg">
					<DialogHeader>
						<DialogTitle>Password link for {lastLink?.email}</DialogTitle>
						<DialogDescription>
							Send this to them yourself. It works once, expires in 1 hour, and is shown only now. Setting a
							password with it signs them out everywhere.
						</DialogDescription>
					</DialogHeader>
					{link && (
						<div className="relative">
							<pre className="overflow-x-auto rounded-md bg-muted p-3 pr-20 font-mono text-[12px] break-all whitespace-pre-wrap">
								{link.link}
							</pre>
							<Button
								size="xs"
								variant="secondary"
								className="absolute top-2 right-2"
								onClick={() => copy(link.link)}
							>
								<CopyIcon data-icon="inline-start" />
								Copy
							</Button>
						</div>
					)}
					<DialogFooter>
						<Button onClick={() => setLink(null)}>Done</Button>
					</DialogFooter>
				</DialogContent>
			</Dialog>
		</div>
	)
}
