// Settings, API tokens (v6): personal tokens (the command-line tool and coding
// agents) and deploy tokens (CI, one deploy group or service). A token's
// value is shown once, after creating or rotating it; Stackstead keeps only
// a hash. Owners and admins see everyone's tokens and may revoke them; only
// a token's owner can rotate it (token.rotate). A deploy token's owner makes
// its webhook secret here (token.webhook_secret, #111), and a token still
// sent in a webhook address, the old form, says so with the steps to switch.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { CopyIcon, KeyRoundIcon } from 'lucide-react'
import { type ReactNode, useId, useState } from 'react'
import { toast } from 'sonner'
import { type Project, projectsQuery } from '@/api/apps'
import { api } from '@/api/client'
import { FormError } from '@/auth/layout'
import { useMe } from '@/auth/session'
import { Confirm, useLast } from '@/components/confirm'
import { copy } from '@/components/copy'
import { PanelList, PanelListItem } from '@/components/panel-list'
import { Section } from '@/components/section'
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
import { RadioGroup, RadioGroupItem } from '@/components/ui/radio-group'
import { Skeleton } from '@/components/ui/skeleton'
import { Spinner } from '@/components/ui/spinner'
import { ago, when, whenExact } from '@/lib/format'
import { cn } from '@/lib/utils'
import { type ApiToken, type NewToken, tokensQuery } from '@/routes/settings/queries'
import { atLeast, useCurrentWorkspace } from '@/workspace'

const MAX_DAYS = 3650

/** Options as radio cards, each with an optional line of help. */
function Choices({
	label,
	value,
	onChange,
	options,
}: {
	label: string
	value: string
	onChange: (v: string) => void
	options: [value: string, label: string, help?: string][]
}) {
	const uid = useId()
	return (
		<RadioGroup
			value={value}
			onValueChange={(v) => onChange(String(v))}
			aria-label={label}
			className="flex flex-wrap gap-1.5"
		>
			{options.map(([v, l, help]) => (
				<label
					key={v}
					htmlFor={`${uid}-${v}`}
					className={cn(
						'flex min-w-0 cursor-pointer items-start gap-2 rounded-lg border border-line px-2.5 py-1.5 text-ui',
						value === v && 'border-brand bg-brand-soft',
					)}
				>
					<RadioGroupItem id={`${uid}-${v}`} value={v} aria-label={l} className="mt-0.5" />
					<span className="min-w-0">
						<span className="font-medium">{l}</span>
						{help && <span className="block text-note text-ink-3">{help}</span>}
					</span>
				</label>
			))}
		</RadioGroup>
	)
}

/** What a deploy token may deploy: one part or one deploy group, each by its own name. An app as a whole is not a target. */
function deployTargets(projects: Project[] | undefined): [id: string, label: string][] {
	const out: [string, string][] = []
	for (const p of projects ?? [])
		for (const e of p.environments) {
			// A production part or group of an app on GitHub is deployed by its workflow, not a token (#1800).
			if (p.buildWhere === 'github' && e.production) continue
			for (const s of e.services) if (s.kind === 'app') out.push([s.id, `${s.name} (${p.name} / ${e.name})`])
			for (const g of e.groups ?? []) out.push([g.id, `Group: ${g.name} (${p.name} / ${e.name})`])
		}
	return out
}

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
			<NewTokenDialog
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

function NewTokenDialog({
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
	const [kind, setKind] = useState<'personal' | 'deploy'>('personal')
	const [name, setName] = useState('')
	const [target, setTarget] = useState('')
	const [expiry, setExpiry] = useState('days')
	const [days, setDays] = useState('90')
	const targets = deployTargets(projects)
	const reset = () => {
		setKind('personal')
		setName('')
		setTarget('')
		setExpiry('days')
		setDays('90')
		create.reset()
	}
	const create = useMutation({
		mutationFn: () =>
			api<NewToken>(`/api/v1/workspaces/${w.id}/tokens`, {
				method: 'POST',
				body: {
					name: name.trim(),
					scope: kind,
					...(kind === 'deploy' ? { targetId: target } : {}),
					expiresInDays: expiry === 'never' ? 0 : Number(days),
				},
			}),
		onSuccess: async (r) => {
			await onCreated(name.trim(), r.token)
			reset()
		},
	})
	const dup = !!name.trim() && taken(name.trim())
	const daysOk = expiry === 'never' || (Number(days) >= 1 && Number(days) <= MAX_DAYS)
	const ok = !!name.trim() && name.trim().length <= 60 && !dup && daysOk && (kind === 'personal' || !!target)

	return (
		<Dialog
			open={open}
			onOpenChange={(o) => {
				if (!o) reset()
				onOpenChange(o)
			}}
		>
			<DialogContent className="sm:max-w-lg">
				<DialogHeader>
					<DialogTitle>New API token</DialogTitle>
					<DialogDescription>
						Give each tool or pipeline its own token, so you can revoke one without touching the others.
					</DialogDescription>
				</DialogHeader>
				<form
					className="grid min-w-0 gap-4 text-ui"
					onSubmit={(e) => {
						e.preventDefault()
						if (ok) create.mutate()
					}}
				>
					{canDeploy && (
						<div className="grid gap-1.5">
							<span className="font-medium">Kind</span>
							<Choices
								label="Kind"
								value={kind}
								onChange={(v) => setKind(v as 'personal' | 'deploy')}
								options={[
									[
										'personal',
										'Personal',
										'For the command-line tool and coding agents such as Claude Code or Cursor.',
									],
									['deploy', 'Deploy', 'For CI: it can only start deploys of one deploy group or service.'],
								]}
							/>
						</div>
					)}
					<div className="grid gap-1.5">
						<label htmlFor="tok-name" className="font-medium">
							Name
						</label>
						<Input
							id="tok-name"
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
					{kind === 'deploy' && (
						<div className="grid gap-1.5">
							<span className="font-medium">What it may deploy</span>
							{targets.length ? (
								<div className="max-h-48 overflow-y-auto">
									<Choices label="What it may deploy" value={target} onChange={setTarget} options={targets} />
								</div>
							) : (
								<p className="text-ink-3">This workspace has no apps to deploy yet.</p>
							)}
							<p className="text-note text-ink-3">
								It can start deploys of this and nothing else: no logs, settings or other services.
							</p>
						</div>
					)}
					<div className="grid gap-1.5">
						<span className="font-medium">Expires</span>
						<div className="flex flex-wrap items-center gap-2">
							<Choices
								label="Expires"
								value={expiry}
								onChange={setExpiry}
								options={[
									['never', 'Never'],
									['days', 'After'],
								]}
							/>
							{expiry === 'days' && (
								<span className="inline-flex items-center gap-1.5">
									<Input
										value={days}
										onChange={(e) => setDays(e.target.value.replace(/\D/g, '').slice(0, 4))}
										className="h-8 w-20 text-ui"
										aria-label="Days until it expires"
										inputMode="numeric"
									/>
									days
								</span>
							)}
						</div>
						{!daysOk && <p className="text-note text-err-ink">Enter a number of days from 1 to 3650.</p>}
					</div>
					<FormError>{create.error?.message}</FormError>
					<DialogFooter>
						<Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
							Cancel
						</Button>
						<Button type="submit" disabled={!ok || create.isPending}>
							{create.isPending && <Spinner data-icon="inline-start" />}
							Create token
						</Button>
					</DialogFooter>
				</form>
			</DialogContent>
		</Dialog>
	)
}
