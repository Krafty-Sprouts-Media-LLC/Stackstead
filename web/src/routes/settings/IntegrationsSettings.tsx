// Settings, Integrations: the Cloudflare connector (tested with Cloudflare
// before it is saved; it lists the domains it covers), registry logins for
// private images (tested with an image when given one), and the workspace's
// app domain, which needs Cloudflare for its wildcard certificate. Owners and
// admins only. Tokens are sent once and never shown again.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { PlusIcon } from 'lucide-react'
import { type ReactNode, useState } from 'react'
import { toast } from 'sonner'
import { api } from '@/api/client'
import { FormError } from '@/auth/layout'
import { Confirm, useLast } from '@/components/confirm'
import { Empty } from '@/components/empty'
import { InfoHint } from '@/components/hint'
import { PanelList, PanelListItem } from '@/components/panel-list'
import { noAutofill, SecretInput } from '@/components/secret-input'
import { Section } from '@/components/section'
import { StateWord } from '@/components/state'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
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
import { ago, when } from '@/lib/format'
import { ROLE_TEXT } from '@/roles'
import { type Integration, integrationsQuery } from '@/routes/settings/queries'
import { workspaceSettingsQuery } from '@/routes/settings/ws/queries'
import { atLeast, type MyWorkspace, useCurrentWorkspace } from '@/workspace'

/** The domains a Cloudflare connection covers, from its details. */
export function domainsOf(i: Integration): string[] {
	if (i.meta.domains)
		return i.meta.domains
			.split(',')
			.map((d) => d.trim())
			.filter(Boolean)
	try {
		return (JSON.parse(i.meta.zones ?? '[]') as { name: string }[]).map((z) => z.name)
	} catch {
		return []
	}
}

/** Integrations settings. */
export function IntegrationsSettings() {
	const w = useCurrentWorkspace()
	if (!atLeast(w.role, 'admin'))
		return (
			<Empty
				title="Only owners and admins manage integrations"
				text={`You are a ${ROLE_TEXT[w.role][0]} in ${w.name}. Ask an owner or admin to connect Cloudflare or add a registry login.`}
			/>
		)
	return <Manage w={w} />
}

function Manage({ w }: { w: MyWorkspace }) {
	const list = useQuery(integrationsQuery(w.id))
	if (list.isPending)
		return (
			<div className="space-y-2" role="status" aria-label="Loading integrations">
				<Skeleton className="h-24 w-full" />
				<Skeleton className="h-24 w-full" />
			</div>
		)
	if (list.isError)
		return (
			<div className="space-y-3">
				<FormError>{list.error.message}</FormError>
				<Button size="sm" variant="outline" onClick={() => list.refetch()}>
					Try again
				</Button>
			</div>
		)
	const cloudflare = list.data.filter((i) => i.kind === 'cloudflare')
	const registries = list.data.filter((i) => i.kind === 'registry')
	return (
		<div className="grid min-w-0 gap-5">
			<CloudflarePanel w={w} list={cloudflare} />
			<AppDomainPanel w={w} connected={cloudflare.length > 0} />
			<RegistriesPanel w={w} list={registries} />
		</div>
	)
}

/** Deletes an integration, refreshing the list. */
function useRemove(ws: string) {
	const qc = useQueryClient()
	return async (i: Integration) => {
		await api(`/api/v1/workspaces/${ws}/integrations/${i.id}`, { method: 'DELETE' })
		await qc.invalidateQueries({ queryKey: ['integrations', ws] })
	}
}

/* ---------- Cloudflare ---------- */

function CloudflarePanel({ w, list }: { w: MyWorkspace; list: Integration[] }) {
	const [connecting, setConnecting] = useState(false)
	const [removing, setRemoving] = useState<Integration | null>(null)
	const last = useLast(removing)
	const remove = useRemove(w.id)
	const zones = list.flatMap((i) => domainsOf(i).map((d) => ({ d, i })))
	return (
		<Section
			title="Cloudflare"
			hint="Lets Stackstead create DNS records for your addresses and fix wrong ones. It never touches records it did not make."
			action={
				<Button size="sm" variant={list.length ? 'outline' : 'default'} onClick={() => setConnecting(true)}>
					{list.length ? 'Replace token' : 'Connect Cloudflare'}
				</Button>
			}
		>
			{list.length === 0 ? (
				<div className="space-y-1.5 text-ui">
					<StateWord tone="off">Not connected</StateWord>
					<p className="text-note text-ink-3">
						Without it, add DNS records for your domains yourself. With it, Stackstead adds them and can give
						apps addresses under one domain of yours.
					</p>
				</div>
			) : (
				<>
					<PanelList label="Cloudflare connections">
						{list.map((i) => (
							<PanelListItem
								key={i.id}
								label={i.name}
								state={
									<StateWord tone={i.lastError ? 'err' : 'ok'} className="shrink-0">
										{i.lastError ? 'Not working' : 'Connected'}
									</StateWord>
								}
								facts={`Checked ${i.lastCheckAt ? ago(i.lastCheckAt) : 'never'}`}
								detail={i.lastError && <p className="text-note break-words text-err-ink">{i.lastError}</p>}
								actions={
									<Button size="sm" variant="ghost" onClick={() => setRemoving(i)}>
										Disconnect
									</Button>
								}
							/>
						))}
					</PanelList>
					{zones.length ? (
						<PanelList label="Cloudflare domains">
							{zones.map(({ d, i }) => (
								<PanelListItem
									key={`${i.id}:${d}`}
									label={<span className="font-mono">{d}</span>}
									state={
										<StateWord tone="ok" className="shrink-0">
											Can edit
										</StateWord>
									}
								/>
							))}
						</PanelList>
					) : (
						<p className="text-note text-ink-3">This token covers no domains.</p>
					)}
				</>
			)}
			<ConnectCloudflare w={w} open={connecting} onOpenChange={setConnecting} />
			<Confirm
				open={!!removing}
				onOpenChange={(o) => !o && setRemoving(null)}
				title="Disconnect Cloudflare?"
				desc="Stackstead deletes the saved token and stops managing DNS records. Records it already made stay in Cloudflare and keep working; certificates renew only while DNS still points here."
				action="Disconnect"
				onConfirm={async () => {
					if (!last) return
					await remove(last)
					toast('Cloudflare is disconnected. The saved token was deleted.')
				}}
			/>
		</Section>
	)
}

export function ConnectCloudflare({
	w,
	open,
	onOpenChange,
}: {
	w: MyWorkspace
	open: boolean
	onOpenChange: (o: boolean) => void
}) {
	const qc = useQueryClient()
	const [token, setToken] = useState('')
	const connect = useMutation({
		mutationFn: () =>
			api<{ id: string; domains: string[] | null }>(`/api/v1/workspaces/${w.id}/integrations/cloudflare`, {
				method: 'POST',
				body: { token: token.trim() },
			}),
		onSuccess: async (r) => {
			await qc.invalidateQueries({ queryKey: ['integrations', w.id] })
			const n = r.domains?.length ?? 0
			toast.success(`Cloudflare is connected. It covers ${n} domain${n === 1 ? '' : 's'}.`)
			close(false)
		},
	})
	const close = (o: boolean) => {
		if (!o) {
			setToken('')
			connect.reset()
		}
		onOpenChange(o)
	}
	return (
		<Dialog open={open} onOpenChange={close}>
			<DialogContent className="sm:max-w-lg">
				<DialogHeader>
					<DialogTitle>Connect Cloudflare</DialogTitle>
					<DialogDescription>
						Paste a Cloudflare API token with Zone, Zone, Read and Zone, DNS, Edit. Stackstead tests it with
						Cloudflare before saving it.
					</DialogDescription>
				</DialogHeader>
				<form
					className="grid gap-4 text-ui"
					onSubmit={(e) => {
						e.preventDefault()
						if (token.trim()) connect.mutate()
					}}
				>
					<div className="grid gap-1.5">
						<label htmlFor="cf-token" className="font-medium">
							API token
						</label>
						<SecretInput
							id="cf-token"
							value={token}
							onChange={(e) => setToken(e.target.value)}
							placeholder="Paste the token"
						/>
						<p className="text-note text-ink-3">
							Stored encrypted on the control server and never shown again after saving.
						</p>
					</div>
					{connect.error && (
						<Alert variant="destructive">
							<AlertTitle>The token did not work</AlertTitle>
							<AlertDescription>{connect.error.message}</AlertDescription>
						</Alert>
					)}
					<DialogFooter>
						<Button type="button" variant="outline" onClick={() => close(false)}>
							Cancel
						</Button>
						<Button type="submit" disabled={!token.trim() || connect.isPending}>
							{connect.isPending && <Spinner data-icon="inline-start" />}
							{connect.isPending ? 'Testing the token' : connect.error ? 'Test again' : 'Test and connect'}
						</Button>
					</DialogFooter>
				</form>
			</DialogContent>
		</Dialog>
	)
}

/* ---------- App domain ---------- */

function AppDomainPanel({ w, connected }: { w: MyWorkspace; connected: boolean }) {
	const qc = useQueryClient()
	const [domain, setDomain] = useState('')
	const [resetting, setResetting] = useState(false)
	// The domain in use now (#115), so the panel says it rather than only setting or clearing it.
	const current = useQuery(workspaceSettingsQuery(w.id)).data?.appDomain ?? ''
	const put = (d: string) =>
		api(`/api/v1/workspaces/${w.id}/app-domain`, { method: 'PUT', body: { domain: d } }).then(() =>
			qc.invalidateQueries({ queryKey: ['workspace-settings', w.id] }),
		)
	const save = useMutation({
		mutationFn: () => put(domain.trim()),
		onSuccess: () => {
			toast.success(
				`Apps now get addresses under ${domain.trim()}, for example web.${domain.trim()}. The wildcard certificate is on its way.`,
			)
			setDomain('')
		},
	})
	return (
		<AppDomainSection>
			<p className="mb-2.5 text-ui">
				{current ? (
					<>
						Apps get addresses under <span className="font-mono wrap-anywhere">{current}</span>.
					</>
				) : (
					'Apps get temporary sslip.io addresses.'
				)}
			</p>
			{!connected ? (
				<p className="text-ui text-ink-3">
					Connect Cloudflare first: the wildcard certificate is checked through its DNS.
				</p>
			) : (
				<div className="space-y-3 text-ui">
					<form
						className="flex flex-wrap items-end gap-2"
						onSubmit={(e) => {
							e.preventDefault()
							if (domain.trim()) save.mutate()
						}}
					>
						<div className="grid min-w-0 max-w-full gap-1.5">
							<label htmlFor="app-domain" className="font-medium">
								App domain
							</label>
							<Input
								id="app-domain"
								value={domain}
								onChange={(e) => setDomain(e.target.value)}
								placeholder="apps.example.com"
								className="w-72 max-w-full font-mono"
								autoComplete="off"
							/>
						</div>
						<Button type="submit" size="sm" disabled={!domain.trim() || save.isPending}>
							{save.isPending && <Spinner data-icon="inline-start" />}
							Use this domain
						</Button>
						{current && (
							<Button type="button" size="sm" variant="ghost" onClick={() => setResetting(true)}>
								Use temporary addresses
							</Button>
						)}
					</form>
					<FormError>{save.error?.message}</FormError>
					<p className="text-note text-ink-3">
						It must be in a domain Cloudflare covers. Existing apps move to it with their next deploy.
					</p>
				</div>
			)}
			<Confirm
				open={resetting}
				onOpenChange={setResetting}
				title="Go back to temporary addresses?"
				desc="Apps get sslip.io addresses again with their next deploy. Your own domains on single apps are not changed."
				action="Use temporary addresses"
				onConfirm={async () => {
					await put('')
					toast('Apps use temporary sslip.io addresses again.')
				}}
			/>
		</AppDomainSection>
	)
}

/**
 * Section's look without its accessible name: the section is titled App
 * domain, and so is its field, which must stay the only thing by that name.
 */
function AppDomainSection({ children }: { children: ReactNode }) {
	return (
		<section className="min-w-0">
			<div className="mb-2.5 flex items-center gap-1.75">
				<h2 className="text-sm font-semibold tracking-tight">App domain</h2>
				<InfoHint text="Apps get addresses under one domain of yours (for example web.apps.example.com), with one wildcard certificate. Without it they get temporary sslip.io addresses." />
			</div>
			{children}
		</section>
	)
}

/* ---------- Registry logins ---------- */

function RegistriesPanel({ w, list }: { w: MyWorkspace; list: Integration[] }) {
	const [adding, setAdding] = useState(false)
	const [removing, setRemoving] = useState<Integration | null>(null)
	const last = useLast(removing)
	const remove = useRemove(w.id)
	const server = (i: Integration) => i.meta.server ?? i.name
	const body = list.length ? (
		<PanelList label="Registry logins">
			{list.map((i) => (
				<PanelListItem
					key={i.id}
					label={<span className="font-mono">{server(i)}</span>}
					state={
						i.lastError ? (
							<StateWord tone="err" className="shrink-0">
								Check failed
							</StateWord>
						) : undefined
					}
					facts={
						<>
							{i.meta.username && (
								<>
									<span>{i.meta.username}</span> ·{' '}
								</>
							)}
							Added {when(i.createdAt)} ·{' '}
							{i.lastCheckAt ? `Checked ${ago(i.lastCheckAt)}` : 'Not checked yet'}
						</>
					}
					detail={i.lastError && <p className="text-note break-words text-err-ink">{i.lastError}</p>}
					actions={
						<Button
							size="sm"
							variant="outline"
							aria-label={`Remove the login for ${server(i)}`}
							onClick={() => setRemoving(i)}
						>
							Remove
						</Button>
					}
				/>
			))}
		</PanelList>
	) : (
		<p className="text-note text-ink-3">No registry logins</p>
	)
	return (
		<Section
			title="Registry logins"
			hint="For private images. Each login is tested when you give a test image."
			note="Tokens are never shown again after saving."
			action={
				<Button size="sm" variant="outline" onClick={() => setAdding(true)}>
					<PlusIcon data-icon="inline-start" />
					Add registry login
				</Button>
			}
		>
			{body}
			<AddRegistry w={w} open={adding} onOpenChange={setAdding} />
			<Confirm
				open={!!removing}
				onOpenChange={(o) => !o && setRemoving(null)}
				title={`Remove the login for ${last ? server(last) : ''}?`}
				desc={`Stackstead deletes the saved token for ${last?.meta.username ?? 'this login'}. Services using private images from ${last ? server(last) : 'it'} keep running, but their next deploy or restart on a new server cannot pull the image.`}
				action="Remove login"
				onConfirm={async () => {
					if (!last) return
					await remove(last)
					toast(`Removed the login for ${server(last)}.`)
				}}
			/>
		</Section>
	)
}

function AddRegistry({
	w,
	open,
	onOpenChange,
}: {
	w: MyWorkspace
	open: boolean
	onOpenChange: (o: boolean) => void
}) {
	const qc = useQueryClient()
	const [server, setServer] = useState('')
	const [username, setUsername] = useState('')
	const [token, setToken] = useState('')
	const [image, setImage] = useState('')
	const [repo, setRepo] = useState('')
	const save = useMutation({
		mutationFn: () =>
			api(`/api/v1/workspaces/${w.id}/integrations/registries`, {
				method: 'POST',
				body: {
					server: server.trim(),
					username: username.trim(),
					token,
					testImage: image.trim(),
					...(repo.trim() ? { pushBuilds: true, repository: repo.trim() } : {}),
				},
			}),
		onSuccess: async () => {
			await qc.invalidateQueries({ queryKey: ['integrations', w.id] })
			toast.success(
				image.trim()
					? `Saved. It worked with ${image.trim()}.`
					: `Saved. Stackstead signs in to ${server.trim()} before every pull; it is checked at the next deploy.`,
			)
			close(false)
		},
	})
	const close = (o: boolean) => {
		if (!o) {
			setServer('')
			setUsername('')
			setToken('')
			setImage('')
			setRepo('')
			save.reset()
		}
		onOpenChange(o)
	}
	const ok = !!server.trim() && !!username.trim() && !!token
	const isGhcr =
		server
			.trim()
			.toLowerCase()
			.replace(/^https?:\/\//, '')
			.replace(/\/$/, '') === 'ghcr.io'
	const missing = [
		!server.trim() && 'the registry',
		!username.trim() && 'the username',
		!token && 'the token',
	].filter(Boolean) as string[]
	const missingText =
		missing.length > 1 ? `${missing.slice(0, -1).join(', ')} and ${missing.at(-1)}` : missing[0]
	const field = (
		id: string,
		label: string,
		value: string,
		set: (v: string) => void,
		{ secret, ...extra }: { placeholder: string; className?: string; secret?: boolean },
		help?: string,
	) => {
		const Control = secret ? SecretInput : Input
		return (
			<div className="grid gap-1.5">
				<label htmlFor={id} className="font-medium">
					{label}
				</label>
				<Control id={id} value={value} onChange={(e) => set(e.target.value)} {...noAutofill} {...extra} />
				{help && <p className="text-note text-ink-3">{help}</p>}
			</div>
		)
	}
	return (
		<Dialog open={open} onOpenChange={close}>
			<DialogContent className="sm:max-w-lg">
				<DialogHeader>
					<DialogTitle>Add a registry login</DialogTitle>
					<DialogDescription>
						For private images. Stackstead signs in with it before every pull on your servers.
					</DialogDescription>
				</DialogHeader>
				<form
					className="grid gap-4 text-ui"
					onSubmit={(e) => {
						e.preventDefault()
						if (ok) save.mutate()
					}}
				>
					{field(
						'reg-host',
						'Registry',
						server,
						setServer,
						{ placeholder: 'e.g. ghcr.io' },
						'For example ghcr.io, docker.io or registry.gitlab.com. A second login for the same registry replaces the first.',
					)}
					{field('reg-user', 'Username', username, setUsername, { placeholder: 'your-github-user' })}
					{field(
						'reg-token',
						'Token or password',
						token,
						setToken,
						{ secret: true, placeholder: 'Paste a token with pull access' },
						isGhcr
							? `A GitHub token (classic) with ${repo.trim() ? 'read:packages and write:packages' : 'read:packages'}. Stored encrypted and never shown again after saving.`
							: 'Stored encrypted and never shown again after saving.',
					)}
					{field(
						'reg-image',
						'Test image (optional)',
						image,
						setImage,
						{ placeholder: 'ghcr.io/your-org/app:latest', className: 'font-mono' },
						'Stackstead signs in and reads this image before saving, so you know the login works.',
					)}
					{field(
						'reg-push',
						'Push every build to (optional)',
						repo,
						setRepo,
						{ placeholder: 'ghcr.io/your-org/stackstead', className: 'font-mono' },
						'This keeps a copy of builds made on your server. It is not how you build on GitHub. Every image built from Git is also pushed to this repository, under its own tag, never latest. The login must be able to push there; it is checked before saving.',
					)}
					{save.error && (
						<Alert variant="destructive">
							<AlertTitle>The login did not work</AlertTitle>
							<AlertDescription>{save.error.message}</AlertDescription>
						</Alert>
					)}
					<DialogFooter>
						{!ok && (
							<p
								id="reg-missing"
								aria-live="polite"
								className="text-note text-ink-3 sm:mr-auto sm:self-center"
							>
								To save, add {missingText}.
							</p>
						)}
						<Button type="button" variant="outline" onClick={() => close(false)}>
							Cancel
						</Button>
						<Button
							type="submit"
							disabled={!ok || save.isPending}
							aria-describedby={ok ? undefined : 'reg-missing'}
						>
							{save.isPending && <Spinner data-icon="inline-start" />}
							{save.isPending ? 'Signing in' : image.trim() ? 'Test and save' : 'Save'}
						</Button>
					</DialogFooter>
				</form>
			</DialogContent>
		</Dialog>
	)
}
