// Domains & HTTPS (demo v2's infra.js): every address, its DNS and its
// certificate; "Fix DNS" shows the exact record to add; "Add domain" picks a
// service and shows the record before adding.
import { CopyIcon, PlugIcon, PlusIcon, Settings2Icon } from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import { A, EmptyState, Facts, Hint, PageHeader, Panel, SimpleTable, Status } from '../../components/kit'
import type { Domain } from '../../data/types'
import { useApp } from '../../state'
import { Choice, copy } from './common'
import { AppDomainPanel, CertCell, DnsCell, dnsSentence, DomainSettingsSheet, OptionTags, TempAddresses, useDns } from './domain-phase2'
import { CF_ZONES, inCloudflare, setDomx, useP2 } from './phase2'

/** The DNS records a host needs to reach a service's server. */
function records(host: string, ip: string, ipv6: string): [string, string, string, string][] {
	const parts = host.split('.')
	const name = parts.length > 2 ? parts.slice(0, -2).join('.') : '@'
	const out: [string, string, string, string][] = []
	if (ip) out.push(['A', name, ip, '300'])
	if (ipv6) out.push(['AAAA', name, ipv6, '300'])
	return out
}

function RecordTable({ rows }: { rows: [string, string, string, string][] }) {
	return (
		<div className="overflow-x-auto rounded-md border">
			<SimpleTable
				rows={rows}
				empty="The server's address is not known yet. It appears once its helper connects."
				cols={[
					{ h: 'Type', cell: (r) => r[0] },
					{ h: 'Name', cell: (r) => <span className="font-mono">{r[1]}</span> },
					{ h: 'Value', cell: (r) => <span className="font-mono break-all">{r[2]}</span> },
					{ h: 'TTL', cell: (r) => r[3] },
					{
						h: <span className="sr-only">Copy</span>,
						cell: (r) => (
							<Button variant="ghost" size="icon-xs" aria-label={`Copy ${r[2]}`} onClick={() => copy(r[2])}>
								<CopyIcon />
							</Button>
						),
					},
				]}
			/>
		</div>
	)
}

export function DomainsPage() {
	const { ws, svc, server, update, wsId } = useApp()
	const p2 = useP2()
	const dnsOf = useDns()
	const d = ws.domains
	const [fix, setFix] = useState<Domain | null>(null)
	const [opts, setOpts] = useState<Domain | null>(null)
	const [adding, setAdding] = useState(false)
	const wrong = d.filter((x) => x.dns !== 'ok')
	const valid = d.filter((x) => x.expires)
	const soonest = valid.length ? Math.min(...valid.map((x) => x.expires as number)) : null
	const target = (x: Domain) => {
		const s = svc(x.svc)
		const srv = s ? server(s.server) : undefined
		return { s, srv }
	}
	const fixT = fix ? target(fix) : null
	const fixI = fix ? dnsOf(fix) : null
	return (
		<>
			<PageHeader
				title="Domains & HTTPS"
				desc="Every address that reaches your services. Certificates are issued and renewed automatically; this page tells you when DNS needs your help."
				status={
					d.length
						? {
								tone: wrong.length ? 'warn' : 'ok',
								word: wrong.length ? `${wrong.length} need${wrong.length === 1 ? 's' : ''} DNS` : 'All secure',
								sentence: wrong.length ? (
									<>
										{d.length - wrong.length} of {d.length} addresses point here and have HTTPS.{' '}
										{wrong.map((x, i) => (
											<span key={x.host}>
												{i > 0 && ', '}
												<span className="font-mono text-[12px]">{x.host}</span>
											</span>
										))}{' '}
										{wrong.length === 1 ? 'does' : 'do'} not point here yet, so no certificate can be issued.
									</>
								) : (
									<>
										All {d.length} address{d.length === 1 ? '' : 'es'} point here and have HTTPS. {soonest != null && `The next renewal is in ${soonest} days, automatically.`}
									</>
								),
							}
						: undefined
				}
				actions={
					<>
						<Button
							size="sm"
							variant="outline"
							onClick={() =>
								toast(
									p2.cloudflare[wsId]
										? `Cloudflare is connected (${CF_ZONES.join(', ')}). Records in those zones are made for you and marked managed by Stackstead.`
										: 'Connect Cloudflare, Route 53, Porkbun or others under Settings, DNS providers, and records are created for you.',
								)
							}
						>
							<PlugIcon data-icon="inline-start" />
							Connect DNS provider
						</Button>
						<Button size="sm" onClick={() => setAdding(true)}>
							<PlusIcon data-icon="inline-start" />
							Add domain
						</Button>
					</>
				}
			/>
			<Facts
				items={[
					['Domains', String(d.length)],
					['DNS correct', `${d.length - wrong.length} / ${d.length}`],
					['Certificates valid', String(valid.length)],
					['Renewing soonest', soonest != null ? `${soonest} days (auto)` : 'n/a'],
					['DNS provider', p2.cloudflare[wsId] ? `Cloudflare, ${CF_ZONES.length} zones` : 'None connected'],
				]}
			/>
			<Panel className="mt-5" pad={false}>
				{d.length ? (
					<div className="overflow-x-auto">
						<SimpleTable
							rows={d}
							cols={[
								{ h: 'Address', cell: (x) => <span className="font-mono text-[12px]">{x.host}</span> },
								{ h: 'Service', cell: (x) => (svc(x.svc) ? <A to={`#/service/${x.svc}`}>{svc(x.svc)?.name}</A> : <span className="text-muted-foreground">{x.svc}</span>) },
								{ h: 'What DNS says', cell: (x) => <DnsCell x={x} /> },
								{ h: 'Certificate', cell: (x) => <CertCell x={x} /> },
								{ h: 'Redirect', cell: (x) => (x.redirect ? <span className="text-[12px]">{x.redirect}</span> : '') },
								{ h: 'Options', cell: (x) => <OptionTags x={x} /> },
								{
									h: <span className="sr-only">Actions</span>,
									className: 'text-right',
									cell: (x) => (
										<span className="inline-flex gap-1">
											{x.dns !== 'ok' && (
												<Button size="sm" variant="outline" onClick={() => setFix(x)}>
													Fix DNS
												</Button>
											)}
											<Button size="icon-sm" variant="ghost" aria-label={`Options for ${x.host}`} onClick={() => setOpts(x)}>
												<Settings2Icon />
											</Button>
										</span>
									),
								},
							]}
						/>
					</div>
				) : (
					<EmptyState
						icon="ph-globe"
						title="No domains yet"
						text="Every service gets a free address on its server's wildcard domain. Add your own domain and HTTPS is issued automatically once DNS points here."
						action={
							<Button size="sm" onClick={() => setAdding(true)}>
								<PlusIcon data-icon="inline-start" />
								Add domain
							</Button>
						}
					/>
				)}
			</Panel>

			<TempAddresses />
			<AppDomainPanel />
			<DomainSettingsSheet x={opts} onOpenChange={(o) => !o && setOpts(null)} />

			<Dialog open={fix != null} onOpenChange={(o) => !o && setFix(null)}>
				<DialogContent className="sm:max-w-xl">
					{fix && fixT && fixI && (
						<>
							<DialogHeader>
								<DialogTitle>Point {fix.host} here</DialogTitle>
								<DialogDescription>Add or change this record at your domain provider. HTTPS is issued automatically once it resolves.</DialogDescription>
							</DialogHeader>
							{dnsSentence(fix, fixI) && <p className="text-[13px]">{dnsSentence(fix, fixI)}</p>}
							<RecordTable rows={records(fix.host, fixT.srv?.ip ?? '', fixT.srv?.ipv6 ?? '')} />
							<Hint>Using Cloudflare? Connect it under Settings, DNS providers and Stackstead will create these records for you.</Hint>
							<p className="flex flex-wrap items-center gap-2 text-[13px]">
								Current answer:{' '}
								{fixI.kind === 'missing' ? (
									<Status tone="idle">no record</Status>
								) : (
									<>
										<span className="font-mono">{fixI.answer}</span> <Status tone="err">not pointing here</Status>
									</>
								)}
							</p>
							<DialogFooter>
								<Button
									variant="outline"
									onClick={() =>
										toast(fixI.kind === 'missing' ? `Checked again: no record for ${fix.host} yet. DNS changes can take up to an hour.` : `Checked again: still ${fixI.answer}. DNS changes can take up to an hour.`)
									}
								>
									Check again
								</Button>
								<Button onClick={() => setFix(null)}>Done</Button>
							</DialogFooter>
						</>
					)}
				</DialogContent>
			</Dialog>

			<Dialog open={adding} onOpenChange={setAdding}>
				<DialogContent className="sm:max-w-xl">
					{adding && (
						<AddDomain
							close={() => setAdding(false)}
							onAdd={(dom) => {
								update((w) => {
									w.domains.push(dom)
									w.activity.unshift({ t: 'now', day: 'Today', actor: 'user', who: 'Kingsley', what: `added the domain ${dom.host}`, target: dom.svc })
								})
								toast.success(`Added ${dom.host}. HTTPS is issued once its DNS points here.`)
							}}
						/>
					)}
				</DialogContent>
			</Dialog>
		</>
	)
}

function AddDomain({ close, onAdd }: { close: () => void; onAdd: (d: Domain) => void }) {
	const { ws, server, wsId } = useApp()
	const p2 = useP2()
	const [proxied, setProxied] = useState(false)
	const apps = ws.services.filter((s) => s.kind === 'app')
	const [svcId, setSvcId] = useState(apps[0]?.id ?? '')
	const [host, setHost] = useState('')
	const s = apps.find((x) => x.id === svcId)
	const srv = s ? server(s.server) : undefined
	const h = host.trim().toLowerCase().replace(/^https?:\/\//, '').replace(/\/.*$/, '')
	const ok = /^([a-z0-9-]+\.)+[a-z]{2,}$/.test(h)
	const taken = ws.domains.some((x) => x.host === h)
	const cf = ok && inCloudflare(p2, wsId, h)
	if (!apps.length)
		return (
			<>
				<DialogHeader>
					<DialogTitle>Add domain</DialogTitle>
					<DialogDescription>Add an app first. A domain always points to an app.</DialogDescription>
				</DialogHeader>
				<DialogFooter>
					<Button onClick={close}>Close</Button>
				</DialogFooter>
			</>
		)
	return (
		<>
			<DialogHeader>
				<DialogTitle>Add domain</DialogTitle>
				<DialogDescription>Pick a service, enter the address, and add the DNS record shown at your domain provider.</DialogDescription>
			</DialogHeader>
			<div className="space-y-3 text-[13px]">
				<div>
					<p className="mb-1 font-medium">Service</p>
					<Choice label="Service" value={svcId} onChange={setSvcId} options={apps.map((a) => [a.id, `${a.name} (${a.env})`])} />
				</div>
				<div>
					<label htmlFor="dom-host" className="mb-1 block font-medium">
						Address
					</label>
					<Input id="dom-host" value={host} onChange={(e) => setHost(e.target.value)} placeholder="shop.example.com" className="font-mono" autoComplete="off" aria-invalid={taken || undefined} />
					{taken && <p className="mt-1 text-[12px] text-destructive">{h} is already added.</p>}
				</div>
				{ok && !taken && !cf && (
					<div className="space-y-2">
						<p className="font-medium">Add this record at your domain provider</p>
						<RecordTable rows={records(h, srv?.ip ?? '', srv?.ipv6 ?? '')} />
					</div>
				)}
				{ok && !taken && cf && (
					<div className="space-y-2">
						<p className="font-medium">Stackstead makes this record in Cloudflare for you</p>
						<RecordTable rows={records(h, srv?.ip ?? '', srv?.ipv6 ?? '')} />
						<label className="flex items-center gap-2">
							<Switch aria-label="Proxied through Cloudflare" checked={proxied} onCheckedChange={setProxied} />
							Proxied through Cloudflare
						</label>
						<Hint>
							The record is marked managed by Stackstead. If {h} already has a record Stackstead did not make, it is left alone and you point it here yourself. The certificate is issued through DNS (Cloudflare).
						</Hint>
					</div>
				)}
			</div>
			<DialogFooter>
				<Button variant="ghost" onClick={close}>
					Cancel
				</Button>
				<Button
					disabled={!ok || taken || !s}
					onClick={() => {
						if (cf)
							setDomx(wsId, h, 'ok', (x) => {
								x.proxied = proxied
							})
						onAdd({ host: h, svc: svcId, dns: cf ? 'ok' : 'none', cert: cf ? "Let's Encrypt" : 'Waiting for DNS', expires: null, redirect: null })
						close()
					}}
				>
					Add domain
				</Button>
			</DialogFooter>
		</>
	)
}
