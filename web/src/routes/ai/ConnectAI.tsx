// "<client> wants to connect" (redesign/3-2-0-ai consent32): the page an AI client sends a person to
// so they sign it in with the browser (#334). They choose the workspace, what it may do and what it
// sees; Connect goes back to the client with a code, and Cancel goes back with a refusal nobody but
// the client reads. Outside the menu's frame: it belongs to no page.
import { useMutation, useQuery } from '@tanstack/react-query'
import { useId, useState } from 'react'
import { type Access, allowConnect, type ConnectAsk, connectQuery } from '@/api/ai'
import type { Me } from '@/api/types'
import { AuthLayout, AuthText, FormError } from '@/auth/layout'
import { Button } from '@/components/ui/button'
import { AccessFields, accessOk, NEW_ACCESS } from '@/routes/ai/access'
import { atLeast, defaultWorkspace } from '@/workspace'

/** The client's own query, out of the word it travels in: q and then base64url. */
export function searchOf(word: string): string {
	try {
		return `?${atob(word.slice(1).replaceAll('-', '+').replaceAll('_', '/'))}`
	} catch {
		return '?'
	}
}

/** What the client put in the address. */
export function askOf(search: string): ConnectAsk {
	const q = new URLSearchParams(search)
	const g = (k: string) => q.get(k) ?? ''
	return {
		clientId: g('client_id'),
		redirectUri: g('redirect_uri'),
		responseType: g('response_type'),
		challenge: g('code_challenge'),
		method: g('code_challenge_method'),
		state: g('state'),
		resource: g('resource'),
	}
}

export function ConnectAI({
	me,
	ask,
	leave = (to) => window.location.assign(to),
}: {
	me: Me
	/** The client's request (searchOf). */
	ask: string
	/** Goes back to the client; a test looks at it instead. */
	leave?: (to: string) => void
}) {
	const id = useId()
	const search = searchOf(ask)
	const q = useQuery(connectQuery(search))
	const [ws, setWs] = useState(() => defaultWorkspace(me)?.id ?? '')
	const [access, setAccess] = useState<Access>(NEW_ACCESS)
	const w = me.workspaces.find((x) => x.id === ws)
	const canAsk = !!w && atLeast(w.role, 'developer')
	const allow = useMutation({
		mutationFn: () => allowConnect(ws, askOf(search), { ...access, mayAsk: canAsk && access.mayAsk }),
		onSuccess: (r) => leave(r.to),
	})
	if (q.isPending)
		return (
			<AuthLayout icon="link" title="One moment">
				<AuthText>Looking at who asks…</AuthText>
			</AuthLayout>
		)
	if (q.isError)
		return (
			<AuthLayout icon="link" title="This cannot be connected">
				<AuthText>{q.error.message}</AuthText>
			</AuthLayout>
		)
	// Whether AI clients are on is told by the workspace's own id.
	const on = w && q.data.on[w.uuid ?? w.id] !== false
	return (
		<AuthLayout icon="link" title={`${q.data.client} wants to connect`}>
			<form
				aria-label={`Connect ${q.data.client}`}
				className="grid gap-4"
				onSubmit={(e) => {
					e.preventDefault()
					if (accessOk(access) && on) allow.mutate()
				}}
			>
				<AuthText>
					Signed in as {me.user.email}. It never gets more than you have, and never sees a secret value. You
					go back to {q.data.returnsTo}.
				</AuthText>
				{me.workspaces.length > 1 && (
					<label htmlFor={`${id}-ws`} className="grid gap-1.5 text-ui font-medium">
						Workspace
						<select
							id={`${id}-ws`}
							value={ws}
							onChange={(e) => {
								setWs(e.target.value)
								setAccess(NEW_ACCESS)
							}}
							className="h-9 rounded-lg border border-line-strong bg-surface px-2 font-normal"
						>
							{me.workspaces.map((x) => (
								<option key={x.id} value={x.id}>
									{x.name}
								</option>
							))}
						</select>
					</label>
				)}
				{!w ? (
					<AuthText>You are in no workspace yet.</AuthText>
				) : !on ? (
					<AuthText>
						AI clients are off in {w.name}. An owner or admin turns them on under AI, Connect.
					</AuthText>
				) : (
					<AccessFields key={ws} ws={ws} value={access} onChange={setAccess} canAsk={canAsk} />
				)}
				<FormError>{allow.error?.message}</FormError>
				<div className="flex flex-wrap gap-2">
					<Button type="submit" disabled={!on || !accessOk(access) || allow.isPending}>
						{allow.isPending ? 'Connecting…' : 'Connect'}
					</Button>
					<Button type="button" variant="ghost" onClick={() => leave('/')}>
						Cancel
					</Button>
				</div>
			</form>
		</AuthLayout>
	)
}
