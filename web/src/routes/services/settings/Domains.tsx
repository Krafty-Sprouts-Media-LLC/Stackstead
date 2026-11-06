// Domains of a service (demo v4 service-settings DomainsSection): its
// temporary address and own domains, what DNS says about each, the HTTPS
// certificate's state, and whether Cloudflare proxies it. Owners and admins
// add and remove domains; the change reaches the server at once (domains
// are not staged).
import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { toast } from 'sonner'
import type { Service } from '@/api/apps'
import { api } from '@/api/client'
import { FormError } from '@/auth/layout'
import { Confirm } from '@/components/confirm'
import { Hint, Panel, SimpleTable, Tag } from '@/components/kit'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Skeleton } from '@/components/ui/skeleton'
import { Spinner } from '@/components/ui/spinner'
import { atLeast, useCurrentWorkspace } from '@/workspace'
import { type Address, addressesQuery, wsPath } from '../queries'
import { CertStatus, DnsStatus } from './words'

type Own = Extract<Address, { kind: 'own' }>

/** The domains section of the settings tab. */
export function DomainsSection({ s }: { s: Service }) {
	const w = useCurrentWorkspace()
	const admin = atLeast(w.role, 'admin')
	const q = useQuery(addressesQuery(w.id, s.id))
	const [host, setHost] = useState('')
	const [www, setWww] = useState(false)
	const [proxied, setProxied] = useState(false)
	const [busy, setBusy] = useState(false)
	const [error, setError] = useState('')
	const [removing, setRemoving] = useState<Own | null>(null)

	const add = async () => {
		setBusy(true)
		setError('')
		try {
			const r = await api<{ host: string }>(`${wsPath(w.id)}/services/${s.id}/domains`, {
				method: 'POST',
				body: { host: host.trim(), wwwRedirect: www, proxied },
			})
			toast.success(`Added ${r.host}. HTTPS is set up as soon as its DNS points here.`)
			setHost('')
			await q.refetch()
		} catch (e) {
			setError(e instanceof Error ? e.message : 'The domain was not added. Try again.')
		} finally {
			setBusy(false)
		}
	}

	return (
		<Panel
			id="set-domains"
			title="Domains"
			hint="Addresses that reach this service. Certificates are issued and renewed by themselves. Domain changes apply at once; they are not staged."
		>
			<div className="-mx-4 -mt-4 overflow-x-auto border-b">
				{q.isPending ? (
					<Skeleton className="m-4 h-12" role="status" aria-label="Loading domains" />
				) : q.isError ? (
					<div className="space-y-2 p-4">
						<FormError>{q.error.message}</FormError>
						<Button size="sm" variant="outline" onClick={() => q.refetch()}>
							Try again
						</Button>
					</div>
				) : (
					<SimpleTable
						rows={q.data}
						rowKey={(a) => a.host}
						empty={
							s.settings.port
								? 'No web address yet. Add a domain below.'
								: 'No web address. Set the port the app listens on (Network) to get a temporary address and add domains.'
						}
						cols={[
							{
								id: 'h',
								h: 'Address',
								cell: (a) => (
									<>
										<span className="font-mono text-[12px]">{a.host}</span>
										{a.kind === 'own' && a.dns.fix && (
											<span className="block max-w-[420px] text-[12px] text-muted-foreground">
												{a.dns.fix}
											</span>
										)}
										{a.kind === 'own' && a.cert?.lastError && (
											<span className="block max-w-[420px] text-[12px] text-muted-foreground">
												HTTPS: {a.cert.lastError}
											</span>
										)}
									</>
								),
							},
							{
								id: 'k',
								h: 'Kind',
								cell: (a) => (a.kind === 'own' ? <Tag>Own domain</Tag> : <Tag>Temporary, {a.note}</Tag>),
							},
							{
								id: 'dns',
								h: 'DNS',
								cell: (a) =>
									a.kind === 'own' ? (
										<DnsStatus dns={a.dns} />
									) : (
										<span className="text-muted-foreground">Automatic</span>
									),
							},
							{
								id: 'tls',
								h: 'HTTPS',
								cell: (a) =>
									a.kind === 'own' ? (
										<CertStatus cert={a.cert} dns={a.dns} />
									) : (
										<span className="text-muted-foreground">Automatic</span>
									),
							},
							{
								id: 'act',
								h: <span className="sr-only">Actions</span>,
								className: 'text-right',
								cell: (a) =>
									admin && a.kind === 'own' ? (
										<Button
											size="xs"
											variant="ghost"
											aria-label={`Remove ${a.host}`}
											onClick={() => setRemoving(a)}
										>
											Remove
										</Button>
									) : null,
							},
						]}
					/>
				)}
			</div>
			{admin ? (
				<form
					className="mt-3 space-y-2"
					onSubmit={(e) => {
						e.preventDefault()
						if (host.trim()) void add()
					}}
				>
					<div className="flex flex-wrap gap-2">
						<Input
							aria-label="New domain"
							className="h-8 w-72 text-[13px]"
							placeholder="shop.example.com"
							value={host}
							onChange={(e) => setHost(e.target.value)}
						/>
						<Button type="submit" variant="outline" size="sm" className="h-8" disabled={busy || !host.trim()}>
							{busy && <Spinner data-icon="inline-start" />}
							Add domain
						</Button>
					</div>
					<div className="flex flex-wrap gap-4 text-[13px]">
						<div className="flex items-center gap-2">
							<Checkbox id="dom-www" checked={www} onCheckedChange={(c) => setWww(!!c)} />
							<Label htmlFor="dom-www" className="text-[13px] font-normal">
								Also answer on www and redirect it
							</Label>
						</div>
						<div className="flex items-center gap-2">
							<Checkbox id="dom-proxied" checked={proxied} onCheckedChange={(c) => setProxied(!!c)} />
							<Label htmlFor="dom-proxied" className="text-[13px] font-normal">
								Proxied through Cloudflare (when Stackstead makes the DNS record)
							</Label>
						</div>
					</div>
					<FormError>{error}</FormError>
				</form>
			) : (
				<Hint className="mt-3">Only owners and admins add or remove domains.</Hint>
			)}
			<Confirm
				open={!!removing}
				onOpenChange={(o) => !o && setRemoving(null)}
				title={`Remove ${removing?.host ?? 'the domain'}?`}
				desc="Visitors using this address stop reaching the service at once. Its DNS record and the app are not touched; you can add the domain again later."
				action="Remove domain"
				onConfirm={async () => {
					if (!removing) return
					await api(`${wsPath(w.id)}/domains/${removing.id}`, { method: 'DELETE' })
					toast(`Removed ${removing.host}.`)
					await q.refetch()
				}}
			/>
		</Panel>
	)
}
