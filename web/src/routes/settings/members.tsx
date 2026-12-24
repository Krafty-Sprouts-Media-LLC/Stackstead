// The people of a workspace: who they are and the invites waiting, inviting someone, and leaving.
// The People page (ws/People.tsx) shows them.
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { CopyIcon, UserPlusIcon } from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'
import { api } from '@/api/client'
import type { Member, PendingInvite, Role } from '@/api/types'
import { FormError } from '@/auth/layout'
import { meQuery } from '@/auth/session'
import { Confirm } from '@/components/confirm'
import { copy } from '@/components/copy'
import { Section } from '@/components/section'
import { Button } from '@/components/ui/button'
import {
	Dialog,
	DialogContent,
	DialogDescription,
	DialogFooter,
	DialogHeader,
	DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { RadioGroup, RadioGroupItem } from '@/components/ui/radio-group'
import { Spinner } from '@/components/ui/spinner'
import { cn } from '@/lib/utils'
import { NEED_OWNER, OWNER_ONLY, ROLE_TEXT, ROLES } from '@/roles'
import type { MyWorkspace } from '@/workspace'

export const membersQuery = (ws: string) => ({
	queryKey: ['members', ws],
	queryFn: () => api<{ members: Member[] }>(`/api/v1/workspaces/${ws}/members`).then((r) => r.members),
})
export const invitesQuery = (ws: string) => ({
	queryKey: ['invites', ws],
	queryFn: () => api<{ invites: PendingInvite[] }>(`/api/v1/workspaces/${ws}/invites`).then((r) => r.invites),
})

/* ---------- Invite ---------- */

function sentTitle(sent: { emailed?: boolean; link?: string }[]): string {
	const made = sent.filter((x) => x.link || x.emailed)
	if (made.length > 0 && made.every((x) => x.emailed))
		return made.length === 1 ? 'Invitation sent' : 'Invitations sent'
	return sent.length === 1 ? 'Send this link' : 'Send these links'
}

export type Sent = { email: string; link?: string; error?: string; emailed?: boolean; emailError?: string }

export function InviteDialog({
	w,
	open,
	onOpenChange,
	initial,
	initialRole,
}: {
	w: MyWorkspace
	open: boolean
	onOpenChange: (o: boolean) => void
	/** Addresses already typed on the page, shown in the dialog. */
	initial?: string
	/** The role chosen on the page, which the dialog starts with. */
	initialRole?: Role
}) {
	return (
		<Dialog open={open} onOpenChange={onOpenChange}>
			<DialogContent icon="users">
				{open && (
					<Invite w={w} close={() => onOpenChange(false)} initial={initial} initialRole={initialRole} />
				)}
			</DialogContent>
		</Dialog>
	)
}

function Invite({
	w,
	close,
	initial,
	initialRole,
}: {
	w: MyWorkspace
	close: () => void
	initial?: string
	initialRole?: Role
}) {
	const qc = useQueryClient()
	const [emails, setEmails] = useState(initial ?? '')
	const [role, setRole] = useState<Role>(initialRole ?? 'developer')
	const [busy, setBusy] = useState(false)
	const [sent, setSent] = useState<Sent[] | null>(null)
	const list = emails
		.split(/[\s,;]+/)
		.map((e) => e.trim())
		.filter(Boolean)
	const valid = list.length > 0 && list.every((e) => /^[^@\s]+@[^@\s]+\.[^@\s]+$/.test(e))
	const roles = ROLES.filter((r) => w.role === 'owner' || r !== 'owner')

	if (sent) return <SentLinks sent={sent} close={close} />

	return (
		<>
			<DialogHeader>
				<DialogTitle>Invite to {w.name}</DialogTitle>
				<DialogDescription>
					Each person gets their link by email when a mail service is set up; without one, you get the link to
					pass on. It works once and expires in 7 days.
				</DialogDescription>
			</DialogHeader>
			<form
				className="grid gap-4 text-ui"
				onSubmit={async (e) => {
					e.preventDefault()
					if (!valid) return
					setBusy(true)
					const out: Sent[] = []
					for (const email of list) {
						try {
							const r = await api<{ inviteUrl?: string; emailed?: boolean; emailError?: string }>(
								`/api/v1/workspaces/${w.id}/invites`,
								{ method: 'POST', body: { email, role } },
							)
							out.push({ email, link: r.inviteUrl, emailed: r.emailed, emailError: r.emailError })
						} catch (err) {
							out.push({ email, error: err instanceof Error ? err.message : 'Could not invite.' })
						}
					}
					setBusy(false)
					await qc.invalidateQueries({ queryKey: ['invites', w.id] })
					setSent(out)
				}}
			>
				<div className="grid gap-1.5">
					<label htmlFor="inv-email" className="font-medium">
						Email addresses
					</label>
					<Input
						id="inv-email"
						autoFocus
						value={emails}
						onChange={(e) => setEmails(e.target.value)}
						placeholder="name@example.com, another@example.com"
					/>
					<p className="text-note text-ink-3">Separate several with commas.</p>
				</div>
				<div className="grid gap-2">
					<span className="font-medium" id="inv-role">
						Role
					</span>
					<RadioGroup
						value={role}
						onValueChange={(v) => setRole(v as Role)}
						aria-labelledby="inv-role"
						className="gap-1.5"
					>
						{roles.map((r) => (
							<label
								key={r}
								htmlFor={`inv-role-${r}`}
								className={cn(
									'flex cursor-pointer items-start gap-2.5 rounded-lg border border-line p-2.5',
									role === r && 'border-brand bg-brand-soft',
								)}
							>
								<RadioGroupItem id={`inv-role-${r}`} value={r} className="mt-0.5" />
								<span className="min-w-0">
									<span className="font-medium">{ROLE_TEXT[r][0]}</span>
									<span className="block text-note text-ink-3">{ROLE_TEXT[r][1]}</span>
								</span>
							</label>
						))}
					</RadioGroup>
					{w.role !== 'owner' && <p className="text-note text-ink-3">{OWNER_ONLY}</p>}
				</div>
				<DialogFooter>
					<Button type="button" variant="outline" onClick={close}>
						Cancel
					</Button>
					<Button type="submit" disabled={!valid || busy}>
						{busy ? <Spinner data-icon="inline-start" /> : <UserPlusIcon data-icon="inline-start" />}
						Create invite link{list.length > 1 ? 's' : ''}
					</Button>
				</DialogFooter>
			</form>
		</>
	)
}

/* ---------- Leave ---------- */

export function LeavePanel({ w }: { w: MyWorkspace }) {
	const qc = useQueryClient()
	const navigate = useNavigate()
	const [leaving, setLeaving] = useState(false)
	// Only owners and admins can list members; anyone else is not an owner.
	const members = useQuery({ ...membersQuery(w.id), enabled: w.role === 'owner' })
	const onlyOwner = w.role === 'owner' && (members.data?.filter((m) => m.role === 'owner').length ?? 2) < 2
	return (
		<Section title="Leave workspace">
			<div className="flex flex-wrap items-center justify-between gap-3">
				<p className="max-w-155 min-w-0 text-ink-2">
					{onlyOwner
						? NEED_OWNER
						: `You lose access to ${w.name} straight away. An owner can invite you again.`}
				</p>
				{!onlyOwner && (
					<Button variant="destructive" size="sm" onClick={() => setLeaving(true)}>
						Leave {w.name}
					</Button>
				)}
			</div>
			<Confirm
				open={leaving}
				onOpenChange={setLeaving}
				title={`Leave ${w.name}?`}
				desc="You lose access straight away. An owner can invite you again."
				action="Leave workspace"
				typed={w.name}
				onConfirm={async () => {
					await api(`/api/v1/workspaces/${w.id}/leave`, { method: 'POST' })
					await qc.invalidateQueries({ queryKey: meQuery.queryKey })
					toast.success(`You left ${w.name}.`)
					navigate({ to: '/' })
				}}
			/>
		</Section>
	)
}

/** What inviting, or sending an invitation again, did for each address: sent
 * by email (the link is then shown to no one, #11), or a link to pass on. */
export function SentLinks({ sent, close }: { sent: Sent[]; close: () => void }) {
	return (
		<>
			<DialogHeader>
				<DialogTitle>{sentTitle(sent)}</DialogTitle>
				<DialogDescription>
					{sent.every((x) => !x.link)
						? sent.some((x) => x.emailed)
							? 'Each person got their link by email. It works once, for 7 days.'
							: 'No invitation was made.'
						: sent.some((x) => x.emailed)
							? 'Send the links that were not emailed yourself. Each works once, for 7 days, and is not shown again.'
							: 'Send each person their link yourself. Each works once, for 7 days, and is not shown again.'}
				</DialogDescription>
			</DialogHeader>
			<ul className="min-w-0 space-y-3">
				{sent.map((x) => (
					<li key={x.email} className="min-w-0 text-ui">
						<p className="font-medium break-all">{x.email}</p>
						{x.emailed && <p className="text-note text-ok-ink">Sent to {x.email}</p>}
						{x.emailError && <p className="text-note text-warn-ink">{x.emailError}</p>}
						{x.link ? (
							<div className="relative mt-1">
								<pre className="overflow-x-auto rounded-lg bg-sunken p-2.5 pr-20 font-mono text-note break-all whitespace-pre-wrap ring-1 ring-line">
									{x.link}
								</pre>
								<Button
									size="xs"
									variant="secondary"
									className="absolute top-2 right-2"
									onClick={() => copy(x.link as string)}
								>
									<CopyIcon data-icon="inline-start" />
									Copy
								</Button>
							</div>
						) : (
							x.error && <FormError>{x.error}</FormError>
						)}
					</li>
				))}
			</ul>
			<DialogFooter>
				<Button onClick={close}>Done</Button>
			</DialogFooter>
		</>
	)
}
