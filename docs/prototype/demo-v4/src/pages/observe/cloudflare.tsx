// Settings, Integrations (Phase 2): Cloudflare connected with an API token that
// is tested before it is saved, and registry logins for private images, each
// tested on save. Tokens are never shown again after saving.
import { PlusIcon, RotateCwIcon } from 'lucide-react'
import { useEffect, useState } from 'react'
import { toast } from 'sonner'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Spinner } from '@/components/ui/spinner'
import { EmptyState, Hint, Panel, SimpleTable, Status } from '../../components/kit'
import { useApp } from '../../state'
import { type RegistryLogin, useCloudflare, useRegistryLogins } from './store'
import { Confirm, Field, TextField } from './ui'

/** The zone (registrable domain) of a host: its last two labels. */
const zoneOf = (host: string) => host.split('.').slice(-2).join('.')

function useZones() {
	const { ws } = useApp()
	const zones = [...new Set(ws.domains.map((d) => zoneOf(d.host)))]
	return { zones, hostsIn: (z: string) => ws.domains.filter((d) => zoneOf(d.host) === z) }
}

/** A fake delay for "testing", so the demo shows the in-between state. */
function useTest<T>() {
	const [busy, setBusy] = useState(false)
	const run = (fn: () => T, done: (r: T) => void) => {
		setBusy(true)
		setTimeout(() => {
			setBusy(false)
			done(fn())
		}, 1100)
	}
	return { busy, run }
}

/* ---------- Cloudflare ---------- */

type CfResult = { ok: true; zones: string[] } | { ok: false; title: string; text: string }

function testCloudflare(token: string, zones: string[]): CfResult {
	const t = token.toLowerCase()
	if (t.includes('expired') || t.length < 20) return { ok: false, title: 'Cloudflare does not accept this token.', text: 'Check that it was copied whole and has not expired.' }
	if (t.includes('nozones')) return { ok: false, title: 'This token cannot see any domains.', text: 'Create one with Zone, Zone, Read and Zone, DNS, Edit.' }
	if (t.includes('readonly')) {
		const z = zones.includes('example.com') ? 'example.com' : (zones[0] ?? 'example.com')
		return { ok: false, title: `This token cannot edit DNS for ${z}.`, text: 'Create one with Zone, DNS, Edit.' }
	}
	return { ok: true, zones }
}

function CloudflareConnect({ open, onOpenChange }: { open: boolean; onOpenChange: (o: boolean) => void }) {
	const { wsId, update } = useApp()
	const { zones } = useZones()
	const [, setCf] = useCloudflare()
	const [token, setToken] = useState('')
	const [result, setResult] = useState<CfResult | null>(null)
	const { busy, run } = useTest<CfResult>()
	const close = () => {
		onOpenChange(false)
		setToken('')
		setResult(null)
	}
	const test = () =>
		run(
			() => testCloudflare(token.trim(), zones),
			(r) => {
				setResult(r)
				if (r.ok) {
					setCf((all) => ({ ...all, [wsId]: { connected: true, tokenEnd: token.trim().slice(-4), zones: r.zones, connectedAt: 'Just now' } }))
					update((w) => {
						w.activity.unshift({ t: 'now', day: 'Today', actor: 'user', who: 'Kingsley', what: `connected Cloudflare (${r.zones.length} domain${r.zones.length === 1 ? '' : 's'})`, target: 'integrations' })
					})
					toast.success(`Cloudflare is connected. It covers ${r.zones.length} domain${r.zones.length === 1 ? '' : 's'}.`)
					close()
				}
			},
		)
	return (
		<Dialog open={open} onOpenChange={(o) => (o ? onOpenChange(true) : close())}>
			<DialogContent className="sm:max-w-md">
				<DialogHeader>
					<DialogTitle>Connect Cloudflare</DialogTitle>
					<DialogDescription>Paste a Cloudflare API token with Zone, Zone, Read and Zone, DNS, Edit. Stackstead tests it with Cloudflare before saving it.</DialogDescription>
				</DialogHeader>
				<TextField
					id="cf-token"
					label="API token"
					type="password"
					value={token}
					onChange={(v) => {
						setToken(v)
						setResult(null)
					}}
					placeholder="Paste the token"
					help="Stored encrypted on the control server and never shown again after saving. Demo only: not saved or sent anywhere."
				/>
				<Hint>Demo: a token containing "expired" is refused, "nozones" sees no domains, "readonly" cannot edit DNS. Any other token of 20 or more characters works.</Hint>
				{result && !result.ok && (
					<Alert variant="destructive">
						<AlertTitle>{result.title}</AlertTitle>
						<AlertDescription>{result.text}</AlertDescription>
					</Alert>
				)}
				<DialogFooter>
					<Button variant="outline" onClick={close}>
						Cancel
					</Button>
					<Button disabled={!token.trim() || busy} onClick={test}>
						{busy && <Spinner data-icon="inline-start" />}
						{busy ? 'Testing the token' : result && !result.ok ? 'Test again' : 'Test and connect'}
					</Button>
				</DialogFooter>
			</DialogContent>
		</Dialog>
	)
}

/** The Cloudflare row for the DNS providers panel. */
export function CloudflareField() {
	const { wsId, update } = useApp()
	const { hostsIn } = useZones()
	const [all, setCf] = useCloudflare()
	const cf = all[wsId] ?? { connected: false, tokenEnd: '', zones: [], connectedAt: '' }
	const [connecting, setConnecting] = useState(false)
	const [removing, setRemoving] = useState(false)
	const [checking, setChecking] = useState(false)
	useEffect(() => {
		if (!checking) return
		const t = setTimeout(() => {
			setChecking(false)
			toast.success(`Cloudflare still accepts the token and it can edit DNS for all ${cf.zones.length} domains.`)
		}, 1100)
		return () => clearTimeout(t)
	}, [checking, cf.zones.length])
	return (
		<Field label="Cloudflare" help="Lets Stackstead create DNS records and fix wrong ones, after you approve.">
			{cf.connected ? (
				<div className="space-y-3">
					<span className="flex flex-wrap items-center gap-2">
						<Status tone="ok">Connected</Status>
						<span className="text-[12px] text-muted-foreground">
							token ends …{cf.tokenEnd}, {cf.zones.length} domain{cf.zones.length === 1 ? '' : 's'}, connected {cf.connectedAt.toLowerCase()}
						</span>
						<Button size="sm" variant="ghost" disabled={checking} onClick={() => setChecking(true)}>
							{checking ? <Spinner data-icon="inline-start" /> : <RotateCwIcon data-icon="inline-start" />}
							Test again
						</Button>
						<Button size="sm" variant="ghost" onClick={() => setRemoving(true)}>
							Disconnect
						</Button>
					</span>
					<div className="overflow-x-auto rounded-md border">
						<SimpleTable
							rows={cf.zones}
							empty="This token covers no domains."
							cols={[
								{ h: 'Domain', cell: (z) => <b className="font-mono text-[12px]">{z}</b> },
								{ h: 'Addresses in this workspace', cell: (z) => hostsIn(z).map((d) => d.host).join(', ') || 'None yet' },
								{ h: 'DNS', cell: () => <Status tone="ok">Can edit</Status> },
							]}
						/>
					</div>
					<p className="text-[12px] text-muted-foreground">
						Stackstead adds and fixes DNS records it makes (marked managed by Stackstead) and never touches others. Certificates for these domains come through DNS, whatever Cloudflare's proxy and SSL settings are.
					</p>
				</div>
			) : (
				<Button size="sm" variant="outline" onClick={() => setConnecting(true)}>
					Connect
				</Button>
			)}
			<CloudflareConnect open={connecting} onOpenChange={setConnecting} />
			<Confirm
				open={removing}
				onOpenChange={setRemoving}
				title="Disconnect Cloudflare?"
				desc="Stackstead deletes the saved token and stops managing DNS records. Records it already made stay in Cloudflare and keep working; certificates renew only while DNS still points here."
				action="Disconnect"
				onConfirm={() => {
					setCf((x) => ({ ...x, [wsId]: { connected: false, tokenEnd: '', zones: [], connectedAt: '' } }))
					update((w) => {
						w.activity.unshift({ t: 'now', day: 'Today', actor: 'user', who: 'Kingsley', what: 'disconnected Cloudflare', target: 'integrations' })
					})
					toast('Cloudflare is disconnected. The saved token was deleted.')
				}}
			/>
		</Field>
	)
}

/* ---------- Registry logins ---------- */

export function AddLogin({ open, onOpenChange }: { open: boolean; onOpenChange: (o: boolean) => void }) {
	const { wsId, update } = useApp()
	const [logins, setLogins] = useRegistryLogins()
	const [registry, setRegistry] = useState('ghcr.io')
	const [username, setUsername] = useState('')
	const [secret, setSecret] = useState('')
	const [image, setImage] = useState('')
	const [fail, setFail] = useState<string | null>(null)
	const { busy, run } = useTest<string | null>()
	const reg = registry.trim().toLowerCase().replace(/^https?:\/\//, '').replace(/\/.*$/, '')
	const exists = (logins[wsId] ?? []).some((l) => l.registry === reg && l.username === username.trim())
	const close = () => {
		onOpenChange(false)
		setRegistry('ghcr.io')
		setUsername('')
		setSecret('')
		setImage('')
		setFail(null)
	}
	const save = () =>
		run(
			() => {
				const img = image.trim()
				const bad = /bad|expired|nopackages/i.test(secret) || secret.trim().length < 8
				if (!bad) return null
				const target = img || `${reg}/v2/`
				return `Could not sign in to ${reg} with this login: ${reg} refused to let Stackstead read ${target}. Add or fix the registry login in Settings, Integrations.${reg === 'ghcr.io' ? ' For GitHub, the token needs the read:packages scope.' : ''}`
			},
			(err) => {
				setFail(err)
				if (err) return
				const img = image.trim()
				const login: RegistryLogin = { registry: reg, username: username.trim(), added: 'Just now', checked: img ? `Just now, read ${img}` : 'Just now, signed in', result: 'ok' }
				setLogins((all) => ({ ...all, [wsId]: [login, ...(all[wsId] ?? [])] }))
				update((w) => {
					w.activity.unshift({ t: 'now', day: 'Today', actor: 'user', who: 'Kingsley', what: `added a registry login for ${reg} (${login.username})`, target: 'integrations' })
				})
				toast.success(`Saved. Stackstead can now pull private images from ${reg}.`)
				close()
			},
		)
	return (
		<Dialog open={open} onOpenChange={(o) => (o ? onOpenChange(true) : close())}>
			<DialogContent className="sm:max-w-md">
				<DialogHeader>
					<DialogTitle>Add a registry login</DialogTitle>
					<DialogDescription>For private images. Stackstead signs in with it before every pull on your servers.</DialogDescription>
				</DialogHeader>
				<div className="grid gap-3">
					<TextField id="reg-host" label="Registry" value={registry} onChange={setRegistry} placeholder="ghcr.io" mono help="For example ghcr.io, docker.io or registry.gitlab.com." />
					<TextField id="reg-user" label="Username" value={username} onChange={setUsername} placeholder="your-github-user" help={exists ? 'There is already a login for this registry and username. Remove it first to replace it.' : undefined} />
					<TextField
						id="reg-token"
						label="Token or password"
						type="password"
						value={secret}
						onChange={(v) => {
							setSecret(v)
							setFail(null)
						}}
						placeholder="Paste a token with pull access"
						help="Stored encrypted and never shown again after saving. Demo only: not saved or sent anywhere."
					/>
					<TextField id="reg-image" label="Test image (optional)" value={image} onChange={setImage} placeholder="ghcr.io/your-org/app:latest" mono help="Test with an image, for example ghcr.io/your-org/app:latest" />
					<Hint>Demo: a token containing "bad" or "nopackages", or shorter than 8 characters, is refused.</Hint>
					{fail && (
						<Alert variant="destructive">
							<AlertTitle>The login did not work</AlertTitle>
							<AlertDescription>{fail}</AlertDescription>
						</Alert>
					)}
				</div>
				<DialogFooter>
					<Button variant="outline" onClick={close}>
						Cancel
					</Button>
					<Button disabled={!reg || !username.trim() || !secret.trim() || exists || busy} onClick={save}>
						{busy && <Spinner data-icon="inline-start" />}
						{busy ? 'Signing in' : 'Test and save'}
					</Button>
				</DialogFooter>
			</DialogContent>
		</Dialog>
	)
}

/** Registry logins for private images (a panel under Container registries). */
export function RegistryLoginsPanel() {
	const { wsId, update } = useApp()
	const [all, setLogins] = useRegistryLogins()
	const logins = all[wsId] ?? []
	const [adding, setAdding] = useState(false)
	const [removing, setRemoving] = useState<RegistryLogin | null>(null)
	return (
		<Panel
			id="s-registry-logins"
			title="Registry logins"
			hint="For private images. Each login is tested when you save it. Tokens are never shown again after saving."
			pad={false}
			actions={
				<Button size="sm" variant="outline" onClick={() => setAdding(true)}>
					<PlusIcon data-icon="inline-start" />
					Add login
				</Button>
			}
		>
			{logins.length ? (
				<SimpleTable
					rows={logins}
					cols={[
						{ h: 'Registry', cell: (l) => <b className="font-mono text-[12px]">{l.registry}</b> },
						{ h: 'Username', cell: (l) => l.username },
						{ h: 'Added', cell: (l) => l.added },
						{ h: 'Last checked', cell: (l) => (l.result === 'fail' ? <Status tone="err">{l.checked}</Status> : l.checked) },
						{
							h: <span className="sr-only">Actions</span>,
							className: 'text-right',
							cell: (l) => (
								<Button size="sm" variant="ghost" onClick={() => setRemoving(l)}>
									Remove
								</Button>
							),
						},
					]}
				/>
			) : (
				<EmptyState
					icon="ph-lock-simple"
					title="No registry logins"
					text="Public images need none. Add a login to deploy private images, for example from ghcr.io or a private Docker Hub repository."
					action={
						<Button size="sm" onClick={() => setAdding(true)}>
							Add login
						</Button>
					}
				/>
			)}
			<AddLogin open={adding} onOpenChange={setAdding} />
			<Confirm
				open={!!removing}
				onOpenChange={(o) => !o && setRemoving(null)}
				title={`Remove the login for ${removing?.registry}?`}
				desc={`Stackstead deletes the saved token for ${removing?.username}. Services using private images from ${removing?.registry} keep running, but their next deploy or restart on a new server cannot pull the image.`}
				action="Remove login"
				onConfirm={() => {
					const r = removing
					if (!r) return
					setLogins((x) => ({ ...x, [wsId]: (x[wsId] ?? []).filter((l) => !(l.registry === r.registry && l.username === r.username)) }))
					update((w) => {
						w.activity.unshift({ t: 'now', day: 'Today', actor: 'user', who: 'Kingsley', what: `removed the registry login for ${r.registry} (${r.username})`, target: 'integrations' })
					})
					toast(`Removed the login for ${r.registry}.`)
				}}
			/>
		</Panel>
	)
}
