// Settings, API tokens (Phase 2): personal tokens act as their owner with the
// owner's role; deploy tokens can only start deploys of one deploy group or
// service. Admins see everyone's tokens, others only their own. A token is
// shown once, when created or rotated; Stackstead keeps only a fingerprint.
import { PlusIcon } from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { RadioGroup, RadioGroupItem } from '@/components/ui/radio-group'
import { EmptyState, Panel, SimpleTable, Tag } from '../../components/kit'
import type { Token } from '../../data/types'
import { useApp } from '../../state'
import { DEPLOY_GROUPS, ME, type TokenInfo, type TokenKind, useTokenInfo } from './store'
import { Code, Confirm, Pick, Seg, TextField } from './ui'

const ALPHABET = 'ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789'

function randomToken(kind: TokenKind) {
	const bytes = new Uint8Array(40)
	crypto.getRandomValues(bytes)
	return `ss_${kind === 'personal' ? 'p' : 'd'}_${Array.from(bytes, (b) => ALPHABET[b % ALPHABET.length]).join('')}`
}

function fingerprintOf() {
	const bytes = new Uint8Array(4)
	crypto.getRandomValues(bytes)
	const hex = Array.from(bytes, (b) => b.toString(16).padStart(2, '0')).join('')
	return `sha256:${hex.slice(0, 4)}…${hex.slice(4)}`
}

const KINDS: [TokenKind, string, string][] = [
	['personal', 'Personal', 'For the command-line tool and coding agents such as Claude Code or Cursor.'],
	['deploy', 'Deploy', 'For CI: it can only start deploys of one deploy group or service.'],
]

/** Deploy targets: deploy groups first, then single app services. */
function useTargets(): [string, string][] {
	const { ws, wsId } = useApp()
	return [
		...(DEPLOY_GROUPS[wsId] ?? []).map((g) => [`group:${g.id}`, `${g.id} (deploy group)`] as [string, string]),
		...ws.services.filter((s) => s.kind === 'app').map((s) => [`service:${s.id}`, `${s.id} (service)`] as [string, string]),
	]
}

/** The sentence for "What it can do". */
function canDo(info: TokenInfo, ownerName: string, mine: boolean) {
	if (info.kind === 'deploy') return `Can only deploy ${info.target?.[1] ?? 'one deploy group or service'}`
	return mine ? 'Acts as you, with your role, in this workspace' : `Acts as ${ownerName}, with their role, in this workspace`
}

/** The token shown once, after creating or rotating. */
function ShowOnce({ secret, name, rotated, onClose }: { secret: string | null; name: string; rotated?: boolean; onClose: () => void }) {
	return (
		<Dialog open={!!secret} onOpenChange={(o) => !o && onClose()}>
			<DialogContent className="sm:max-w-lg">
				<DialogHeader>
					<DialogTitle>{rotated ? `New token for "${name}"` : `Token "${name}" created`}</DialogTitle>
					<DialogDescription>Copy it now: it is not shown again. Stackstead keeps only a fingerprint of it.</DialogDescription>
				</DialogHeader>
				{secret && <Code text={secret} className="break-all whitespace-pre-wrap" />}
				{rotated && <p className="text-[13px] text-muted-foreground">The old one has stopped working. Put this one wherever the old one was used.</p>}
				<DialogFooter>
					<Button onClick={onClose}>I copied it</Button>
				</DialogFooter>
			</DialogContent>
		</Dialog>
	)
}

function NewToken({ open, onOpenChange, onCreated }: { open: boolean; onOpenChange: (o: boolean) => void; onCreated: (name: string, secret: string) => void }) {
	const { ws, wsId, update } = useApp()
	const [, setInfo] = useTokenInfo()
	const targets = useTargets()
	const [kind, setKind] = useState<TokenKind>('personal')
	const [name, setName] = useState('')
	const [expiry, setExpiry] = useState('days')
	const [days, setDays] = useState('90')
	const [target, setTarget] = useState(targets[0]?.[0] ?? '')
	const taken = ws.tokens.some((t) => t.name.toLowerCase() === name.trim().toLowerCase())
	const daysOk = expiry === 'never' || (Number(days) >= 1 && Number(days) <= 3650)
	const ok = !!name.trim() && !taken && daysOk && (kind === 'personal' || !!target)
	const reset = () => {
		setKind('personal')
		setName('')
		setExpiry('days')
		setDays('90')
		setTarget(targets[0]?.[0] ?? '')
	}
	const close = () => {
		onOpenChange(false)
		reset()
	}
	const create = () => {
		const n = name.trim()
		const label = targets.find((t) => t[0] === target)?.[1] ?? target
		const scope = kind === 'personal' ? 'Personal: acts as you' : `Deploy: ${label}`
		const expires = expiry === 'never' ? 'Never' : `In ${Number(days)} day${Number(days) === 1 ? '' : 's'}`
		update((w) => {
			w.tokens.unshift({ name: n, scope, created: 'Just now', last: 'Never', expires })
			w.activity.unshift({ t: 'now', day: 'Today', actor: 'user', who: 'Kingsley', what: `created ${kind} API token "${n}"${kind === 'deploy' ? ` (can only deploy ${label})` : ''}`, target: 'tokens' })
		})
		setInfo((all) => ({
			...all,
			[wsId]: { ...(all[wsId] ?? {}), [n]: { kind, owner: ME, target: kind === 'deploy' ? [target.split(':')[1], label] : undefined, fingerprint: fingerprintOf() } },
		}))
		onCreated(n, randomToken(kind))
		close()
	}
	return (
		<Dialog open={open} onOpenChange={(o) => (o ? onOpenChange(true) : close())}>
			<DialogContent className="sm:max-w-lg">
				<DialogHeader>
					<DialogTitle>New API token</DialogTitle>
					<DialogDescription>Give each tool or pipeline its own token, so you can revoke one without touching the others.</DialogDescription>
				</DialogHeader>
				<div className="grid gap-4">
					<div className="grid gap-1.5">
						<Label className="text-[13px]">Kind</Label>
						<RadioGroup value={kind} onValueChange={(v) => setKind(v as TokenKind)} className="gap-2">
							{KINDS.map(([k, l, d]) => (
								<label key={k} className="flex cursor-pointer gap-3 rounded-lg border p-3 has-data-checked:border-foreground">
									<RadioGroupItem value={k} className="mt-0.5" />
									<span>
										<span className="block text-[13px] font-semibold">{l}</span>
										<span className="text-[12px] text-muted-foreground">{d}</span>
									</span>
								</label>
							))}
						</RadioGroup>
					</div>
					<TextField id="tok-name" label="Name" value={name} onChange={setName} placeholder={kind === 'personal' ? 'Claude Code on my laptop' : 'GitHub Actions deploy'} help={taken ? 'A token with this name already exists. Pick another name.' : undefined} />
					{kind === 'deploy' && (
						<div className="grid gap-1.5">
							<Label className="text-[13px]">What it may deploy</Label>
							{targets.length ? (
								<Pick label="What it may deploy" value={target} onChange={setTarget} options={targets} className="w-full" />
							) : (
								<p className="text-[13px] text-muted-foreground">This workspace has no apps to deploy yet.</p>
							)}
							<p className="text-[12px] text-muted-foreground">It can start deploys of this and nothing else: no logs, settings or other services.</p>
						</div>
					)}
					<div className="grid gap-1.5">
						<Label className="text-[13px]">Expires</Label>
						<div className="flex flex-wrap items-center gap-2">
							<Seg
								label="Expiry"
								value={expiry}
								onChange={setExpiry}
								options={[
									['never', 'Never'],
									['days', 'After'],
								]}
							/>
							{expiry === 'days' && (
								<span className="flex items-center gap-2 text-[13px]">
									<Input value={days} onChange={(e) => setDays(e.target.value.replace(/\D/g, '').slice(0, 4))} className="h-8 w-20 text-[13px]" aria-label="Days until it expires" inputMode="numeric" />
									days
								</span>
							)}
						</div>
						{!daysOk && <p className="text-[12px] text-destructive">Enter a number of days from 1 to 3650.</p>}
					</div>
				</div>
				<DialogFooter>
					<Button variant="outline" onClick={close}>
						Cancel
					</Button>
					<Button disabled={!ok} onClick={create}>
						Create token
					</Button>
				</DialogFooter>
			</DialogContent>
		</Dialog>
	)
}

export function ApiTokensSettings() {
	const { ws, wsId, meta, update } = useApp()
	const [infoAll, setInfo] = useTokenInfo()
	const info = infoAll[wsId] ?? {}
	const admin = meta.role === 'Owner' || meta.role === 'Admin'
	const [whose, setWhose] = useState('all')
	const [adding, setAdding] = useState(false)
	const [revoking, setRevoking] = useState<Token | null>(null)
	const [rotating, setRotating] = useState<Token | null>(null)
	const [shown, setShown] = useState<{ name: string; secret: string; rotated?: boolean } | null>(null)

	const detail = (t: Token): TokenInfo => info[t.name] ?? { kind: t.scope.startsWith('Deploy') ? 'deploy' : 'personal', owner: ME, fingerprint: 'sha256:0000…0000', target: t.scope.startsWith('Deploy') ? ['', t.scope.replace(/^Deploy:\s*/, '')] : undefined }
	const nameOf = (email: string) => ws.members.find((m) => m.email === email)?.name ?? email
	const mineOnly = !admin || whose === 'mine'
	const rows = ws.tokens.filter((t) => !mineOnly || detail(t).owner === ME)
	const others = ws.tokens.length - ws.tokens.filter((t) => detail(t).owner === ME).length

	return (
		<>
			<Panel
				title="API tokens"
				hint={
					admin
						? 'You see everyone\'s tokens in this workspace because you are an owner or admin. Developers and viewers see only their own.'
						: 'You see only your own tokens. Owners and admins see everyone\'s.'
				}
				pad={false}
				actions={
					<Button size="sm" variant="outline" onClick={() => setAdding(true)}>
						<PlusIcon data-icon="inline-start" />
						New token
					</Button>
				}
			>
				{admin && ws.tokens.length > 0 && (
					<div className="flex flex-wrap items-center gap-2 border-b px-4 py-2.5 text-[13px]">
						<Seg
							label="Whose tokens"
							value={whose}
							onChange={setWhose}
							options={[
								['all', `Everyone's (${ws.tokens.length})`],
								['mine', `Mine (${ws.tokens.length - others})`],
							]}
						/>
					</div>
				)}
				{rows.length ? (
					<SimpleTable
						rows={rows}
						cols={[
							{
								h: 'Name',
								cell: (t) => (
									<span>
										<b>{t.name}</b>
										<span className="block font-mono text-[11px] text-muted-foreground">{detail(t).fingerprint}</span>
									</span>
								),
							},
							{ h: 'Kind', cell: (t) => <Tag>{detail(t).kind === 'personal' ? 'Personal' : 'Deploy'}</Tag> },
							...(admin ? [{ h: 'Owner', cell: (t: Token) => (detail(t).owner === ME ? 'You' : nameOf(detail(t).owner)) }] : []),
							{
								h: 'What it can do',
								cell: (t) => {
									const d = detail(t)
									return (
										<span className="block min-w-48">
											{canDo(d, nameOf(d.owner), d.owner === ME)}
											{t.scope.startsWith('MCP') && <span className="block text-[12px] text-muted-foreground">Used by an MCP client ({t.scope.replace(/^MCP:\s*/, '')})</span>}
										</span>
									)
								},
							},
							{ h: 'Created', cell: (t) => t.created },
							{ h: 'Last used', cell: (t) => t.last },
							{ h: 'Expires', cell: (t) => t.expires },
							{
								h: <span className="sr-only">Actions</span>,
								className: 'text-right whitespace-nowrap',
								cell: (t) => {
									const own = detail(t).owner === ME
									return (
										<>
											<Button
												size="sm"
												variant="ghost"
												disabled={!own}
												title={own ? undefined : `Only ${nameOf(detail(t).owner)} can rotate this token.`}
												onClick={() => setRotating(t)}
											>
												Rotate
											</Button>
											<Button size="sm" variant="ghost" onClick={() => setRevoking(t)}>
												Revoke
											</Button>
										</>
									)
								},
							},
						]}
					/>
				) : (
					<EmptyState
						icon="ph-lock-simple"
						title={ws.tokens.length ? 'You have no tokens of your own' : 'No tokens yet'}
						text={
							ws.tokens.length
								? `${others} token${others === 1 ? ' belongs' : 's belong'} to other people in this workspace. Create a personal token for the command-line tool or a coding agent, or a deploy token for CI.`
								: 'Create a personal token for the command-line tool or a coding agent such as Claude Code or Cursor, or a deploy token for CI.'
						}
						action={
							<Button size="sm" onClick={() => setAdding(true)}>
								New token
							</Button>
						}
					/>
				)}
				<p className="border-t px-4 py-2.5 text-[12px] text-muted-foreground">
					Tokens cannot create tokens, sign in to the dashboard, or change two-step sign-in. Only a token's owner can rotate it; owners and admins can revoke any token. Personal tokens start with ss_p_ and deploy tokens with ss_d_, so a leaked one is easy to recognise.
				</p>
			</Panel>

			<NewToken open={adding} onOpenChange={setAdding} onCreated={(name, secret) => setShown({ name, secret })} />
			<ShowOnce secret={shown?.secret ?? null} name={shown?.name ?? ''} rotated={shown?.rotated} onClose={() => setShown(null)} />

			<Confirm
				open={!!revoking}
				onOpenChange={(o) => !o && setRevoking(null)}
				title={`Revoke "${revoking?.name}"?`}
				desc="Anything using it stops working now: deploys from CI, the command-line tool or a coding agent. This cannot be undone; create a new token instead."
				action="Revoke token"
				onConfirm={() => {
					const n = revoking?.name ?? ''
					update((w) => {
						w.tokens = w.tokens.filter((t) => t.name !== n)
						w.activity.unshift({ t: 'now', day: 'Today', actor: 'user', who: 'Kingsley', what: `revoked API token "${n}"`, target: 'tokens' })
					})
					setInfo((all) => {
						const mine = { ...(all[wsId] ?? {}) }
						delete mine[n]
						return { ...all, [wsId]: mine }
					})
					toast(`Revoked "${n}". Anything using it has stopped working.`)
				}}
			/>
			<Confirm
				open={!!rotating}
				onOpenChange={(o) => !o && setRotating(null)}
				title={`Rotate "${rotating?.name}"?`}
				desc="You get a new token with the same name and access. The old one stops working at once."
				action="Rotate token"
				onConfirm={() => {
					const t = rotating
					if (!t) return
					const d = detail(t)
					update((w) => {
						const row = w.tokens.find((x) => x.name === t.name)
						if (row) {
							row.created = 'Just now (rotated)'
							row.last = 'Never'
						}
						w.activity.unshift({ t: 'now', day: 'Today', actor: 'user', who: 'Kingsley', what: `rotated API token "${t.name}"`, target: 'tokens' })
					})
					setInfo((all) => ({ ...all, [wsId]: { ...(all[wsId] ?? {}), [t.name]: { ...d, fingerprint: fingerprintOf() } } }))
					setShown({ name: t.name, secret: randomToken(d.kind), rotated: true })
				}}
			/>
		</>
	)
}
