// Settings, API tokens (v6): personal tokens (the command-line tool and coding
// agents) and deploy tokens (CI, one deploy group or service). A token's
// value is shown once, after creating or rotating it; Stackstead keeps only
// a hash. Owners and admins see everyone's tokens and may revoke them; only
// a token's owner can rotate it (token.rotate). A deploy token's owner makes
// its webhook secret here (token.webhook_secret, #111), and a token still
// sent in a webhook address, the old form, says so with the steps to switch.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { CopyIcon, KeyRoundIcon } from 'lucide-react'
import { type ReactNode, useId, useRef, useState } from 'react'
import { toast } from 'sonner'
import { type Project, projectsQuery } from '@/api/apps'
import { api } from '@/api/client'
import { FormError } from '@/auth/layout'
import { useMe } from '@/auth/session'
import { Confirm, useLast } from '@/components/confirm'
import { copy } from '@/components/copy'
import { Glyph, type GlyphName } from '@/components/glyph'
import { PanelList, PanelListItem } from '@/components/panel-list'
import { Section } from '@/components/section'
import { Seg } from '@/components/seg'
import { SidePanel } from '@/components/side-panel'
import { StateWord } from '@/components/state'
import { Tag } from '@/components/tag'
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
import { Skeleton } from '@/components/ui/skeleton'
import { Spinner } from '@/components/ui/spinner'
import { ago, when, whenExact } from '@/lib/format'
import { cn } from '@/lib/utils'
import { DeployTarget } from '@/routes/settings/deploy-target'
import { type ApiToken, type NewToken, tokensQuery } from '@/routes/settings/queries'
import { atLeast, useCurrentWorkspace } from '@/workspace'

const MAX_DAYS = 3650

/** The short name of a deploy target, for "Can only deploy ...". */
function targetName(projects: Project[] | undefined, id: string | null): string {
	for (const p of projects ?? [])
		for (const e of p.environments) {
			const s = e.services.find((x) => x.id === id)
			if (s) return s.name
			const g = e.groups?.find((x) => x.id === id)
			if (g) return `the deploy group ${g.name}`
		}
	return 'one deploy group or service'
}

/** Whether a deploy token's target is a production part or group of an app that builds on GitHub (#1800): its workflow deploys it, not a token. */
function buildsOnGitHub(projects: Project[] | undefined, id: string | null): boolean {
	return (projects ?? []).some(
		(p) =>
			p.buildWhere === 'github' &&
			p.environments.some(
				(e) =>
					e.production && (e.services.some((x) => x.id === id) || (e.groups ?? []).some((g) => g.id === id)),
			),
	)
}

/** API tokens settings. */
export function TokensSettings() {
	const w = useCurrentWorkspace()
	const me = useMe()
	const qc = useQueryClient()
	// MCP keys are listed under AI clients.
	const tokens = useQuery({ ...tokensQuery(w.id), select: (l) => l.filter((t) => t.scope !== 'mcp') })
	const projects = useQuery(projectsQuery(w.id))
	const [creating, setCreating] = useState(false)
	const [shown, setShown] = useState<{ name: string; token: string; rotated: boolean } | null>(null)
	const [revoking, setRevoking] = useState<ApiToken | null>(null)
	const [rotating, setRotating] = useState<ApiToken | null>(null)
	const [signing, setSigning] = useState<ApiToken | null>(null)
	const [secret, setSecret] = useState<{ token: ApiToken; secret: string } | null>(null)
	const lastRevoking = useLast(revoking)
	const lastRotating = useLast(rotating)
	const lastSigning = useLast(signing)
	const admin = atLeast(w.role, 'admin')
	const myId = me.data?.user.id
	const refresh = () => qc.invalidateQueries({ queryKey: ['tokens', w.id] })
	const origin = typeof window === 'undefined' ? '' : window.location.origin

	const newButton = (
		<Button size="sm" onClick={() => setCreating(true)}>
			<KeyRoundIcon data-icon="inline-start" />
			New token
		</Button>
	)

	let body: ReactNode
	if (tokens.isPending)
		body = (
			<div className="space-y-2" role="status" aria-label="Loading tokens">
				<Skeleton className="h-8 w-full" />
				<Skeleton className="h-8 w-full" />
			</div>
		)
	else if (tokens.isError)
		body = (
			<div className="space-y-3">
				<FormError>{tokens.error.message}</FormError>
				<Button size="sm" variant="outline" onClick={() => tokens.refetch()}>
					Try again
				</Button>
			</div>
		)
	else if (tokens.data.length === 0) body = <p className="text-note text-ink-3">No tokens yet</p>
	else
		body = (
			<PanelList label="Tokens">
				{tokens.data.map((t) => {
					const own = t.userId === myId
					const deploy = t.scope === 'deploy'
					return (
						<PanelListItem
							key={t.id}
							label={t.name}
							state={<Tag>{deploy ? 'Deploy' : 'Personal'}</Tag>}
							facts={
								<>
									<span>
										{deploy
											? `Can only deploy ${targetName(projects.data, t.targetId)}`
											: own
												? 'Acts as you, with your role, in this workspace'
												: 'Acts as its owner, with their role, in this workspace'}
									</span>
									{deploy && buildsOnGitHub(projects.data, t.targetId) && (
										<>
											{' · '}
											<span>This app builds on GitHub; its workflow deploys it.</span>
										</>
									)}
									{' · '}
									{admin && (
										<>
											<span>{own ? 'You' : t.ownerEmail || 'Another member'}</span> ·{' '}
										</>
									)}
									<span title={whenExact(t.createdAt)}>Created {when(t.createdAt)}</span> ·{' '}
									<span title={t.lastUsedAt ? whenExact(t.lastUsedAt) : undefined}>
										{t.lastUsedAt ? `Used ${ago(t.lastUsedAt)}` : 'Never used'}
									</span>{' '}
									·{' '}
									<span title={t.expiresAt ? whenExact(t.expiresAt) : undefined}>
										{t.expiresAt ? `Expires ${when(t.expiresAt)}` : 'Never expires'}
									</span>
								</>
							}
							detail={
								deploy &&
								(t.addressUsedAt ? (
									<div className="grid min-w-0 gap-0.5">
										<StateWord tone="warn">In a webhook address</StateWord>
										<p className="text-note break-words text-ink-3">
											Last sent in an address {ago(t.addressUsedAt)}, where logs keep it.{' '}
											{own
												? 'Make a webhook secret and switch the webhook to it.'
												: 'Its owner can switch the webhook to a webhook secret.'}
										</p>
									</div>
								) : (
									t.hasWebhookSecret && <p className="text-note text-ink-3">Has a webhook secret</p>
								))
							}
							actions={
								<>
									{own && deploy && (
										<Button
											size="sm"
											variant="outline"
											aria-label={`Webhook secret for ${t.name}`}
											onClick={() => setSigning(t)}
										>
											Webhook secret
										</Button>
									)}
									{own && (
										<Button
											size="sm"
											variant="outline"
											aria-label={`Rotate ${t.name}`}
											onClick={() => setRotating(t)}
										>
											Rotate
										</Button>
									)}
									<Button
										size="sm"
										variant="outline"
										aria-label={`Revoke ${t.name}`}
										onClick={() => setRevoking(t)}
									>
										Revoke
									</Button>
								</>
							}
						/>
					)
				})}
			</PanelList>
		)

	return (
		<>
			<Section
				title={admin ? 'Tokens in this workspace' : 'Your tokens'}
				hint={
					admin
						? "You see everyone's tokens in this workspace because you are an owner or admin. Developers and viewers see only their own."
						: "You see only your own tokens. Owners and admins see everyone's."
				}
				action={tokens.data ? newButton : undefined}
			>
				{body}
			</Section>
			<NewTokenPanel
				open={creating}
				onOpenChange={setCreating}
				projects={projects.data}
				canDeploy={atLeast(w.role, 'developer')}
				taken={(n) => !!tokens.data?.some((t) => t.name.toLowerCase() === n.toLowerCase())}
				onCreated={async (name, token) => {
					setCreating(false)
					setShown({ name, token, rotated: false })
					await refresh()
				}}
			/>
			<ShownOnce shown={shown} onClose={() => setShown(null)} />
			<Confirm
				open={!!signing}
				onOpenChange={(o) => !o && setSigning(null)}
				destructive={false}
				title={
					lastSigning?.hasWebhookSecret
						? `New webhook secret for "${lastSigning.name}"?`
						: `Make a webhook secret for "${lastSigning?.name}"?`
				}
				desc={
					lastSigning?.hasWebhookSecret
						? 'The old secret stops working at once: put the new one in the webhook straight away. The token itself does not change.'
						: 'GitHub signs each delivery with it, and GitLab sends it, so no token goes in the webhook address. The token itself does not change.'
				}
				action="Make the secret"
				onConfirm={async () => {
					const t = lastSigning
					if (!t) return
					const r = await api<{ secret: string }>(
						`/api/v1/workspaces/${w.id}/tokens/${t.id}/webhook-secret`,
						{
							method: 'POST',
						},
					)
					setSecret({ token: t, secret: r.secret })
					await refresh()
				}}
			/>
			<WebhookSteps shown={secret} origin={origin} onClose={() => setSecret(null)} />
			<Confirm
				open={!!revoking}
				onOpenChange={(o) => !o && setRevoking(null)}
				title={`Revoke "${lastRevoking?.name}"?`}
				desc="Anything using it stops working now: deploys from CI, the command-line tool or a coding agent. This cannot be undone; create a new token instead."
				action="Revoke token"
				onConfirm={async () => {
					const t = lastRevoking
					if (!t) return
					await api(`/api/v1/workspaces/${w.id}/tokens/${t.id}`, { method: 'DELETE' })
					await refresh()
					toast(`Revoked "${t.name}". Anything using it has stopped working.`)
				}}
			/>
			<Confirm
				open={!!rotating}
				onOpenChange={(o) => !o && setRotating(null)}
				destructive={false}
				title={`Rotate "${lastRotating?.name}"?`}
				desc="You get a new token with the same name and access. The old one stops working at once."
				action="Rotate token"
				onConfirm={async () => {
					const t = lastRotating
					if (!t) return
					const r = await api<NewToken>(`/api/v1/workspaces/${w.id}/tokens/${t.id}/rotate`, {
						method: 'POST',
					})
					setShown({ name: t.name, token: r.token, rotated: true })
					await refresh()
				}}
			/>
		</>
	)
}

/** The token's value, shown once after creating or rotating it. */
function ShownOnce({
	shown,
	onClose,
}: {
	shown: { name: string; token: string; rotated: boolean } | null
	onClose: () => void
}) {
	const last = useLast(shown)
	return (
		<Dialog open={!!shown} onOpenChange={(o) => !o && onClose()}>
			<DialogContent className="sm:max-w-lg">
				<DialogHeader>
					<DialogTitle>
						{last?.rotated ? `New token for "${last.name}"` : `Token "${last?.name}" created`}
					</DialogTitle>
					<DialogDescription>Copy it now: it is not shown again.</DialogDescription>
				</DialogHeader>
				{/* The value lives only in this dialog's state and is dropped on close. */}
				{shown && (
					<div className="flex min-w-0 items-center gap-2 rounded-lg bg-sunken p-2.5 ring-1 ring-line">
						<code className="min-w-0 flex-1 font-mono text-note break-all">{shown.token}</code>
						<Button size="sm" variant="outline" onClick={() => copy(shown.token)}>
							<CopyIcon data-icon="inline-start" />
							Copy
						</Button>
					</div>
				)}
				<p className="text-ui text-ink-2">
					{last?.rotated
						? 'The old one has stopped working. Put this one wherever the old one was used.'
						: 'Stackstead keeps only a fingerprint of it.'}
				</p>
				<DialogFooter>
					<Button onClick={onClose}>Done</Button>
				</DialogFooter>
			</DialogContent>
		</Dialog>
	)
}

/** A deploy token's new webhook secret, shown once, with the steps to switch a webhook to it. */
function WebhookSteps({
	shown,
	origin,
	onClose,
}: {
	shown: { token: ApiToken; secret: string } | null
	origin: string
	onClose: () => void
}) {
	const last = useLast(shown)
	const address = `${origin}/hooks/deploy/${last?.token.targetId ?? ''}`
	return (
		<Dialog open={!!shown} onOpenChange={(o) => !o && onClose()}>
			<DialogContent className="sm:max-w-lg">
				<DialogHeader>
					<DialogTitle>Webhook secret for "{last?.token.name}"</DialogTitle>
					<DialogDescription>Copy it now: it is not shown again.</DialogDescription>
				</DialogHeader>
				{/* The value lives only in this dialog's state and is dropped on close. */}
				{shown && (
					<div className="flex min-w-0 items-center gap-2 rounded-lg bg-sunken p-2.5 ring-1 ring-line">
						<code className="min-w-0 flex-1 font-mono text-note break-all">{shown.secret}</code>
						<Button size="sm" variant="outline" onClick={() => copy(shown.secret)}>
							<CopyIcon data-icon="inline-start" />
							Copy
						</Button>
					</div>
				)}
				<ol className="grid list-decimal gap-1.5 pl-5 text-ui text-ink-2">
					<li>
						Set the webhook's address to <code className="font-mono text-note break-all">{address}</code>,
						with nothing after it.
					</li>
					<li>
						Make the webhook on the app’s own repository, not on its organisation or group. GitHub: put the
						secret in its <b>Secret</b> box. GitLab: put it in <b>Secret token</b>.
					</li>
					<li>
						Choose one kind of event, so a tag deploys once: releases (a pre-release deploys nothing), tag
						pushes, or published images. Send a test delivery to check.
					</li>
					{last?.token.addressUsedAt && (
						<li>
							Then rotate this token: the one that was in the address may be in logs, and rotating also clears
							the warning here.
						</li>
					)}
				</ol>
				<DialogFooter>
					<Button onClick={onClose}>Done</Button>
				</DialogFooter>
			</DialogContent>
		</Dialog>
	)
}

/** How long a token lasts, in days: "0" never ends by itself, "" is a number of one's own. */
const LASTS: [value: string, name: string][] = [
	['30', '30 days'],
	['90', '90 days'],
	['365', '1 year'],
	['0', 'Never'],
	['', 'Other'],
]

/** What a token is for (redesign/v10-refresh access-center.js issue10's Token type), as two cards. */
function KindCard({
	icon,
	name,
	help,
	on,
	onPick,
}: {
	icon: GlyphName
	name: string
	help: string
	on: boolean
	onPick: () => void
}) {
	return (
		<button
			type="button"
			aria-pressed={on}
			aria-label={name}
			onClick={onPick}
			className="flex min-w-0 flex-1 basis-52 items-start gap-3 rounded-11 border border-line p-3.25 text-left hover:border-line-strong hover:bg-fill aria-pressed:border-brand aria-pressed:bg-brand-soft"
		>
			<span
				aria-hidden
				className={cn(
					'grid size-8.25 shrink-0 place-items-center rounded-10',
					on ? 'bg-brand text-brand-ink' : 'bg-fill text-ink-2',
				)}
			>
				<Glyph name={icon} size="sm" />
			</span>
			<span className="min-w-0">
				<b className="block font-name">{name}</b>
				<small className="mt-0.5 block text-note text-ink-2">{help}</small>
			</span>
		</button>
	)
}

/** A new token, in a panel of its own (#2165). */
function NewTokenPanel({
	open,
	onOpenChange,
	projects,
	canDeploy,
	taken,
	onCreated,
}: {
	open: boolean
	onOpenChange: (o: boolean) => void
	projects: Project[] | undefined
	canDeploy: boolean
	taken: (name: string) => boolean
	onCreated: (name: string, token: string) => Promise<void>
}) {
	const w = useCurrentWorkspace()
	const form = useId()
	const [kind, setKind] = useState<'personal' | 'deploy'>('personal')
	const [name, setName] = useState('')
	const [target, setTarget] = useState('')
	const [lasts, setLasts] = useState('90')
	const [days, setDays] = useState('')
	const field = useRef<HTMLInputElement>(null)
	const reset = () => {
		setKind('personal')
		setName('')
		setTarget('')
		setLasts('90')
		setDays('')
		create.reset()
	}
	const inDays = Number(lasts || days)
	const create = useMutation({
		mutationFn: () =>
			api<NewToken>(`/api/v1/workspaces/${w.id}/tokens`, {
				method: 'POST',
				body: {
					name: name.trim(),
					scope: kind,
					...(kind === 'deploy' ? { targetId: target } : {}),
					expiresInDays: inDays,
				},
			}),
		onSuccess: async (r) => {
			await onCreated(name.trim(), r.token)
			reset()
		},
	})
	const dup = !!name.trim() && taken(name.trim())
	const daysOk = lasts !== '' || (inDays >= 1 && inDays <= MAX_DAYS)
	const ok = !!name.trim() && name.trim().length <= 60 && !dup && daysOk && (kind === 'personal' || !!target)
	const close = (o: boolean) => {
		if (!o) reset()
		onOpenChange(o)
	}

	return (
		<SidePanel
			open={open}
			onOpenChange={close}
			icon="key"
			context="Your tokens"
			title="New token"
			focus={field}
			footer={
				<>
					<Button type="submit" form={form} disabled={!ok || create.isPending}>
						{create.isPending && <Spinner data-icon="inline-start" />}
						Create token
					</Button>
					<Button type="button" variant="outline" onClick={() => close(false)}>
						Cancel
					</Button>
				</>
			}
		>
			<form
				id={form}
				className="grid min-w-0 gap-6 text-ui"
				onSubmit={(e) => {
					e.preventDefault()
					if (ok) create.mutate()
				}}
			>
				{canDeploy && (
					// biome-ignore lint/a11y/useSemanticElements: two toggle buttons, not form fields.
					<div role="group" aria-label="What it is for" className="flex flex-wrap gap-2.5">
						<KindCard
							icon="terminal"
							name="Personal"
							help="For the command line, or a coding agent such as Claude Code. It acts as you."
							on={kind === 'personal'}
							onPick={() => setKind('personal')}
						/>
						<KindCard
							icon="rocket"
							name="Deploy"
							help="For GitHub Actions or another CI. It can only start deploys of one thing."
							on={kind === 'deploy'}
							onPick={() => setKind('deploy')}
						/>
					</div>
				)}
				<div className="grid gap-1.5">
					<label htmlFor={`${form}-name`} className="font-medium">
						Name
					</label>
					<Input
						ref={field}
						id={`${form}-name`}
						value={name}
						onChange={(e) => setName(e.target.value)}
						placeholder={kind === 'personal' ? 'Claude Code on my laptop' : 'GitHub Actions deploy'}
						autoComplete="off"
					/>
					{dup ? (
						<p className="text-note text-err-ink">
							A token with this name already exists. Pick another name.
						</p>
					) : (
						<p className="text-note text-ink-3">Name it after where it is used.</p>
					)}
				</div>
				<div className="grid justify-items-start gap-2">
					<span className="font-medium">Expires after</span>
					<Seg label="Expires after" value={lasts} options={LASTS} onChange={setLasts} small />
					{lasts === '' && (
						<span className="inline-flex items-center gap-2">
							<Input
								value={days}
								onChange={(e) => setDays(e.target.value.replace(/\D/g, '').slice(0, 4))}
								className="w-24"
								aria-label="Days until it expires"
								inputMode="numeric"
							/>
							days
						</span>
					)}
					{!daysOk && days !== '' && (
						<p className="text-note text-err-ink">Enter a number of days from 1 to {MAX_DAYS}.</p>
					)}
				</div>
				{kind === 'deploy' && (
					<div className="grid gap-1.5">
						<span className="font-medium">What it may deploy</span>
						<p className="mb-1 text-note text-ink-3">
							Only this: no logs, no settings, no other app. Choose a deploy group to deploy its parts
							together.
						</p>
						<DeployTarget projects={projects} value={target} onChange={setTarget} />
					</div>
				)}
				<FormError>{create.error?.message}</FormError>
			</form>
		</SidePanel>
	)
}
