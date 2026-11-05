// Settings, Members (one workspace: people, roles, pending invites, leave) and
// People (instance admin: every account on the installation).
import { EllipsisIcon, UserPlusIcon } from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuSeparator, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { Label } from '@/components/ui/label'
import { RadioGroup, RadioGroupItem } from '@/components/ui/radio-group'
import { cn } from '@/lib/utils'
import { EmptyState, Hint, Panel, SimpleTable, Status, Tag } from '../../components/kit'
import { DATA } from '../../data/sample'
import type { Member } from '../../data/types'
import { useApp } from '../../state'
import { ME, useControl, useInvites, usePeople } from './store'
import { Code, Confirm, Pick, TextField } from './ui'

export const ROLES: [string, string][] = [
	['Owner', 'Everything, including removing servers and deleting the workspace.'],
	['Admin', 'Everything except removing owners, removing servers and deleting the workspace.'],
	['Developer', 'Deploy and change apps, read logs, use app terminals. No access to people, servers or integrations.'],
	['Viewer', 'See status, charts, uptime and backups. Cannot change anything, and cannot read logs or secret values.'],
]
const NEED_OWNER = 'A workspace needs at least one owner. Make someone else owner first.'
const OWNER_ONLY = 'Only owners can grant or remove the owner role.'

function InviteDialog({ open, onOpenChange }: { open: boolean; onOpenChange: (o: boolean) => void }) {
	const { ws, wsId, meta } = useApp()
	const [, setInvites] = useInvites()
	const [emails, setEmails] = useState('')
	const [role, setRole] = useState('Developer')
	const [scope, setScope] = useState('All projects')
	const iAmOwner = meta.role === 'Owner'
	const list = emails
		.split(/[\s,;]+/)
		.map((e) => e.trim())
		.filter(Boolean)
	const valid = list.length > 0 && list.every((e) => /^[^@\s]+@[^@\s]+\.[^@\s]+$/.test(e))
	return (
		<Dialog open={open} onOpenChange={onOpenChange}>
			<DialogContent className="sm:max-w-lg">
				<DialogHeader>
					<DialogTitle>Invite to {meta.name}</DialogTitle>
					<DialogDescription>They get an email with a link that works once and expires in 7 days.</DialogDescription>
				</DialogHeader>
				<div className="grid gap-4">
					<TextField id="inv-email" label="Email addresses" value={emails} onChange={setEmails} placeholder="name@example.com, another@example.com" help="Separate several with commas." />
					<div className="grid gap-2">
						<Label className="text-[13px]">Role</Label>
						<RadioGroup value={role} onValueChange={(v) => setRole(String(v))} className="gap-1.5">
							{ROLES.map(([r, d]) => {
								const disabled = r === 'Owner' && !iAmOwner
								return (
									<label
										key={r}
										className={cn('flex cursor-pointer items-start gap-2.5 rounded-md border p-2.5 text-[13px]', role === r && 'border-foreground', disabled && 'cursor-not-allowed opacity-50')}
									>
										<RadioGroupItem value={r} disabled={disabled} className="mt-0.5" />
										<span>
											<span className="font-medium">{r}</span>
											<span className="block text-[12px] text-muted-foreground">{d}</span>
										</span>
									</label>
								)
							})}
						</RadioGroup>
						<p className="text-[12px] text-muted-foreground">{OWNER_ONLY}</p>
					</div>
					{(role === 'Developer' || role === 'Viewer') && (
						<div className="grid gap-1.5">
							<Label className="text-[13px]">Can access</Label>
							<Pick label="Projects they can access" value={scope} onChange={setScope} options={['All projects', ...ws.projects.map((p) => p.name)]} className="w-full" />
						</div>
					)}
				</div>
				<DialogFooter>
					<Button variant="outline" onClick={() => onOpenChange(false)}>
						Cancel
					</Button>
					<Button
						disabled={!valid}
						onClick={() => {
							const s = role === 'Owner' || role === 'Admin' ? 'Everything' : `${scope === 'All projects' ? 'Everything' : scope}${role === 'Viewer' ? ' (read only)' : ''}`
							setInvites((v) => ({ ...v, [wsId]: [...list.map((email) => ({ email, role, scope: s, by: 'Kingsley', sent: 'Just now', expires: 'In 7 days' })), ...(v[wsId] ?? [])] }))
							onOpenChange(false)
							setEmails('')
							toast.success(`Invite sent to ${list.join(', ')} as ${role}.`)
						}}
					>
						<UserPlusIcon data-icon="inline-start" />
						Send invite{list.length > 1 ? 's' : ''}
					</Button>
				</DialogFooter>
			</DialogContent>
		</Dialog>
	)
}

export function MembersSettings() {
	const { ws, wsId, meta, update, go } = useApp()
	const [invites, setInvites] = useInvites()
	const pending = invites[wsId] ?? []
	const [inviting, setInviting] = useState(false)
	const [removing, setRemoving] = useState<Member | null>(null)
	const [revoking, setRevoking] = useState<string | null>(null)
	const [leaving, setLeaving] = useState(false)
	const owners = ws.members.filter((m) => m.role === 'Owner')
	const iAmOwner = meta.role === 'Owner'
	const onlyOwner = owners.length === 1 && owners[0].email === ME

	const setRole = (m: Member, role: string) => {
		if (role === m.role) return
		if ((role === 'Owner' || m.role === 'Owner') && !iAmOwner) return toast.error(OWNER_ONLY)
		if (m.role === 'Owner' && owners.length === 1) return toast.error(NEED_OWNER)
		update((w) => {
			const x = w.members.find((y) => y.email === m.email)
			if (x) {
				x.role = role
				if (role === 'Owner' || role === 'Admin') x.scope = 'Everything'
			}
			w.activity.unshift({ t: 'now', day: 'Today', actor: 'user', who: 'Kingsley', what: `changed ${m.name}'s role from ${m.role} to ${role}`, target: 'members' })
		})
		toast.success(`${m.name} is now ${role}.`)
	}

	return (
		<div className="space-y-5">
			<Panel
				title={`Members (${ws.members.length})`}
				hint="Members belong to this workspace only. Their role decides what they can see and do here."
				pad={false}
				actions={
					<Button size="sm" onClick={() => setInviting(true)}>
						<UserPlusIcon data-icon="inline-start" />
						Invite
					</Button>
				}
			>
				<SimpleTable
					rows={ws.members}
					cols={[
						{
							h: 'Person',
							cell: (m) => (
								<>
									<b>{m.name}</b> {m.email === ME && <Tag>You</Tag>}
									<div className="text-[12px] text-muted-foreground">{m.email}</div>
								</>
							),
						},
						{
							h: 'Role',
							cell: (m) => (
								<Pick
									label={`Role for ${m.name}`}
									value={m.role}
									onChange={(r) => setRole(m, r)}
									options={ROLES.map(([r]) => r)}
									disabled={!iAmOwner && m.role === 'Owner'}
									className="w-[118px]"
								/>
							),
						},
						{ h: 'Can access', cell: (m) => m.scope },
						{ h: 'Two-step', cell: (m) => (m.twofa ? <Status tone="ok">On</Status> : <Status tone="warn">Off</Status>) },
						{ h: 'Last active', cell: (m) => m.last },
						{
							h: <span className="sr-only">Actions</span>,
							className: 'w-10 text-right',
							cell: (m) => (
								<DropdownMenu>
									<DropdownMenuTrigger render={<Button variant="ghost" size="icon-sm" aria-label={`Actions for ${m.name}`} />}>
										<EllipsisIcon />
									</DropdownMenuTrigger>
									<DropdownMenuContent align="end" className="min-w-52">
										{!m.twofa && <DropdownMenuItem onClick={() => toast(`Asked ${m.name} to turn on two-step sign-in at next sign-in.`)}>Ask to turn on two-step</DropdownMenuItem>}
										{m.email === ME ? (
											<DropdownMenuItem variant="destructive" onClick={() => setLeaving(true)}>
												Leave workspace
											</DropdownMenuItem>
										) : (
											<DropdownMenuItem
												variant="destructive"
												onClick={() => (m.role === 'Owner' && !iAmOwner ? toast.error(OWNER_ONLY) : setRemoving(m))}
											>
												Remove from workspace
											</DropdownMenuItem>
										)}
									</DropdownMenuContent>
								</DropdownMenu>
							),
						},
					]}
				/>
			</Panel>

			<Panel title={`Pending invites${pending.length ? ` (${pending.length})` : ''}`} hint="Invite links are stored hashed, so they cannot be shown again. If someone lost theirs, revoke it and invite them again." pad={false}>
				<SimpleTable
					rows={pending}
					empty="No pending invites."
					cols={[
						{ h: 'Email', cell: (i) => <b>{i.email}</b> },
						{ h: 'Role', cell: (i) => i.role },
						{ h: 'Can access', cell: (i) => i.scope },
						{ h: 'Invited', cell: (i) => `${i.sent} by ${i.by}` },
						{ h: 'Expires', cell: (i) => i.expires },
						{
							h: <span className="sr-only">Actions</span>,
							className: 'text-right',
							cell: (i) => (
								<Button size="sm" variant="outline" onClick={() => setRevoking(i.email)}>
									Revoke
								</Button>
							),
						},
					]}
				/>
			</Panel>

			<Panel title="Roles" pad={false}>
				<SimpleTable
					rows={ROLES}
					cols={[
						{ h: 'Role', className: 'w-28', cell: (r) => <b>{r[0]}</b> },
						{ h: 'Can', className: 'whitespace-normal', cell: (r) => r[1] },
						{ h: 'Members', className: 'w-24 tabular-nums', cell: (r) => ws.members.filter((m) => m.role === r[0]).length },
					]}
				/>
				<ul className="space-y-0.5 border-t px-4 py-2.5 text-[12px] text-muted-foreground">
					<li>{OWNER_ONLY}</li>
					<li>A workspace always keeps at least one owner.</li>
				</ul>
			</Panel>

			<Panel title="Leave workspace">
				<div className="flex flex-wrap items-center justify-between gap-3">
					<p className="max-w-[60ch] text-[13px] text-muted-foreground">
						{onlyOwner ? NEED_OWNER : `You lose access to ${meta.name} straight away. An owner can invite you again.`}
					</p>
					<Button variant="destructive" size="sm" disabled={onlyOwner} onClick={() => setLeaving(true)}>
						Leave {meta.name}
					</Button>
				</div>
			</Panel>

			<InviteDialog open={inviting} onOpenChange={setInviting} />
			<Confirm
				open={!!removing}
				onOpenChange={(o) => !o && setRemoving(null)}
				title={`Remove ${removing?.name} from ${meta.name}?`}
				desc="They lose access to this workspace straight away. Their account stays on the installation, and anything they changed stays in Activity."
				action="Remove"
				onConfirm={() => {
					const m = removing
					if (!m) return
					if (m.role === 'Owner' && owners.length === 1) return void toast.error(NEED_OWNER)
					update((w) => {
						w.members = w.members.filter((x) => x.email !== m.email)
						w.activity.unshift({ t: 'now', day: 'Today', actor: 'user', who: 'Kingsley', what: `removed ${m.name} from the workspace`, target: 'members' })
					})
					toast(`${m.name} was removed from ${meta.name}.`)
				}}
			/>
			<Confirm
				open={!!revoking}
				onOpenChange={(o) => !o && setRevoking(null)}
				title={`Revoke the invite for ${revoking}?`}
				desc="The link stops working straight away. You can invite them again later."
				action="Revoke"
				onConfirm={() => {
					const e = revoking
					setInvites((v) => ({ ...v, [wsId]: (v[wsId] ?? []).filter((i) => i.email !== e) }))
					toast(`Invite for ${e} revoked.`)
				}}
			/>
			<Confirm
				open={leaving}
				onOpenChange={setLeaving}
				title={`Leave ${meta.name}?`}
				desc={onlyOwner ? NEED_OWNER : 'You lose access straight away. An owner can invite you again.'}
				action="Leave workspace"
				typed={onlyOwner ? undefined : meta.name}
				onConfirm={() => {
					if (onlyOwner) return void toast.error(NEED_OWNER)
					toast(`You left ${meta.name}.`)
					go('#/home')
				}}
			/>
		</div>
	)
}

/* ---------- People (instance admin) ---------- */

interface Account {
	name: string
	email: string
	workspaces: number
	twofa: boolean
	last: string
}

function useAccounts(): Account[] {
	const { ws, wsId } = useApp()
	const byEmail = new Map<string, Account>()
	for (const data of Object.values(DATA))
		for (const m of data.members) {
			const a = byEmail.get(m.email) ?? { name: m.name, email: m.email, workspaces: 0, twofa: m.twofa, last: m.last }
			byEmail.set(m.email, a)
		}
	for (const a of byEmail.values()) {
		a.workspaces = Object.entries(DATA).filter(([id, d]) => (id === wsId ? ws.members : d.members).some((m) => m.email === a.email)).length
		const live = ws.members.find((m) => m.email === a.email)
		if (live) a.twofa = live.twofa
	}
	return [...byEmail.values()]
}

export function PeopleSettings() {
	const accounts = useAccounts()
	const [people, setPeople] = usePeople()
	const [reset, setReset] = useState<Account | null>(null)
	const [admin, setAdmin] = useState<Account | null>(null)
	const [link, setLink] = useState<Account | null>(null)
	const [control] = useControl()
	const isAdmin = (a: Account) => people.admins.includes(a.email)
	if (!people.admins.includes(ME))
		return (
			<Panel>
				<NoPeopleAccess />
			</Panel>
		)
	return (
		<div className="space-y-5">
			<Panel
				title={`People on this installation (${accounts.length})`}
				hint="Every account on this installation. You see how many workspaces each person is in, never which ones. Only instance admins see this."
				pad={false}
			>
				<SimpleTable
					rows={accounts}
					cols={[
						{
							h: 'Person',
							cell: (a) => (
								<>
									<b>{a.name}</b> {a.email === ME && <Tag>You</Tag>}
									<div className="text-[12px] text-muted-foreground">{a.email}</div>
								</>
							),
						},
						{ h: 'Workspaces', className: 'tabular-nums', cell: (a) => a.workspaces },
						{
							h: 'Two-step',
							cell: (a) =>
								people.resetTwofa.includes(a.email) ? <Status tone="warn">Reset, set up at next sign-in</Status> : a.twofa ? <Status tone="ok">On</Status> : <Status tone="warn">Off</Status>,
						},
						{ h: 'Instance admin', cell: (a) => (isAdmin(a) ? <Tag>Instance admin</Tag> : <span className="text-muted-foreground">No</span>) },
						{ h: 'Last active', cell: (a) => a.last },
						{
							h: <span className="sr-only">Actions</span>,
							className: 'w-10 text-right',
							cell: (a) => (
								<DropdownMenu>
									<DropdownMenuTrigger render={<Button variant="ghost" size="icon-sm" aria-label={`Actions for ${a.name}`} />}>
										<EllipsisIcon />
									</DropdownMenuTrigger>
									<DropdownMenuContent align="end" className="min-w-56">
										<DropdownMenuItem onClick={() => setReset(a)}>Reset two-step sign-in</DropdownMenuItem>
										<DropdownMenuItem onClick={() => setLink(a)}>Password link</DropdownMenuItem>
										<DropdownMenuSeparator />
										<DropdownMenuItem onClick={() => (isAdmin(a) && people.admins.length === 1 ? toast.error('The installation needs at least one instance admin. Make someone else instance admin first.') : setAdmin(a))}>
											{isAdmin(a) ? 'Remove instance admin' : 'Make instance admin'}
										</DropdownMenuItem>
									</DropdownMenuContent>
								</DropdownMenu>
							),
						},
					]}
				/>
			</Panel>
			<Hint>Instance admins manage the installation: people, the control server and updates. Being an instance admin gives no access to a workspace's apps; that still needs a role in the workspace.</Hint>

			<Confirm
				open={!!reset}
				onOpenChange={(o) => !o && setReset(null)}
				title={`Reset two-step sign-in for ${reset?.name}?`}
				desc="Their authenticator app and passkeys stop working. They sign in with their password and set up two-step sign-in again. Do this only after checking it is really them."
				action="Reset two-step sign-in"
				onConfirm={() => {
					const a = reset
					if (!a) return
					setPeople((p) => ({ ...p, resetTwofa: [...p.resetTwofa, a.email] }))
					toast.success(`Two-step sign-in reset for ${a.name}.`)
				}}
			/>
			<Confirm
				open={!!admin}
				onOpenChange={(o) => !o && setAdmin(null)}
				destructive={!!admin && isAdmin(admin)}
				title={admin && isAdmin(admin) ? `Remove ${admin.name} as instance admin?` : `Make ${admin?.name} an instance admin?`}
				desc={
					admin && isAdmin(admin)
						? 'They keep their workspace roles, but can no longer manage people, the control server or updates.'
						: 'They can see every account on this installation, reset two-step sign-in, create password links and manage the control server.'
				}
				action={admin && isAdmin(admin) ? 'Remove instance admin' : 'Make instance admin'}
				onConfirm={() => {
					const a = admin
					if (!a) return
					const was = isAdmin(a)
					setPeople((p) => ({ ...p, admins: was ? p.admins.filter((e) => e !== a.email) : [...p.admins, a.email] }))
					toast.success(was ? `${a.name} is no longer an instance admin.` : `${a.name} is now an instance admin.`)
				}}
			/>
			<Dialog open={!!link} onOpenChange={(o) => !o && setLink(null)}>
				<DialogContent className="sm:max-w-lg">
					<DialogHeader>
						<DialogTitle>Password link for {link?.name}</DialogTitle>
						<DialogDescription>Send this to them yourself. It works once and expires in 1 hour. It is shown only now.</DialogDescription>
					</DialogHeader>
					{link && <Code text={`${control.address}/reset/${btoa(link.email).replace(/=/g, '').slice(0, 10)}k7Qm2`} />}
					<DialogFooter>
						<Button onClick={() => setLink(null)}>Done</Button>
					</DialogFooter>
				</DialogContent>
			</Dialog>
		</div>
	)
}

export function NoPeopleAccess() {
	return <EmptyState icon="ph-lock-simple" title="Only instance admins see People" text="Ask an instance admin to reset your two-step sign-in or send you a password link." />
}
