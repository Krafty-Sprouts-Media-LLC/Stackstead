// Phase 2 parts of Domains & HTTPS: what DNS says for each address, how its
// certificate was issued (or why it failed), records Stackstead made in
// Cloudflare, per-domain options (force HTTPS, www, a password, a path prefix,
// proxied through Cloudflare), every app's temporary address, and the
// workspace app domain.
import { CopyIcon, KeyRoundIcon } from 'lucide-react'
import { type ReactNode, useState } from 'react'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Sheet, SheetContent, SheetDescription, SheetFooter, SheetHeader, SheetTitle } from '@/components/ui/sheet'
import { Switch } from '@/components/ui/switch'
import { A, EmptyState, Hint, Panel, SimpleTable, Status, Tag } from '../../components/kit'
import type { Domain } from '../../data/types'
import { useApp } from '../../state'
import { copy, Row, Rows } from './common'
import { CF_ZONES, type DnsInfo, dnsInfo, domx, inCloudflare, setDomx, setP2, tempAddress, useP2 } from './phase2'

/** The server IP an address should point to. */
export function useTargetIp() {
	const { svc, server } = useApp()
	return (x: Domain) => {
		const s = svc(x.svc)
		return (s ? server(s.server)?.ip : undefined) ?? ''
	}
}

/** What DNS says, for one address. */
export function useDns() {
	const { wsId } = useApp()
	const p = useP2()
	const ipOf = useTargetIp()
	return (x: Domain): DnsInfo & { ip: string } => {
		const ip = ipOf(x)
		return { ...dnsInfo(p, wsId, x.host, x.dns, ip), ip }
	}
}

/** One sentence that says what to do about an address's DNS, or nothing. */
export function dnsSentence(x: Domain, i: DnsInfo & { ip: string }): ReactNode {
	const ip = i.ip || "this server's address"
	if (i.kind === 'cloudflare') return "If HTTPS fails, set Cloudflare's SSL/TLS mode to Full (strict)."
	const left = `${x.host} already has a DNS record Stackstead did not make, so it was left alone: point it to ${ip} yourself.`
	if (i.kind === 'elsewhere') return `${x.host} points to ${i.answer}, not this server. ${i.foreign ? left : `Change its A record to ${ip}.`}`
	if (i.kind === 'missing') return i.foreign ? left : `Add an A record for ${x.host} pointing to ${ip}.`
	return null
}

const DNS_WORD: Record<DnsInfo['kind'], [Parameters<typeof Status>[0]['tone'], string]> = {
	here: ['ok', 'Points here'],
	cloudflare: ['ok', 'Proxied through Cloudflare'],
	elsewhere: ['err', 'Points elsewhere'],
	missing: ['warn', 'Missing'],
}

export function DnsCell({ x }: { x: Domain }) {
	const i = useDns()(x)
	const [tone, word] = DNS_WORD[i.kind]
	const say = dnsSentence(x, i)
	return (
		<div className="max-w-[300px] min-w-[180px]">
			<Status tone={tone}>{word}</Status>
			{i.managed && (
				<div className="mt-0.5">
					<Tag>managed by Stackstead</Tag>
				</div>
			)}
			{say && <p className="mt-0.5 text-[12px] leading-snug text-muted-foreground">{say}</p>}
		</div>
	)
}

export function CertCell({ x }: { x: Domain }) {
	const i = useDns()(x)
	const via = i.via === 'dns' ? 'through DNS (Cloudflare)' : 'by the web proxy'
	if (i.kind === 'elsewhere')
		return (
			<div className="max-w-[260px] min-w-[160px]">
				<Status tone="err">Failed</Status>
				<p className="mt-0.5 text-[12px] leading-snug text-muted-foreground">
					{i.via === 'dns'
						? `Not requested: ${x.host} points to ${i.answer}, so visitors would not reach this certificate. Requested once DNS points here.`
						: `Let's Encrypt's check reached ${i.answer}, not this server, so no certificate was issued. Retries once DNS points here.`}
				</p>
			</div>
		)
	if (i.kind === 'missing')
		return (
			<div className="min-w-[140px]">
				<Status tone="idle">Waiting for DNS</Status>
				<p className="mt-0.5 text-[12px] text-muted-foreground">Issued {via} once the record exists.</p>
			</div>
		)
	if (!x.expires)
		return (
			<div className="min-w-[140px]">
				<Status tone="run">Being issued</Status>
				<p className="mt-0.5 text-[12px] text-muted-foreground">{via}, usually within a minute</p>
			</div>
		)
	return (
		<div className="min-w-[160px]">
			{x.cert}
			<div className="text-[12px] text-muted-foreground">
				{x.expires} days left, renews automatically. Issued {via}
			</div>
		</div>
	)
}

/** Short tags for the options set on an address. */
export function OptionTags({ x }: { x: Domain }) {
	const { wsId } = useApp()
	const p = useP2()
	const o = domx(p, wsId, x.host, x.dns)
	const tags: string[] = []
	if (o.forceHttps) tags.push('HTTPS only')
	if (o.auth?.set) tags.push('Password')
	if (o.prefix) tags.push(`Path ${o.prefix}`)
	if (!tags.length) return <span className="text-[12px] text-muted-foreground">None</span>
	return (
		<span className="inline-flex flex-wrap gap-1">
			{tags.map((t) => (
				<Tag key={t}>{t}</Tag>
			))}
		</span>
	)
}

const bareOf = (host: string) => host.replace(/^www\./, '')
const isBare = (host: string) => bareOf(host).split('.').length === 2

/** The options for one of your own domains, in a side panel. */
export function DomainSettingsSheet({ x, onOpenChange }: { x: Domain | null; onOpenChange: (o: boolean) => void }) {
	return (
		<Sheet open={x != null} onOpenChange={onOpenChange}>
			<SheetContent side="right" className="w-full overflow-y-auto sm:max-w-md">
				{x && <DomainSettings key={x.host} x={x} close={() => onOpenChange(false)} />}
			</SheetContent>
		</Sheet>
	)
}

function DomainSettings({ x, close }: { x: Domain; close: () => void }) {
	const { wsId, update, svc } = useApp()
	const p = useP2()
	const i = useDns()(x)
	const o0 = domx(p, wsId, x.host, x.dns)
	const [force, setForce] = useState(o0.forceHttps)
	const [www, setWww] = useState(o0.wwwToBare)
	const [authOn, setAuthOn] = useState(!!o0.auth?.set)
	const [user, setUser] = useState(o0.auth?.user ?? '')
	const [pass, setPass] = useState('')
	const [prefix, setPrefix] = useState(o0.prefix)
	const [proxied, setProxied] = useState(o0.proxied)
	const cf = inCloudflare(p, wsId, x.host)
	const s = svc(x.svc)
	const bare = bareOf(x.host)
	const prefixOk = !prefix || /^\/[a-z0-9/_-]*[a-z0-9_-]$/i.test(prefix)
	const authOk = !authOn || (user.trim() && (o0.auth?.set || pass.length >= 8))
	return (
		<>
			<SheetHeader>
				<SheetTitle className="font-mono text-[15px]">{x.host}</SheetTitle>
				<SheetDescription>
					Goes to {s ? <A to={`#/service/${s.id}`}>{s.name}</A> : x.svc}. Changes apply to the web proxy within seconds; the app does not restart.
				</SheetDescription>
			</SheetHeader>
			<div className="px-4 text-[13px]">
				<Rows>
					<Row label="Force HTTPS" help="Visits over plain HTTP are sent to HTTPS.">
						<Switch aria-label="Force HTTPS" checked={force} onCheckedChange={setForce} />
					</Row>
					<Row label={x.host.startsWith('www.') ? `Send to ${bare}` : `www to ${bare}`} help={isBare(x.host) ? `www.${bare} answers too and sends visitors to ${bare}.` : 'Only for a bare domain like example.com.'}>
						<Switch aria-label="www to the bare domain" checked={www && isBare(x.host)} disabled={!isBare(x.host)} onCheckedChange={setWww} />
					</Row>
					<Row label="Password" help="Visitors sign in with a name and password before they see the app (basic auth). It also protects the app's temporary address.">
						<div className="space-y-2">
							<Switch aria-label="Password protect" checked={authOn} onCheckedChange={setAuthOn} />
							{authOn && (
								<div className="grid gap-2">
									<Input aria-label="User name" value={user} onChange={(e) => setUser(e.target.value)} placeholder="Name, for example preview" autoComplete="off" />
									<Input
										aria-label="Password"
										type="password"
										value={pass}
										onChange={(e) => setPass(e.target.value)}
										placeholder={o0.auth?.set ? 'Leave empty to keep the current password' : 'At least 8 characters'}
										autoComplete="new-password"
									/>
									<Hint>Stored hashed. Nobody can read it back, not even owners.</Hint>
								</div>
							)}
						</div>
					</Row>
					<Row label="Path prefix" htmlFor="dom-prefix" help="Only requests under this path go to the app, for example /api. Empty: the whole address.">
						<Input id="dom-prefix" value={prefix} onChange={(e) => setPrefix(e.target.value.trim())} placeholder="/api" className="font-mono" aria-invalid={!prefixOk || undefined} />
						{!prefixOk && <p className="mt-1 text-[12px] text-destructive">Start with / and use letters, numbers, - or _.</p>}
					</Row>
					{cf && (
						<Row label="Proxied through Cloudflare" help="For the record Stackstead makes. Visitors reach Cloudflare first; set Cloudflare's SSL/TLS mode to Full (strict).">
							{i.foreign ? (
								<span className="text-muted-foreground">Stackstead did not make the record for {x.host}, so it leaves it alone.</span>
							) : (
								<Switch aria-label="Proxied through Cloudflare" checked={proxied} onCheckedChange={setProxied} />
							)}
						</Row>
					)}
				</Rows>
			</div>
			<SheetFooter>
				<Button
					disabled={!prefixOk || !authOk}
					onClick={() => {
						setDomx(wsId, x.host, x.dns, (d) => {
							d.forceHttps = force
							d.wwwToBare = www
							d.auth = authOn ? { user: user.trim(), set: true } : null
							d.prefix = prefix
							d.proxied = proxied
						})
						update((w) => {
							w.activity.unshift({ t: 'now', day: 'Today', actor: 'user', who: 'Kingsley', what: `changed the options for ${x.host}${authOn ? ' (password protected)' : ''}`, target: x.svc })
						})
						toast.success(authOn ? `Saved. ${x.host} and the app's temporary address now ask for a password.` : `Saved the options for ${x.host}.`)
						close()
					}}
				>
					Save
				</Button>
				<Button variant="ghost" onClick={close}>
					Cancel
				</Button>
			</SheetFooter>
		</>
	)
}

/** Every app's temporary address on its server's IP, for testing. */
export function TempAddresses() {
	const { ws, wsId, server } = useApp()
	const p = useP2()
	const apps = ws.services.filter((s) => s.kind === 'app')
	const locked = (id: string) => ws.domains.some((d) => d.svc === id && domx(p, wsId, d.host, d.dns).auth?.set)
	return (
		<Panel className="mt-5" title="Temporary addresses" pad={false} hint="Every app gets one on its server's IP address, for testing before your own domain points here. Each has its own HTTPS certificate.">
			{apps.length ? (
				<div className="overflow-x-auto">
					<SimpleTable
						rows={apps}
						cols={[
							{
								h: 'Address',
								cell: (s) => {
									const t = tempAddress(s, server(s.server))
									return t ? (
										<span className="inline-flex flex-wrap items-center gap-1.5">
											<span className="font-mono text-[12px]">{t}</span> <Tag>for testing</Tag>
										</span>
									) : (
										<span className="text-[12px] text-muted-foreground">Appears once the server's helper connects.</span>
									)
								},
							},
							{
								h: 'App',
								cell: (s) => (
									<span className="whitespace-nowrap">
										<A to={`#/service/${s.id}`}>{s.name}</A> <Tag>{s.env}</Tag>
									</span>
								),
							},
							{
								h: 'Access',
								cell: (s) =>
									locked(s.id) ? (
										<span className="inline-flex items-center gap-1 text-[12px]">
											<KeyRoundIcon className="size-3.5" /> Same password as its domain
										</span>
									) : (
										<span className="text-[12px] text-muted-foreground">Open</span>
									),
							},
							{
								h: <span className="sr-only">Copy</span>,
								className: 'text-right',
								cell: (s) => {
									const t = tempAddress(s, server(s.server))
									return t ? (
										<Button variant="ghost" size="icon-xs" aria-label={`Copy ${t}`} onClick={() => copy(`https://${t}`)}>
											<CopyIcon />
										</Button>
									) : (
										''
									)
								},
							},
						]}
					/>
				</div>
			) : (
				<EmptyState icon="ph-link" title="No apps yet" text="Each app you add gets a temporary address here straight away, for testing." />
			)}
		</Panel>
	)
}

/** The workspace app domain: every app gets an address under it (needs Cloudflare). */
export function AppDomainPanel() {
	const { wsId, update } = useApp()
	const p = useP2()
	const cf = !!p.cloudflare[wsId]
	const cur = p.appDomain[wsId] ?? ''
	const [v, setV] = useState(cur)
	const h = v.trim().toLowerCase()
	const ok = /^([a-z0-9-]+\.)+[a-z]{2,}$/.test(h)
	const zoneOk = CF_ZONES.some((z) => h === z || h.endsWith(`.${z}`))
	return (
		<Panel className="mt-5" title="App domain" hint="Optional. Instead of a temporary address, every app gets a name under a domain of yours.">
			{!cf ? (
				<div className="flex flex-wrap items-center justify-between gap-3 text-[13px]">
					<p className="text-muted-foreground">Needs Cloudflare: the wildcard certificate is issued through DNS. Connect it first.</p>
					<Button
						size="sm"
						variant="outline"
						onClick={() => {
							setP2((s) => {
								s.cloudflare[wsId] = true
							})
							toast.success(`Cloudflare connected (demo). Zones: ${CF_ZONES.join(', ')}.`)
						}}
					>
						Connect Cloudflare
					</Button>
				</div>
			) : (
				<div className="space-y-2 text-[13px]">
					<div className="flex flex-wrap items-center gap-2">
						<Input aria-label="App domain" value={v} onChange={(e) => setV(e.target.value)} placeholder="apps.example.com" className="w-72 font-mono" autoComplete="off" />
						<Button
							size="sm"
							disabled={!ok || !zoneOk || h === cur}
							onClick={() => {
								setP2((s) => {
									s.appDomain[wsId] = h
								})
								update((w) => {
									w.activity.unshift({ t: 'now', day: 'Today', actor: 'user', who: 'Kingsley', what: `set the app domain to ${h}`, target: 'domains' })
								})
								toast.success(`Apps get addresses under ${h}. The wildcard certificate is being issued through DNS.`)
							}}
						>
							Save
						</Button>
						{cur && (
							<Button
								size="sm"
								variant="ghost"
								onClick={() => {
									setP2((s) => {
										delete s.appDomain[wsId]
									})
									setV('')
									toast('Removed. Apps keep their temporary addresses.')
								}}
							>
								Remove
							</Button>
						)}
					</div>
					{ok && !zoneOk && <p className="text-[12px] text-destructive">{h} is not in your Cloudflare account. Zones: {CF_ZONES.join(', ')}.</p>}
					{cur ? (
						<p>
							Apps get addresses under <span className="font-mono">{cur}</span>, for example <span className="font-mono">web.{cur}</span>, with one wildcard certificate.
						</p>
					) : (
						<Hint>For example apps.example.com: apps get web.apps.example.com and so on, with one wildcard certificate.</Hint>
					)}
				</div>
			)}
		</Panel>
	)
}
