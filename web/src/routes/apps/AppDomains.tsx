// An app's domains, v6 (redesign/v6 apps.js tabDomains): a lead line, then one
// line per address of the app's web parts in the environment (a lock, the
// host, what it is and when its certificate renews, and its upload limit),
// then "Add your own domain". The www redirect, Cloudflare proxying, a path
// prefix and a password are under More options when adding a domain.
import { useQueries } from '@tanstack/react-query'
import { LockIcon, LockOpenIcon } from 'lucide-react'
import { type ReactNode, useState } from 'react'
import { toast } from 'sonner'
import { api } from '@/api/client'
import { FormError } from '@/auth/layout'
import { Confirm, Pick } from '@/components/confirm'
import { InfoHint } from '@/components/hint'
import { Seg } from '@/components/seg'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Spinner } from '@/components/ui/spinner'
import { uploadWords } from '@/routes/apps/part/settings/Domains'
import { type Address, addressesQuery, wsPath } from '@/routes/services/queries'
import { atLeast, useCurrentWorkspace } from '@/workspace'

type Own = Extract<Address, { kind: 'own' }>

/** A part of the app that may have addresses: its id, name and whether it answers the internet. */
export type DomainPart = { id: string; name: string; public: boolean }

const MB = 1024 * 1024
/** The limits drawn in v6; 0 is the standard 100 MB. */
const LIMITS = [10 * MB, 40 * MB, 0, 1024 * MB]

/** Certificates are renewed 30 days before they run out (internal/domains RenewBefore). */
const RENEW_DAYS = 30

/** What an address is and where its certificate stands, in one sentence. */
export function addressLine(a: Address, now = Date.now()): string {
	if (a.kind !== 'own') {
		if (a.note === 'for testing') return 'Its temporary address, for testing.'
		// Why the app-domain address is not used (its record is not Stackstead's).
		return a.note ? `Its temporary address. ${a.note}` : 'Its temporary address.'
	}
	const base = a.wwwRedirect ? `Your domain, www.${a.host} sends visitors here.` : 'Your domain.'
	// Why Stackstead left its record in Cloudflare alone, said first (#1245).
	const what = a.note ? `${base} ${a.note}` : base
	if (a.dns.state !== 'points-here' && a.dns.state !== 'proxied-cloudflare')
		return a.note ? what : `${what} ${a.dns.fix ?? 'Its DNS does not point here yet.'}`
	if (a.cert?.lastError) return `${what} The certificate was not issued: ${a.cert.lastError}`
	if (!a.cert?.notAfter) return `${what} The certificate is being issued.`
	const left = Math.round((Date.parse(a.cert.notAfter) - now) / 86_400_000)
	if (left < 0) return `${what} The certificate ran out.`
	const renews = left - RENEW_DAYS
	return renews > 0
		? `${what} Certificate renews in ${renews} day${renews === 1 ? '' : 's'}.`
		: `${what} The certificate is being renewed.`
}

/** Whether visitors reach the address over a working certificate. */
function secure(a: Address): boolean {
	if (a.kind !== 'own') return true
	return !!a.cert?.notAfter && !a.cert.lastError && Date.parse(a.cert.notAfter) > Date.now()
}

/** The app's addresses in one list, with a way to add a domain. */
export function AppDomains({ parts }: { parts: DomainPart[] }) {
	const w = useCurrentWorkspace()
	const admin = atLeast(w.role, 'admin')
	const results = useQueries({ queries: parts.map((p) => addressesQuery(w.id, p.id)) })
	const web = parts.filter((p) => p.public)
	const [to, setTo] = useState('')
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

	if (results.some((r) => r.isPending)) return <p className="text-ink-2">Reading the addresses…</p>
	const rows = parts.flatMap((p, i) => (results[i].data ?? []).map((a: Address) => ({ part: p, address: a })))
	if (web.length === 0 && rows.length === 0)
		return (
			<p className="py-9 text-center text-ink-3">
				It has no part reached from the internet, so it has no address.
			</p>
		)
	const target = web.find((p) => p.id === to) ?? web[0]

	const setLimit = async (a: Own, bytes: number) => {
		try {
			await api(`${wsPath(w.id)}/domains/${a.id}/upload-limit`, { method: 'PUT', body: { bytes } })
			toast.success(`Uploads to ${a.host} may now be up to ${uploadWords(bytes)}.`)
			await Promise.all(results.map((r) => r.refetch()))
		} catch (e) {
			toast.error(e instanceof Error ? e.message : 'The upload limit was not changed. Try again.')
		}
	}

	const add = async () => {
		if (!target) return
		setBusy(true)
		setError('')
		try {
			const r = await api<{ host: string }>(`${wsPath(w.id)}/services/${target.id}/domains`, {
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
			await Promise.all(results.map((x) => x.refetch()))
		} catch (e) {
			setError(e instanceof Error ? e.message : 'The domain was not added. Try again.')
		} finally {
			setBusy(false)
		}
	}

	return (
		<div>
			<p className="text-ink-3">
				Each address reaches {web.length === 1 ? web[0].name : 'one part'} over HTTPS. Certificates are issued
				and renewed by themselves. The upload limit is per address, enforced by Stackstead’s proxy.
			</p>
			<ul className="mt-3.5 divide-y divide-line">
				{rows.map(({ part, address: a }) => {
					const Lock = secure(a) ? LockIcon : LockOpenIcon
					const bytes = a.kind === 'own' ? (a.maxBodyBytes ?? 0) : 0
					const limits = LIMITS.includes(bytes)
						? LIMITS
						: [...LIMITS, bytes].sort((x, y) => (x || 100 * MB) - (y || 100 * MB))
					return (
						<li
							key={a.kind === 'own' ? a.id : a.host}
							className="flex min-h-13 flex-wrap items-center gap-3.5 py-2.5"
						>
							<Lock aria-hidden className={`size-4 shrink-0 ${secure(a) ? 'text-ok' : 'text-warn'}`} />
							<div className="min-w-50 flex-1">
								<p className="font-semibold break-all">{a.host}</p>
								<p className="text-note text-ink-3">
									{addressLine(a)}
									{web.length > 1 ? ` Reaches ${part.name}.` : ''}
								</p>
							</div>
							{a.kind === 'own' && (
								<div className="flex flex-wrap items-center gap-2">
									<span className="inline-flex items-center gap-1 text-note text-ink-3">
										Uploads up to
										<InfoHint text="The largest request a visitor can send to this address." />
									</span>
									{admin ? (
										<Seg
											small
											label={`Largest upload to ${a.host}`}
											value={String(bytes)}
											options={limits.map((b) => [String(b), uploadWords(b)])}
											onChange={(v) => void setLimit(a, Number(v))}
										/>
									) : (
										<span className="text-note">{uploadWords(bytes)}</span>
									)}
									{admin && (
										<Button
											size="xs"
											variant="ghost"
											aria-label={`Remove ${a.host}`}
											onClick={() => setRemoving(a)}
										>
											Remove
										</Button>
									)}
								</div>
							)}
						</li>
					)
				})}
			</ul>

			{target && (
				<section className="mt-7.5">
					<h2 className="flex items-center gap-1.75 text-h2 font-semibold tracking-h2">
						Add your own domain
					</h2>
					{admin ? (
						<form
							className="mt-2.5 flex flex-wrap gap-2"
							onSubmit={(e) => {
								e.preventDefault()
								if (host.trim()) void add()
							}}
						>
							{web.length > 1 && (
								<Pick
									label="The part it reaches"
									value={target.id}
									onChange={setTo}
									options={web.map((p) => [p.id, p.name])}
								/>
							)}
							<Input
								aria-label="Your domain"
								className="max-w-85"
								placeholder="app.example.com"
								value={host}
								onChange={(e) => setHost(e.target.value)}
							/>
							<Button type="submit" variant="outline" disabled={busy || !host.trim()}>
								{busy && <Spinner data-icon="inline-start" />}
								Add
							</Button>
							<div className="w-full">
								<Button
									type="button"
									variant="link"
									size="sm"
									className="h-auto p-0 text-note"
									aria-expanded={more}
									onClick={() => setMore((m) => !m)}
								>
									{more ? 'Fewer options' : 'More options'}
								</Button>
							</div>
							{more && (
								<div className="grid w-full max-w-130 gap-3 rounded-lg border border-line p-3 text-ui">
									<Check id="dom-www" on={www} set={setWww}>
										Also answer on www and redirect it
									</Check>
									<Check id="dom-proxied" on={proxied} set={setProxied}>
										Proxied through Cloudflare (when Stackstead makes the DNS record)
									</Check>
									<Check id="dom-https" on={https} set={setHttps}>
										Send visitors from http to https (on by default)
									</Check>
									<div className="grid gap-1">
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
											Leave empty to serve the whole domain. With /api, only addresses under /api reach the
											app.
										</p>
									</div>
									<div className="grid gap-1">
										<p className="font-medium">Password</p>
										<div className="flex flex-wrap gap-2">
											<Input
												aria-label="User name"
												className="h-8 w-40 text-ui"
												placeholder="User name"
												autoComplete="off"
												value={user}
												onChange={(e) => setUser(e.target.value)}
											/>
											<Input
												aria-label="Password"
												type="password"
												className="h-8 w-56 text-ui"
												placeholder="At least 12 characters"
												autoComplete="new-password"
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
						<p className="mt-2.5 text-note text-ink-3">Only owners and admins add or remove domains.</p>
					)}
				</section>
			)}

			<Confirm
				open={!!removing}
				onOpenChange={(o) => !o && setRemoving(null)}
				title={`Remove ${removing?.host ?? 'the domain'}?`}
				desc="Visitors using this address stop reaching the app at once. Its DNS record and the app are not touched; you can add the domain again later."
				action="Remove domain"
				onConfirm={async () => {
					if (!removing) return
					await api(`${wsPath(w.id)}/domains/${removing.id}`, { method: 'DELETE' })
					toast(`Removed ${removing.host}.`)
					await Promise.all(results.map((r) => r.refetch()))
				}}
			/>
		</div>
	)
}

/** A checkbox with its sentence. */
function Check({
	id,
	on,
	set,
	children,
}: {
	id: string
	on: boolean
	set: (v: boolean) => void
	children: ReactNode
}) {
	return (
		<div className="flex items-center gap-2">
			<Checkbox id={id} checked={on} onCheckedChange={(c) => set(!!c)} />
			<Label htmlFor={id} className="text-ui font-normal">
				{children}
			</Label>
		</div>
	)
}
