// A database's users (Phase 9 database tools, task 9; compare-phase9-database-v1.html,
// pieces 1 and 3): each linked part signs in as its own user, made by Stackstead
// with the owner role's rights. The part panel says in one line whether the part
// signed in; Settings lists every linked part's user, and admins and owners change
// its password. The change runs in the background (the list is asked again every
// two seconds while it does), and a change that cannot sign in puts the part
// back on its first user, which the words say. No password is ever shown.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { type ReactNode, useEffect, useState } from 'react'
import { toast } from 'sonner'
import { api } from '@/api/client'
import { FormError } from '@/auth/layout'
import { Empty } from '@/components/empty'
import { Section } from '@/components/section'
import { Table } from '@/components/table'
import { Button } from '@/components/ui/button'
import { ago } from '@/lib/format'
import type { Tone } from '@/lib/tone'
import type { DatabaseCtx } from '@/routes/apps/part/database/Connect'
import { type LinkedUser, usersQuery } from '@/routes/apps/part/database/queries'
import { ToneWord } from '@/routes/apps/part/tone'
import type { Line } from '@/routes/settings/engine'
import { atLeast } from '@/workspace'

/** What a linked part's user says now, in the words the panel and Settings share. */
export function userState(u: LinkedUser, now = Date.now()): { tone: Tone; text: string } {
	if (u.ownAddress) return { tone: 'idle', text: 'Uses an address it set itself' }
	if (u.changing) return { tone: 'run', text: 'Changing its password…' }
	const user = u.user
	if (!user?.madeAt) return { tone: 'idle', text: 'Not made yet' }
	if (user.proofError)
		return {
			tone: 'err',
			text: `Could not sign in as ${user.name}: ${user.proofError}. The app may not reach its data.`,
		}
	if (!user.provedAt) return { tone: 'idle', text: 'Waiting for its first sign-in check' }
	return { tone: 'ok', text: `signed in ${ago(user.provedAt, now)}` }
}

/** The panel's line for each linked part: its own user, and whether it signed in. */
export function UserLines({ ws, id }: { ws: string; id: string }) {
	const q = useQuery({ ...usersQuery(ws, id), enabled: !!ws })
	const rows = (q.data ?? []).filter((u) => u.ownAddress || u.user)
	if (rows.length === 0) return null
	return (
		<div className="mt-3 space-y-1 text-note">
			{rows.map((u) => {
				const st = userState(u)
				if (u.ownAddress)
					return (
						<p key={u.serviceId} className="text-ink-3">
							{u.partName} uses an address it set itself
						</p>
					)
				return (
					<p key={u.serviceId} className="text-ink-3">
						{u.partName} signs in as <span className="font-mono text-ink">{u.user?.name}</span>, its own user
						· <ToneWord tone={st.tone}>{st.text}</ToneWord>
					</p>
				)
			})}
		</div>
	)
}

/** Watching one change: the name before it, and whether the list has shown it under way yet. */
type Watch = { before: string; seen: boolean }

/** Settings' Users section: each linked part's user, and Change password for admins and owners. */
export function DatabaseUsers({ c, draw }: { c: DatabaseCtx; draw?: (l: Line) => ReactNode }) {
	const qc = useQueryClient()
	const q = useQuery(usersQuery(c.w.id, c.s.id))
	const [watch, setWatch] = useState<Record<string, Watch>>({})
	const [failed, setFailed] = useState<string | null>(null)
	const admin = atLeast(c.w.role, 'admin')
	const key = ['database-users', c.w.id, c.s.id]

	const change = useMutation({
		mutationFn: (u: LinkedUser) =>
			api(`/api/v1/workspaces/${c.w.id}/databases/${c.s.id}/users/${u.serviceId}/password`, {
				method: 'POST',
			}),
		onMutate: (u) => {
			setFailed(null)
			setWatch((w) => ({ ...w, [u.serviceId]: { before: u.user?.name ?? '', seen: false } }))
		},
		onSuccess: () => qc.invalidateQueries({ queryKey: key }),
		onError: (e: Error, u) => {
			setWatch((w) => without(w, u.serviceId))
			toast.error(e.message)
		},
	})

	// Try again: put the part's own user back and sign in with it now. It
	// answers when the try is over, with the reason when it failed (#909).
	const retry = useMutation({
		mutationFn: (u: LinkedUser) =>
			api<{ ok: boolean; error?: string }>(
				`/api/v1/workspaces/${c.w.id}/databases/${c.s.id}/users/${u.serviceId}/retry`,
				{ method: 'POST' },
			),
		onMutate: () => setFailed(null),
		onSuccess: (r, u) => {
			qc.invalidateQueries({ queryKey: key })
			if (r.ok) toast.success(`${u.partName} signed in as ${u.user?.name ?? 'its own user'}.`)
			else setFailed(`${u.partName} still cannot sign in. ${r.error ?? ''}`.trim())
		},
		onError: (e: Error) => setFailed(e.message),
	})

	// Each time the list is read, see whether a watched change has finished: a new
	// name means it went through; the same name means it was put back.
	useEffect(() => {
		if (!q.data) return
		const open = Object.entries(watch)
		if (open.length === 0) return
		let next = watch
		for (const [serviceId, w] of open) {
			const u = q.data.find((x) => x.serviceId === serviceId)
			if (!u) continue
			if (u.changing) {
				if (!w.seen) next = { ...next, [serviceId]: { ...w, seen: true } }
				continue
			}
			if (!w.seen) continue
			next = without(next, serviceId)
			if (u.user?.name && u.user.name !== w.before)
				toast.success(`${u.partName} now signs in as ${u.user.name}.`)
			else
				setFailed(
					`The password change did not go through. ${w.before || 'The first user'} is still the user for ${u.partName}, so nothing is lost. The reason is in Activity.`,
				)
		}
		if (next !== watch) setWatch(next)
	}, [q.data, watch])

	// The buttons for one part's user: Try again when its sign-in failed, and Change password.
	const actions = (u: LinkedUser) =>
		admin && (
			<span className="inline-flex gap-2">
				{!u.ownAddress && (!u.user?.madeAt || u.user.proofError) && (
					<Button
						size="sm"
						variant="outline"
						disabled={u.changing || retry.isPending}
						onClick={() => retry.mutate(u)}
					>
						Try again
					</Button>
				)}
				<Button
					size="sm"
					variant="outline"
					disabled={!u.user || u.ownAddress || u.changing || change.isPending}
					onClick={() => change.mutate(u)}
				>
					Change password
				</Button>
			</span>
		)

	// #837: Who reaches it draws each linked part's user as one line (the v7 drawing reach837.js).
	if (draw && q.data) {
		if (q.data.length === 0) return null
		return (
			<>
				<FormError>{failed}</FormError>
				{q.data.map((u) => {
					const st = userState(u)
					return draw({
						k: `user-${u.serviceId}`,
						label: u.user?.name ?? `${u.partName}'s user`,
						mono: !!u.user,
						type: 'custom',
						readonly: admin ? undefined : 'Only owners and admins change a password.',
						tip: `Only ${u.partName} uses this user. Change password makes a second user with a new password, moves ${u.partName} to it and deploys it again; if it cannot sign in, it goes back to the first user. Another part's user is never touched.`,
						hint: <ToneWord tone={st.tone}>{st.text.charAt(0).toUpperCase() + st.text.slice(1)}</ToneWord>,
						render: () => actions(u),
					})
				})}
			</>
		)
	}

	let body: ReactNode
	if (q.isPending)
		body = (
			<p role="status" className="text-ink-2">
				Looking at the parts' users…
			</p>
		)
	else if (q.isError)
		body = (
			<div className="space-y-3">
				<FormError>{q.error.message}</FormError>
				<Button size="sm" variant="outline" onClick={() => q.refetch()}>
					Try again
				</Button>
			</div>
		)
	else if (q.data.length === 0)
		body = (
			<Empty
				title="No parts linked"
				text={`Link a part and it gets its own user in ${c.s.name}, signed in with its address at its next deploy.`}
			/>
		)
	else
		body = (
			<div className="overflow-x-auto">
				<Table
					label="Each part's user"
					rows={q.data}
					rowKey={(u) => u.serviceId}
					empty=""
					cols={[
						{ id: 'part', h: 'Part', cell: (u) => <span className="font-medium">{u.partName}</span> },
						{
							id: 'user',
							h: 'User',
							cell: (u) => (u.user ? <span className="font-mono text-note">{u.user.name}</span> : '—'),
						},
						{
							id: 'state',
							h: 'Sign-in',
							cell: (u) => {
								const st = userState(u)
								return <ToneWord tone={st.tone}>{st.text}</ToneWord>
							},
						},
						{
							id: 'actions',
							h: <span className="sr-only">Actions</span>,
							className: 'text-right',
							cell: actions,
						},
					]}
				/>
				<p className="mt-2 text-note text-ink-3">
					Change password makes a second user with a new password, moves the part to it and deploys the part
					again with its variables read again. The app keeps answering. If it cannot sign in, it goes back to
					its first user, and the second is removed.
				</p>
			</div>
		)

	return (
		<Section
			title="Users"
			hint="Each linked part signs in as its own user, so one part's password can change without the others."
		>
			<FormError>{failed}</FormError>
			{body}
		</Section>
	)
}

/** The same map without one key. */
function without(w: Record<string, Watch>, key: string): Record<string, Watch> {
	const { [key]: _, ...rest } = w
	return rest
}
