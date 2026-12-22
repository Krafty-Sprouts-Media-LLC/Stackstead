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
import { Confirm, Pick } from '@/components/confirm'
import { SecretInput } from '@/components/secret-input'
import { Section } from '@/components/section'
import { Table } from '@/components/table'
import { Tag } from '@/components/tag'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Skeleton } from '@/components/ui/skeleton'
import { Spinner } from '@/components/ui/spinner'
import { CertStatus, DnsStatus } from '@/routes/apps/part/settings/words'
import { type Address, addressesQuery, wsPath } from '@/routes/services/queries'
import { atLeast, useCurrentWorkspace } from '@/workspace'

type Own = Extract<Address, { kind: 'own' }>

/** The domains section of the settings tab. */
export function DomainsSection({ s }: { s: Service }) {
	const w = useCurrentWorkspace()
	const admin = atLeast(w.role, 'admin')
	const q = useQuery(addressesQuery(w.id, s.id))
	const [host, setHost] = useState('')
	const [www, setWww] = useState(false)
	const [proxied, setProxied] = useState(false)
	const [more, setMore] = useState(false)
	const [https, setHttps] = useState(true)
	const [prefix, setPrefix] = useState('')
	const [user, setUser] = useState('')
	const [pass, setPass] = useState('')
	const [busy, setBusy] = useState(false)
	const [error, setError] = useState('')
	const [removing, setRemoving] = useState<Own | null>(null)

	// An address's upload limit applies at once, like any domain change (#726).
	const setLimit = async (a: Own, bytes: number) => {
		try {
			await api(`${wsPath(w.id)}/domains/${a.id}/upload-limit`, { method: 'PUT', body: { bytes } })
			toast.success(`Uploads to ${a.host} may now be up to ${uploadWords(bytes)}.`)
			await q.refetch()
		} catch (e) {
			toast.error(e instanceof Error ? e.message : 'The upload limit was not changed. Try again.')
		}
	}

	const add = async () => {
		setBusy(true)
		setError('')
		try {
			const r = await api<{ host: string }>(`${wsPath(w.id)}/services/${s.id}/domains`, {
				method: 'POST',
				body: {
					host: host.trim(),
					wwwRedirect: www,
					proxied,
					forceHttps: https,
					...(prefix.trim() ? { pathPrefix: prefix.trim() } : {}),
					...(user.trim() ? { basicAuth: { username: user.trim(), password: pass } } : {}),
				},
			})
			toast.success(`Added ${r.host}. HTTPS is set up as soon as its DNS points here.`)
			setHost('')
			setPrefix('')
			setUser('')
			setPass('')
			await q.refetch()
		} catch (e) {
			setError(e instanceof Error ? e.message : 'The domain was not added. Try again.')
		} finally {
			setBusy(false)
		}
	}

	return (
		<Section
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
					<Table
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
										<span className="font-mono text-note">{a.host}</span>
										{a.kind === 'own' && a.note && (
											<span className="block max-w-105 text-note text-ink-3">{a.note}</span>
										)}
										{a.kind === 'own' && a.dns.fix && (
											<span className="block max-w-105 text-note text-ink-3">{a.dns.fix}</span>
										)}
										{a.kind !== 'own' && a.note !== 'for testing' && (
											<span className="block max-w-105 text-note text-ink-3">{a.note}</span>
										)}
										{a.kind === 'own' && a.cert?.lastError && (
											<span className="block max-w-105 text-note text-ink-3">HTTPS: {a.cert.lastError}</span>
										)}
									</>
								),
							},
							{
								id: 'k',
								h: 'Kind',
								cell: (a) =>
									a.kind === 'own' ? (
										<Tag>Own domain</Tag>
									) : (
										<Tag>{a.note === 'for testing' ? 'Temporary, for testing' : 'Temporary'}</Tag>
									),
							},
							{
								id: 'dns',
								h: 'DNS',
								cell: (a) =>
									a.kind === 'own' ? (
										<DnsStatus dns={a.dns} />
									) : (
										<span className="text-ink-3">Automatic</span>
									),
							},
							{
								id: 'tls',
								h: 'HTTPS',
								cell: (a) =>
									a.kind === 'own' ? (
										<CertStatus cert={a.cert} dns={a.dns} />
									) : (
										<span className="text-ink-3">Automatic</span>
									),
							},
							{
								id: 'up',
								h: 'Uploads',
								cell: (a) =>
									a.kind !== 'own' ? (
										<span className="text-ink-3">Up to 100 MB</span>
									) : admin ? (
										<Pick
											label={`Largest upload to ${a.host}`}
											value={String(a.maxBodyBytes ?? 0)}
											onChange={(v) => void setLimit(a, Number(v))}
											options={uploadOptions(a.maxBodyBytes ?? 0)}
										/>
									) : (
										<span>Up to {uploadWords(a.maxBodyBytes ?? 0)}</span>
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
							className="h-8 w-72 text-ui"
							placeholder="shop.example.com"
							value={host}
							onChange={(e) => setHost(e.target.value)}
						/>
						<Button type="submit" variant="outline" size="sm" className="h-8" disabled={busy || !host.trim()}>
							{busy && <Spinner data-icon="inline-start" />}
							Add domain
						</Button>
					</div>
					<div className="flex flex-wrap gap-4 text-ui">
						<div className="flex items-center gap-2">
							<Checkbox id="dom-www" checked={www} onCheckedChange={(c) => setWww(!!c)} />
							<Label htmlFor="dom-www" className="text-ui font-normal">
								Also answer on www and redirect it
							</Label>
						</div>
						<div className="flex items-center gap-2">
							<Checkbox id="dom-proxied" checked={proxied} onCheckedChange={(c) => setProxied(!!c)} />
							<Label htmlFor="dom-proxied" className="text-ui font-normal">
								Proxied through Cloudflare (when Stackstead makes the DNS record)
							</Label>
						</div>
						{www && (
							<p className="basis-full text-note text-ink-3">
								Stackstead does not check www{host.trim() ? `.${host.trim()}` : ''} against the dashboard’s
								own address. Stackstead makes the www record wherever the app runs, so this matters when the
								app is on the control server’s machine: make sure the dashboard does not use that address.
							</p>
						)}
						<Button
							type="button"
							variant="link"
							size="sm"
							className="h-auto p-0"
							onClick={() => setMore((m) => !m)}
						>
							{more ? 'Fewer options' : 'More options'}
						</Button>
					</div>
					{more && (
						<div className="space-y-3 rounded-md border p-3 text-ui">
							<div className="flex items-center gap-2">
								<Checkbox id="dom-https" checked={https} onCheckedChange={(c) => setHttps(!!c)} />
								<Label htmlFor="dom-https" className="text-ui font-normal">
									Send visitors from http to https (on by default)
								</Label>
							</div>
							<div className="space-y-1">
								<Label htmlFor="dom-prefix" className="text-ui">
									Only this path
								</Label>
								<Input
									id="dom-prefix"
									className="h-8 w-56 text-ui"
									placeholder="/api"
									value={prefix}
									onChange={(e) => setPrefix(e.target.value)}
								/>
								<p className="text-note text-ink-3">
									Leave empty to serve the whole domain. With /api, only addresses under /api reach this part,
									and another part of the app can have the rest of the domain.
								</p>
							</div>
							<div className="space-y-1">
								<p className="font-medium">Password</p>
								<div className="flex flex-wrap gap-2">
									<Label htmlFor="dom-user" className="sr-only">
										User name
									</Label>
									<Input
										id="dom-user"
										className="h-8 w-40 text-ui"
										placeholder="User name"
										autoComplete="off"
										value={user}
										onChange={(e) => setUser(e.target.value)}
									/>
									<Label htmlFor="dom-pass" className="sr-only">
										Password
									</Label>
									<SecretInput
										id="dom-pass"
										className="h-8 w-56 text-ui"
										placeholder="At least 12 characters"
										value={pass}
										onChange={(e) => setPass(e.target.value)}
									/>
								</div>
								<p className="text-note text-ink-3">
									Visitors are asked for this user name and password before they see the site. It also
									protects the app's temporary address. Leave empty for a public site.
								</p>
							</div>
						</div>
					)}
					<FormError>{error}</FormError>
				</form>
			) : (
				<p className="mt-3 text-note text-ink-3">Only owners and admins add or remove domains.</p>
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
		</Section>
	)
}

const MB = 1024 * 1024

/** "100 MB" (the standard, for 0), "250 MB", "2 GB". */
export function uploadWords(bytes: number): string {
	if (!bytes) return '100 MB'
	return bytes >= 1024 * MB && bytes % (1024 * MB) === 0
		? `${bytes / (1024 * MB)} GB`
		: `${Math.round(bytes / MB)} MB`
}

/** The upload limits offered, with the one set kept in the list. */
function uploadOptions(current: number): [string, string][] {
	const sizes = [0, 250 * MB, 500 * MB, 1024 * MB, 2048 * MB, 5120 * MB, 10240 * MB]
	return [...new Set([...sizes, current])]
		.sort((a, b) => a - b)
		.map((b) => [String(b), b ? `Up to ${uploadWords(b)}` : 'Up to 100 MB (standard)'])
}
