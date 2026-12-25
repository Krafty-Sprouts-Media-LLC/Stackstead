// An app's Addresses (redesign/v10-refresh refresh-tools.js routeCards10): a switch between the two,
// and the main address as a link at its right.
//   - Public addresses, "From the internet": the web part's addresses, the main one first and marked
//     Main, each with its routing, its certificate and its DNS; the add row on top, with "Make it the main
//     address"; while a new domain's DNS is not there yet, the record to add
//     in its own row; the largest upload and the certificate words under it.
//   - Private network, "Inside the server": each part's private address on the server's
//     network, who reaches it, and whether the internet can.
// Beyond the drawing (#1181): an address of an app with a password has the
// switch "No password on this address" in its menu.

import { useQueries } from '@tanstack/react-query'
import { type ReactNode, useEffect, useRef, useState } from 'react'
import type { MapPart } from '@/api/app-map'
import { api } from '@/api/client'
import { FormError } from '@/auth/layout'
import { Confirm } from '@/components/confirm'
import { copy } from '@/components/copy'
import { Cells, DataRow } from '@/components/data-row'
import { Glyph, type GlyphName } from '@/components/glyph'
import { InfoHint } from '@/components/hint'
import { SecretInput } from '@/components/secret-input'
import { Seg } from '@/components/seg'
import { say } from '@/components/toast7'
import { Button, buttonVariants } from '@/components/ui/button'
import { cn } from '@/lib/utils'
import { frontPart } from '@/routes/apps/app-state'
import { type Address, type AddressRole, addressListQuery, wsPath } from '@/routes/services/queries'
import { atLeast, useCurrentWorkspace } from '@/workspace'

const MB = 1024 * 1024

/** "100 MB" (the standard, for 0), "250 MB", "2 GB". */
export function uploadWords(bytes: number): string {
	if (!bytes) return '100 MB'
	return bytes >= 1024 * MB && bytes % (1024 * MB) === 0
		? `${bytes / (1024 * MB)} GB`
		: `${Math.round(bytes / MB)} MB`
}

/** The part of its host an address answers on, "/ingest", or "" for all of it (#2093). */
export const pathOf = (a: Address) => (a.kind === 'own' ? (a.pathPrefix ?? '') : '')

/** An address as people write it: its host and, when it is only a path of it, that path. */
export const fullName = (a: Address) => a.host + pathOf(a)

/** What was typed as an address: the host, and the path after it ("shop.example.com/api" gives "/api"). */
export function typedAddress(typed: string): { host: string; path: string } {
	const [, host = '', path = ''] =
		typed
			.trim()
			.replace(/^https?:\/\//i, '')
			.match(/^([^/?#]*)([^?#]*)/) ?? []
	return { host: host.toLowerCase(), path: cleanPath(path) }
}

/** A path as the server keeps it: one slash in front, none behind; "" for none. */
export function cleanPath(path: string): string {
	const p = path.trim().replace(/^\/+|\/+$/g, '')
	return p ? `/${p}` : ''
}

/** The other www name of a host: www.example.com for example.com, and the other way round. */
const otherName = (host: string) => (host.startsWith('www.') ? host.slice(4) : `www.${host}`)

/**
 * Whether a typed host is a site's own name (example.com, example.com.ng) or its www name, and not a
 * part of one such as app.example.com: only a site has visitors who type www (#2267). A guess for the
 * box's first state; the server knows every ending.
 */
export function isSiteName(host: string): boolean {
	const bare = host.replace(/^www\./, '')
	return /^[a-z0-9-]+\.([a-z]{2,}|(com|co|org|net|gov|edu|ac)\.[a-z]{2})$/.test(bare)
}

/** The limits drawn: 10 MB, 40 MB, 100 MB (the standard, sent as 0) and 1 GB. */
const LIMITS = [10 * MB, 40 * MB, 0, 1024 * MB]

/**
 * Why Stackstead left an address's DNS record in Cloudflare alone (#1245), in the server's words.
 * A temporary address's "for testing" is not such a note.
 */
export function dnsNote(a: Address): string | undefined {
	if (!a.note || a.note === 'for testing') return undefined
	return a.note
}

/** A part's icon (the v7 drawing partIcon), by what it does. */
const ICON: Record<MapPart['role'], GlyphName> = {
	web: 'globe',
	worker: 'cog',
	job: 'clock',
	database: 'database',
	cache: 'zap',
	search: 'search',
	files: 'files',
	proxy: 'proxy',
}

/** What a part is, in a few words, under its name. */
const WHAT: Record<MapPart['role'], string> = {
	web: 'Answers visitors',
	worker: 'Works in the background',
	job: 'Runs on a schedule',
	database: 'Run by Stackstead',
	cache: 'Run by Stackstead',
	search: 'Search',
	files: 'Files',
	proxy: 'In front of the app',
}

/**
 * A part's name on the app's network: its service name, which is the alias the helper gives its
 * containers (internal/deploys desired.go). Service names are already lowercase letters, digits
 * and dashes; anything else is made so, as a name on the network must be.
 */
export function privateName(name: string): string {
	return name
		.toLowerCase()
		.replace(/[^a-z0-9-]+/g, '-')
		.replace(/^-+|-+$/g, '')
}

/** One address with the part it reaches. */
type Line = { part: MapPart; a: Address }

const roleOf = (a: Address): AddressRole => a.role ?? 'main'

/** A certificate that failed or ran out: the warning tone, with its reason. */
export function httpsBad(a: Address, now = Date.now()): boolean {
	if (a.kind !== 'own') return false
	if (a.cert?.lastError) return true
	return !!a.cert?.notAfter && Date.parse(a.cert.notAfter) < now
}

/** Days until an address's certificate runs out, or its state in words (a failure with its reason). */
export function httpsWords(a: Address, now = Date.now()): string {
	if (a.kind !== 'own') return 'Renewed by itself'
	if (a.cert?.lastError) return `Not issued: ${a.cert.lastError}`
	if (!a.cert?.notAfter)
		return a.dns.state === 'points-here' || a.dns.state === 'proxied-cloudflare'
			? 'Being issued'
			: 'Waits for DNS'
	const left = Math.floor((Date.parse(a.cert.notAfter) - now) / 86_400_000)
	if (left < 0) return 'Ran out'
	return `${left} day${left === 1 ? '' : 's'} left`
}

/** What to say of a domain's other www name: it leads nowhere, or has no DNS yet. */
export function twinNote(t: { host: string; on: boolean; here: boolean; proxied: boolean }): string {
	if (!t.on) return t.here ? `${t.host} points here too, but leads nowhere.` : ''
	return t.here || t.proxied
		? ''
		: `${t.host} does not point to this server yet. Add the same DNS record for it.`
}

/** Whether an own domain's DNS sends visitors to this server. */
const pointsHere = (a: Address) =>
	a.kind !== 'own' || a.dns.state === 'points-here' || a.dns.state === 'proxied-cloudflare'

/** The words with the domain's name in bold, as drawn. */
function bold(words: string, host: string) {
	const i = words.indexOf(host)
	if (i < 0) return words
	return (
		<>
			{words.slice(0, i)}
			<b>{host}</b>
			{words.slice(i + host.length)}
		</>
	)
}

const WAITING = 'Checking every few seconds. It usually takes a minute or two; it can take an hour.'

/**
 * What the block under a new domain says (#858), from what the server says of it: the record to add
 * (or to change, when it points elsewhere) and its Copy, or that Stackstead makes it in Cloudflare, or
 * that the server's address is not known yet; and the wait line, which stops at a domain pointing elsewhere.
 */
export function waitWords(a: Address | undefined): {
	intro: string
	record: string | null
	copy: string | null
	line: { tone: 'wait' | 'found' | 'warn'; text: string }
} {
	if (a?.kind !== 'own') return { intro: '', record: null, copy: null, line: { tone: 'wait', text: WAITING } }
	const elsewhere = a.dns.state === 'elsewhere'
	const line = pointsHere(a)
		? { tone: 'found' as const, text: 'Found it. Issuing the certificate…' }
		: elsewhere
			? {
					tone: 'warn' as const,
					// The server names the records that are not its own, against every address it has.
					text: `${a.host} points to ${(a.dns.elsewhere?.length ? a.dns.elsewhere : a.dns.records).join(', ')}, not this server.`,
				}
			: { tone: 'wait' as const, text: WAITING }
	if (a.managed)
		return { intro: 'Stackstead makes this record in Cloudflare.', record: null, copy: null, line }
	// Nothing to add once the DNS sends visitors here (#2006).
	if (pointsHere(a))
		return {
			intro:
				a.dns.state === 'proxied-cloudflare'
					? // The proof over port 80 can fail behind the proxy; through DNS it does not (#2023).
						`${a.host} already goes through Cloudflare’s proxy: nothing to add. If the certificate is not made in a few minutes, connect its Cloudflare zone in Settings, General, or set its record to DNS only until it is.`
					: `${a.host}’s DNS already points to this server: nothing to add.`,
			record: null,
			copy: null,
			line,
		}
	if (!a.record)
		return {
			intro:
				a.recordWait === 'stackstead'
					? 'The app’s Stackstead address is not ready yet, so the record to add shows here once it is.'
					: 'The server’s address is not known yet, so the record to add shows here once it has connected.',
			record: null,
			copy: null,
			line,
		}
	const { type, value } = a.record
	const apex =
		type === 'A' || type === 'AAAA'
			? ` (a bare domain takes ${type === 'A' ? 'an A' : 'an AAAA'} record)`
			: ''
	return {
		intro: `${elsewhere ? 'Change' : 'Add'} this record where ${a.host}’s DNS is kept${apex}:`,
		record: `${a.host}  ${type}  ${value}`,
		copy: value,
		line,
	}
}

export function AppDomains({
	app,
	parts,
	server,
}: {
	app: string
	parts: MapPart[]
	/** The environment's server, by name. */
	server?: string
}) {
	const w = useCurrentWorkspace()
	const admin = atLeast(w.role, 'admin')
	// Removing a kept address stops links to it: the owner's call (#1370 review).
	const owner = atLeast(w.role, 'owner')
	const web = parts.filter((p) => p.kind === 'app' && p.public)
	const results = useQueries({ queries: web.map((p) => addressListQuery(w.id, p.id)) })
	const [host, setHost] = useState('')
	const [mainPick, setMakeMain] = useState<boolean | null>(null)
	// Which public part a new domain is for (#1983): web when there is one, as most
	// apps serve their site from it, else the first; chosen when there are several.
	const [partPick, setPartPick] = useState<string | null>(null)
	// More options (#2093): only a path of the host, www, http, a password, Cloudflare's proxy.
	const [more, setMore] = useState(false)
	const [only, setOnly] = useState('')
	const [wwwPick, setWww] = useState<boolean | null>(null)
	const [https, setHttps] = useState(true)
	const [proxied, setProxied] = useState(false)
	const [user, setUser] = useState('')
	const [pass, setPass] = useState('')
	const [busy, setBusy] = useState(false)
	const [error, setError] = useState('')
	const [checking, setChecking] = useState<string | null>(null)
	const [menu, setMenu] = useState<string | null>(null)
	const [removing, setRemoving] = useState<Line | null>(null)
	// The main domain being changed for another (#2005): the new one is added first, then this one goes.
	const [changing, setChanging] = useState<Line | null>(null)
	const addBox = useRef<HTMLInputElement>(null)
	const [view, setView] = useState<'public' | 'internal'>('public')

	useEffect(() => {
		if (!menu) return
		const close = () => setMenu(null)
		window.addEventListener('click', close)
		return () => window.removeEventListener('click', close)
	}, [menu])

	const refresh = () => Promise.all(results.map((r) => r.refetch()))
	const lines: Line[] = web.flatMap((p, i) =>
		(results[i]?.data?.addresses ?? []).map((a) => ({ part: p, a })),
	)
	const appHasPassword = results.some((r) => r.data?.appHasPassword)
	// Each part has a main address of its own (#2008); the page leads with the one visitors land on.
	const mainOf = (id: string | undefined) => {
		const own = lines.filter((l) => l.part.id === id)
		return own.find((l) => roleOf(l.a) === 'main') ?? own[0]
	}
	const main = mainOf(frontPart(web)?.id) ?? lines[0]
	const ordered = main ? [main, ...lines.filter((l) => l !== main)] : lines
	const owns = lines.filter((l): l is Line & { a: Extract<Address, { kind: 'own' }> } => l.a.kind === 'own')
	const limitOf = main?.a.kind === 'own' ? main.a : owns[0]?.a
	const limit = limitOf?.maxBodyBytes ?? 0
	const limits = LIMITS.includes(limit)
		? LIMITS
		: [...LIMITS, limit].sort((x, y) => (x || 100 * MB) - (y || 100 * MB))
	const target =
		web.find((p) => p.id === partPick) ?? web.find((p) => p.name.toLowerCase() === 'web') ?? web[0]
	// Each part has its own main address: the one the chosen part has now.
	const targetMain = lines.find((l) => l.part.id === target?.id && roleOf(l.a) === 'main')
	// Checked unless the main address is already a domain of yours, as drawn.
	const makeMain = mainPick ?? targetMain?.a.kind !== 'own'
	const typed = typedAddress(host)
	// A path typed after the host counts as Only this path.
	const path = typed.path || cleanPath(only)
	// On for a site's own name, unless its other www name is an address already or someone said no.
	const www =
		wwwPick ?? (isSiteName(typed.host) && !path && !lines.some((l) => l.a.host === otherName(typed.host)))
	const waiting = checking ? lines.find((l) => l.a.host === checking) : undefined
	const several = web.length > 1

	// While a new domain waits for its DNS, look every few seconds.
	useEffect(() => {
		if (!checking) return
		if (waiting && pointsHere(waiting.a) && waiting.a.kind === 'own' && waiting.a.cert?.notAfter) {
			setChecking(null)
			return
		}
		// Pointing elsewhere, checking stops and says so (#858).
		if (waiting && waiting.a.kind === 'own' && waiting.a.dns.state === 'elsewhere') return
		const t = window.setInterval(() => void refresh(), 5000)
		return () => window.clearInterval(t)
	})

	const run = async (path: string, body: unknown, ok: string, sub?: string, method = 'PUT') => {
		try {
			await api(`${wsPath(w.id)}${path}`, { method, body })
			say(ok, sub)
			await refresh()
		} catch (e) {
			say('Nothing was changed', e instanceof Error ? e.message : 'Try again.', 'bad')
		}
	}

	/** The switch that sends a domain's other www name here, and what it says (#2267). */
	const setTwin = (own: Extract<Address, { kind: 'own' }>, on: boolean) =>
		run(
			`/domains/${own.id}/www`,
			{ on },
			on
				? `${otherName(own.host)} sends visitors to ${own.host}`
				: `${otherName(own.host)} no longer sends visitors here`,
			on ? 'Its certificate is made once it points to the server, usually within a minute.' : undefined,
		)
	const twinItem = (own: Extract<Address, { kind: 'own' }>) =>
		own.twin && (
			<MenuItem icon="globe" checked={own.twin.on} onClick={() => void setTwin(own, !own.twin?.on)}>
				Send {own.twin.host} here too
			</MenuItem>
		)

	/** The one action an address offers once its DNS record was removed at Cloudflare (#1249). */
	const addBack = (host: string) =>
		run(
			'/dns-records/add-back',
			{ host },
			`Stackstead manages ${host}’s DNS record again`,
			'It is made in Cloudflare in a moment.',
			'POST',
		)
	const addBackFor = (a: Address) =>
		a.addBack && !admin ? (
			' Ask an admin to add it back.'
		) : a.addBack ? (
			<>
				{' '}
				<button
					type="button"
					data-match="dm7-add-back"
					className="font-medium text-brand hover:underline"
					onClick={() => void addBack(a.addBack ?? '')}
				>
					Add it back
				</button>
			</>
		) : null

	const setRole = (l: Line, role: AddressRole) =>
		run(
			l.a.kind === 'own' ? `/domains/${l.a.id}/role` : `/services/${l.part.id}/stackstead-address/role`,
			{ role },
			role === 'main'
				? `${l.a.host} is the main address`
				: role === 'redirect'
					? `${l.a.host} sends visitors to the main address`
					: `${l.a.host} serves the app too`,
			role === 'main'
				? 'Visitors to the other addresses are sent there, keeping the page they asked for.'
				: 'Stackstead’s proxy applies it at once. No deploy.',
		)

	/** What visitors land on once l, a main domain, is gone: as the server chooses it (promoteNext). */
	const nextMain = (l: Line) => {
		const rest = lines.filter((x) => x.part.id === l.part.id && fullName(x.a) !== fullName(l.a))
		return (
			rest.find((x) => x.a.kind === 'own' && !pathOf(x.a) && !x.a.host.startsWith('*.')) ??
			rest.find((x) => x.a.kind === 'temporary')
		)?.a.host
	}

	const change = (l: Line) => {
		setChanging(l)
		setPartPick(l.part.id)
		setMakeMain(true)
		setChecking(null)
		// The add row comes back when a domain was being waited for.
		setTimeout(() => addBox.current?.focus())
	}

	const setLimit = async (bytes: number) => {
		try {
			await Promise.all(
				owns.map((l) =>
					api(`${wsPath(w.id)}/domains/${l.a.id}/upload-limit`, { method: 'PUT', body: { bytes } }),
				),
			)
			say(`Uploads may now be up to ${uploadWords(bytes)}`, 'On every address. No deploy.')
			await refresh()
		} catch (e) {
			say('The upload limit was not changed', e instanceof Error ? e.message : 'Try again.', 'bad')
		}
	}

	const add = async () => {
		const name = typed.host
		if (!target) return
		if (!name) return addBox.current?.focus()
		setBusy(true)
		setError('')
		try {
			const r = await api<{ host: string }>(`${wsPath(w.id)}/services/${target.id}/domains`, {
				method: 'POST',
				body: {
					host: name,
					forceHttps: https,
					// Only part of a site: it serves its part, and is never the main address.
					role: path ? 'serves' : makeMain ? 'main' : 'redirect',
					...(path ? { pathPrefix: path } : {}),
					...(www ? { wwwRedirect: true } : {}),
					...(proxied ? { proxied: true } : {}),
					...(user.trim() ? { basicAuth: { username: user.trim(), password: pass } } : {}),
				},
			})
			setHost('')
			setChanging(null)
			setOnly('')
			setWww(null)
			setHttps(true)
			setProxied(false)
			setUser('')
			setPass('')
			setMore(false)
			setChecking(r.host ?? name)
			await refresh()
		} catch (e) {
			setError(e instanceof Error ? e.message : 'The domain was not added. Try again.')
		} finally {
			setBusy(false)
		}
	}

	if (results.some((r) => r.isPending)) return <p className="text-ink-2">Reading the addresses…</p>

	const words = waitWords(waiting?.a)
	const pending =
		checking &&
		(!waiting || !pointsHere(waiting.a) || (waiting.a.kind === 'own' && !waiting.a.cert?.notAfter))
	const found = words.line.tone === 'found'
	const warn = words.line.tone === 'warn'

	const outside = target ? (
		<section aria-label="From the internet" data-match="dm7-sec" className={PANEL}>
			<SecH
				title="From the internet"
				n={lines.length}
				note={`Reach ${web.map((p) => p.name).join(' and ')} over HTTPS`}
			/>
			<div data-match="dm7-table">
				{admin && !pending && (
					<form
						data-match="dm7-add"
						aria-label="Add a domain"
						onSubmit={(e) => {
							e.preventDefault()
							void add()
						}}
						className="flex flex-wrap items-center gap-x-4.5 gap-y-3 border-t border-line px-4.5 py-3 @max-stage-s:gap-2.5"
					>
						<input
							ref={addBox}
							aria-label="Add a domain"
							placeholder="Add a domain: app.example.com"
							autoComplete="off"
							spellCheck={false}
							value={host}
							onChange={(e) => setHost(e.target.value)}
							className="h-9 min-w-0 flex-add rounded-9 bg-surface px-2.75 shadow-edge transition-edge outline-none focus:shadow-focus"
						/>
						{several && (
							<select
								aria-label="For which part"
								value={target?.id}
								onChange={(e) => {
									setPartPick(e.target.value)
									setMakeMain(null)
								}}
								className="h-9 rounded-9 bg-surface px-2.5 shadow-edge outline-none focus:shadow-focus"
							>
								{web.map((p) => (
									<option key={p.id} value={p.id}>
										For {p.name}
									</option>
								))}
							</select>
						)}
						{path ? (
							<span className="text-more text-ink-2">
								Only <b className="font-medium break-all">{(typed.host || 'the address') + path}</b> reaches{' '}
								{target?.name}
							</span>
						) : (
							<label data-match="dm7-chk" className="inline-flex items-center gap-2 text-more text-ink-2">
								<input
									type="checkbox"
									checked={makeMain}
									onChange={(e) => setMakeMain(e.target.checked)}
									className="mt-0.75 mr-0.75 mb-0.75 ml-1 size-3.75 accent-brand"
								/>
								Make it the main address
							</label>
						)}
						<Button
							type="button"
							size="sm"
							variant="ghost"
							aria-expanded={more}
							onClick={() => setMore((m) => !m)}
						>
							{more ? 'Fewer options' : 'More options'}
						</Button>
						<Button type="submit" size="sm" disabled={busy}>
							<Glyph name="plus" size="sm" />
							{busy ? 'Adding…' : 'Add'}
						</Button>
						{www && typed.host.includes('.') && (
							<p className="w-full text-note text-ink-3">
								{otherName(typed.host)} will send visitors here too, once it points to the server.{' '}
								<button
									type="button"
									className="font-medium text-brand hover:underline"
									onClick={() => setWww(false)}
								>
									Leave it out
								</button>
							</p>
						)}
						{more && (
							<div className="grid w-full gap-3 rounded-12 bg-surface p-3.5 text-more shadow-edge">
								<label className="flex flex-wrap items-center gap-x-3 gap-y-1.5">
									<span className="w-32">Only this path</span>
									<input
										placeholder="/api"
										autoComplete="off"
										spellCheck={false}
										value={typed.path || only}
										readOnly={!!typed.path}
										onChange={(e) => setOnly(e.target.value)}
										className={`${FIELD} w-48 font-mono`}
									/>
									<span className="text-note text-ink-3">
										Another part of {app} can have the rest of the address.
									</span>
								</label>
								<div className="flex flex-wrap items-center gap-x-3 gap-y-1.5">
									<span className="w-32">Password</span>
									<input
										aria-label="User name visitors give"
										placeholder="User name"
										autoComplete="off"
										value={user}
										onChange={(e) => setUser(e.target.value)}
										className={`${FIELD} w-40`}
									/>
									<SecretInput
										aria-label="Password visitors give"
										placeholder="At least 12 characters"
										className="h-9 w-56 text-more"
										value={pass}
										onChange={(e) => setPass(e.target.value)}
									/>
									<InfoHint text="Visitors give both before they see the site. It also protects the app’s Stackstead address. Leave empty for a public site." />
								</div>
								<div className="flex flex-wrap gap-x-5 gap-y-2">
									<Tick on={https} set={setHttps}>
										Send http to https
									</Tick>
									<Tick on={www} set={setWww}>
										Send {typed.host.startsWith('www.') ? otherName(typed.host) : 'www'} here too
									</Tick>
									<Tick on={proxied} set={setProxied}>
										Through Cloudflare’s proxy
										<InfoHint text="Used when Stackstead makes the DNS record in Cloudflare." />
									</Tick>
								</div>
							</div>
						)}
						{changing && (
							<p className="w-full text-note text-ink-2">
								Add the new address here. Visitors to {changing.a.host} are sent to it once it works; then
								remove {changing.a.host}.{' '}
								<button
									type="button"
									className="font-medium text-brand hover:underline"
									onClick={() => {
										setChanging(null)
										setMakeMain(null)
									}}
								>
									Keep {changing.a.host}
								</button>
							</p>
						)}
						{error && (
							<div className="w-full">
								<FormError>{error}</FormError>
							</div>
						)}
					</form>
				)}
				{pending && checking && (
					<div
						data-match="dm7-wait"
						className="grid grid-cols-dm7-wait align-start gap-4.5 border-t border-line bg-brand-soft px-4.5 py-3.5 @max-dm7:grid-cols-1"
					>
						<div data-match="dm7-a" className="flex min-w-0 items-start gap-2.5">
							<span className="mt-0.75 inline-flex shrink-0 text-brand">
								<Glyph
									name={found ? 'check' : warn ? 'warn' : 'spin'}
									size="sm"
									className={cn(found ? 'text-ok-ink' : warn ? 'text-warn-ink' : 'animate-spin')}
								/>
							</span>
							<b className="block font-semibold break-all">{checking}</b>
						</div>
						<div data-match="dm7-rec" className="grid gap-2 text-ui">
							<p>{bold(words.intro, checking)}</p>
							{words.record && (
								<div
									data-match="dm7-cmd"
									className="flex items-center gap-3 rounded-12 bg-term px-3.5 py-3 font-mono text-more leading-cmd text-term-ink"
								>
									<span className="flex-1 overflow-x-auto whitespace-pre">{words.record}</span>
									<Button size="xs" variant="outline" onClick={() => copy(words.copy ?? '')}>
										<Glyph name="copy" />
										Copy
									</Button>
								</div>
							)}
							<p
								data-match="dm7-line"
								className={cn('text-note', found ? 'text-ok-ink' : warn ? 'text-warn-ink' : 'text-ink-3')}
							>
								{words.line.text}
							</p>
						</div>
						<Button size="sm" variant="ghost" onClick={() => setChecking(null)}>
							Cancel
						</Button>
					</div>
				)}
				{ordered.map((l) => {
					const a = l.a
					const role = roleOf(a)
					const key = a.kind === 'own' ? a.id : a.host
					const own = a.kind === 'own' ? a : null
					const canSwitch =
						!!own && appHasPassword && own.password !== 'own' && (role !== 'redirect' || !!own.noPassword)
					return (
						<DataRow
							key={key}
							match="dm7-row"
							label={fullName(a)}
							host={fullName(a)}
							icon={own?.noPassword ? 'globe' : pointsHere(a) ? 'globe' : 'warn'}
							tint
							three
							name={<span className="break-all">{fullName(a)}</span>}
							sub={
								<>
									{/* Which part it reaches, when the app has several public ones (#1983). */}
									{several && (
										<>
											<span className="font-medium text-ink-2">{l.part.name}</span>
											{' · '}
										</>
									)}
									{a.kind === 'own'
										? 'Your domain'
										: a.kind === 'kept'
											? 'Kept address · before the bare address followed production'
											: 'Stackstead address'}
									{own?.wwwRedirect ? ` · ${otherName(a.host)} sends here` : ''}
									{own?.noPassword ? ' · No password, on purpose' : ''}
									{dnsNote(a) && (a.kind !== 'own' || pointsHere(a)) && (
										<span data-match="dm7-note" className="block text-warn-ink">
											{dnsNote(a)}
											{addBackFor(a)}
										</span>
									)}
									{own?.twin && twinNote(own.twin) && (
										<span className={cn('block', own.twin.on ? 'text-ink-3' : 'text-warn-ink')}>
											{twinNote(own.twin)}
											{!own.twin.on && admin && (
												<>
													{' '}
													<button
														type="button"
														className="font-medium text-brand hover:underline"
														onClick={() => void setTwin(own, true)}
													>
														Send it here
													</button>
												</>
											)}
										</span>
									)}
								</>
							}
							actions={
								role === 'main' || (pathOf(a) && !admin) ? (
									<>
										<a
											href={`https://${fullName(a)}`}
											target="_blank"
											rel="noreferrer"
											aria-label="Open"
											data-tip="Open in a new tab"
											className={buttonVariants({ variant: 'ghost', size: 'icon-sm' })}
										>
											<Glyph name="external" size="sm" />
										</a>
										<button
											type="button"
											aria-label="Copy"
											data-tip="Copy the address"
											className={buttonVariants({ variant: 'ghost', size: 'icon-sm' })}
											onClick={() => copy(`https://${fullName(a)}`)}
										>
											<Glyph name="copy" size="sm" />
										</button>
										{/* A main domain can be changed or removed like any other (#2005). */}
										{admin && own && !pathOf(a) && (
											<RowMenu open={menu === key} set={(o) => setMenu(o ? key : null)}>
												<MenuItem icon="pencil" onClick={() => change(l)}>
													Change the address
												</MenuItem>
												{twinItem(own)}
												<div className="my-1.25 h-px bg-line" />
												<MenuItem icon="trash" bad onClick={() => setRemoving(l)}>
													Remove
												</MenuItem>
											</RowMenu>
										)}
									</>
								) : owner && a.kind === 'kept' ? (
									<Button size="sm" variant="ghost" onClick={() => setRemoving(l)}>
										Remove
									</Button>
								) : admin && a.kind !== 'kept' ? (
									<>
										{!pathOf(a) && (
											<Button size="sm" variant="ghost" onClick={() => void setRole(l, 'main')}>
												Make main
											</Button>
										)}
										<RowMenu open={menu === key} set={(o) => setMenu(o ? key : null)}>
											{pathOf(a) ? (
												<MenuItem icon="copy" onClick={() => copy(`https://${fullName(a)}`)}>
													Copy the address
												</MenuItem>
											) : (
												<MenuItem
													icon="arrow"
													onClick={() => void setRole(l, role === 'redirect' ? 'serves' : 'redirect')}
												>
													{role === 'redirect'
														? 'Serve the app here too'
														: 'Send visitors to the main address'}
												</MenuItem>
											)}
											{own && twinItem(own)}
											{canSwitch && own && (
												<MenuItem
													icon={own.noPassword ? 'lock' : 'globe'}
													checked={!!own.noPassword}
													onClick={() =>
														void run(
															`/domains/${own.id}/no-password`,
															{ on: !own.noPassword },
															own.noPassword
																? `${a.host} asks for the app’s password again`
																: `${a.host} has no password now`,
															own.noPassword
																? 'Like the other addresses.'
																: 'On purpose: anyone with the address can open it. The other addresses keep the app’s password.',
														)
													}
												>
													No password on this address
												</MenuItem>
											)}
											{own && (
												<>
													<div className="my-1.25 h-px bg-line" />
													<MenuItem icon="trash" bad onClick={() => setRemoving(l)}>
														Remove
													</MenuItem>
												</>
											)}
										</RowMenu>
									</>
								) : null
							}
							cells={[
								{
									label: 'Routing',
									icon: 'route',
									value: pathOf(a) ? (
										`Only this path, to ${l.part.name}`
									) : role === 'main' ? (
										<>
											<span className="inline-flex h-5 items-center rounded-pill bg-brand-soft px-1.75 text-tag font-medium text-brand">
												Main
											</span>
											Visitors land here
										</>
									) : role === 'redirect' && a.redirectsTo ? (
										<>
											Sends visitors to <b className="font-medium break-all text-ink">{a.redirectsTo}</b>
										</>
									) : role === 'redirect' && a.waitingFor ? (
										<>
											Serves {l.part.name} until{' '}
											<b className="font-medium break-all text-ink">{a.waitingFor}</b> works over HTTPS
										</>
									) : (
										`Serves ${l.part.name} too`
									),
								},
								{
									label: 'Certificate',
									icon: 'lock',
									value: (
										<span className={cn('flex items-center gap-1.5', httpsBad(a) && 'text-warn-ink')}>
											{httpsBad(a) && <Glyph name="alert" size="sm" className="shrink-0" />}
											{httpsWords(a)}
										</span>
									),
								},
								{
									label: 'DNS',
									icon: 'server',
									value:
										a.kind !== 'own' ? (
											<>
												<Glyph name="check" size="sm" className="text-ok-ink" />
												Made by Stackstead
											</>
										) : pointsHere(a) ? (
											<>
												<Glyph name="check" size="sm" className="text-ok-ink" />
												{a.dns.state === 'proxied-cloudflare'
													? 'Through Cloudflare'
													: `Points to ${server ?? 'this server'}`}
											</>
										) : (
											<span className="text-warn-ink">
												{dnsNote(a) ?? a.dns.fix ?? 'Does not point here yet'}
												{dnsNote(a) && addBackFor(a)}
											</span>
										),
								},
							]}
						/>
					)
				})}
				<div
					data-match="dm7-foot"
					className="flex flex-wrap items-center gap-x-3.5 gap-y-2.5 rounded-b-card max-page:rounded-b-13 border-t border-line bg-side px-5.5 py-3.75 @max-history:px-4"
				>
					<span className="inline-flex items-center gap-1 text-note text-ink-3">
						Largest upload
						<InfoHint text="The largest request a visitor can send. Stackstead’s proxy enforces it, so the app needs no nginx for it. Applies to every address." />
					</span>
					{admin && owns.length > 0 ? (
						<Seg
							small
							label="Largest upload"
							value={String(limit)}
							options={limits.map((b) => [String(b), uploadWords(b)])}
							onChange={(v) => void setLimit(Number(v))}
						/>
					) : (
						<span className="text-note">{uploadWords(limit)}</span>
					)}
					<span className="flex-1" />
					<span className="text-note text-ink-3">
						{lines.some((l) => l.a.kind !== 'own')
							? 'The Stackstead address stays as a backup if your DNS breaks. '
							: ''}
						Certificates from Let’s Encrypt, renewed 30 days early.
					</span>
				</div>
			</div>
		</section>
	) : (
		<div data-match="dm7-empty" className={cn(PANEL, 'flex items-start gap-3.5 p-5.5 text-ink-2')}>
			<Glyph name="globe" />
			<p>
				<b className="text-ink">{app} is not reached from the internet</b>, so it has no address there. A part
				gets one when it listens for visitors: its How it runs settings.
			</p>
		</div>
	)

	const shown = parts.filter((p) => p.kind !== 'outside' || p.outside)
	const inside = (
		<section aria-label="Inside the server" data-match="dm7-sec" className={PANEL}>
			<SecH
				title="Inside the server"
				n={shown.length}
				note={`How ${app}’s parts reach each other, by name${server ? `, on ${server}` : ''}`}
			/>
			<div data-match="dm7-table">
				{shown.map((p) => {
					const by = shown.filter((q) => q.reaches.includes(p.id)).map((q) => q.name)
					const addr = p.outside ? '' : p.port ? `${privateName(p.name)}:${p.port}` : ''
					return (
						<article
							key={p.id}
							aria-label={p.name}
							data-match="dm7-private"
							className="border-t border-line px-5.5 py-4.5 max-page:px-4"
						>
							<Cells
								plain
								cells={[
									{
										label: 'Part',
										icon: p.outside ? 'cloud' : ICON[p.role],
										value: (
											<span className="min-w-0">
												<b className="block font-panel break-all text-ink">{p.name}</b>
												<span className="block text-fine text-ink-3">
													{p.outside ? p.where : WHAT[p.role]}
												</span>
											</span>
										),
									},
									{
										label: 'Private address',
										value: p.outside ? (
											<span className="text-ink-3">
												Not on the server{p.where ? `: ${p.where.split(',')[0]}` : ''}
											</span>
										) : addr ? (
											<>
												<code
													data-match="dm7-pa"
													className="rounded-6 bg-fill px-2 py-0.5 font-mono text-note break-all"
												>
													{addr}
												</code>
												<button
													type="button"
													aria-label="Copy"
													data-tip="Copy"
													className={buttonVariants({ variant: 'ghost', size: 'icon-sm' })}
													onClick={() => copy(addr)}
												>
													<Glyph name="copy" size="sm" />
												</button>
											</>
										) : (
											<span className="text-ink-3">Listens on nothing; it only reaches others</span>
										),
									},
									{
										label: 'Reached by',
										value: p.public ? (
											`Visitors, through Stackstead’s proxy${by.length ? `, and ${by.join(', ')}` : ''}`
										) : by.length ? (
											by.join(', ')
										) : (
											<span className="text-ink-3">
												{addr ? 'Nothing yet' : 'No one: it reaches out, nothing reaches it'}
											</span>
										),
									},
									{
										label: 'Public access',
										value: p.outside ? (
											<span className="text-ink-3">Its own service</span>
										) : p.public ? (
											<>
												<Glyph name="globe" size="sm" />
												Only through {mainOf(p.id)?.a.host ?? 'its address'}
											</>
										) : (
											<>
												<Glyph name="lock" size="sm" className="text-ok-ink" />
												Closed
											</>
										),
									},
								]}
							/>
						</article>
					)
				})}
			</div>
			<p className="rounded-b-card max-page:rounded-b-13 border-t border-line bg-side px-5.5 py-3.75 text-note text-ink-3 @max-history:px-4">
				These names work only between {app}’s own parts. Stackstead writes them into variables for you, like
				DATABASE_URL, and they follow if a part moves.
			</p>
		</section>
	)

	return (
		<div data-match="dm7" className="@container grid min-h-0 gap-4.25">
			<div data-match="dm7-bar" className="flex min-w-0 flex-wrap items-center justify-between gap-3">
				<Seg
					label="Which addresses"
					value={view}
					onChange={setView}
					options={[
						['public', 'Public addresses'],
						['internal', 'Private network'],
					]}
				/>
				{main && (
					<a
						href={`https://${fullName(main.a)}`}
						target="_blank"
						rel="noreferrer"
						data-tip="Open in a new tab"
						className="flex min-w-0 items-center gap-1.5 text-more font-name text-brand hover:underline"
					>
						<Glyph name="lock" size="sm" className="shrink-0" />
						<span className="min-w-0 wrap-anywhere">{fullName(main.a)}</span>
						<Glyph name="external" size="sm" className="shrink-0" />
					</a>
				)}
			</div>
			{view === 'public' ? outside : inside}
			<Confirm
				open={!!removing}
				onOpenChange={(o) => !o && setRemoving(null)}
				title={`Remove ${removing ? fullName(removing.a) : 'the domain'}?`}
				desc={
					removing?.a.kind === 'kept'
						? `Visitors to it get nothing from ${app} any more. Links to it stop working; the part keeps its own address.`
						: removing && lines.some((l) => l.a.host === removing.a.host && l.a !== removing.a)
							? `Visitors to it get nothing from ${removing.part.name} any more. The rest of ${removing.a.host} is not touched.`
							: `${removing && roleOf(removing.a) === 'main' && nextMain(removing) ? `${nextMain(removing)} becomes the main address of ${removing.part.name}. ` : ''}Visitors to it get nothing from ${app} any more. Its DNS record is left as it is; remove it where the domain’s DNS is kept.`
				}
				action="Remove"
				onConfirm={async () => {
					if (removing?.a.kind === 'kept') {
						await api(`${wsPath(w.id)}/services/${removing.part.id}/kept-addresses/remove`, {
							method: 'POST',
							body: { host: removing.a.host },
						})
						say(`${removing.a.host} removed`, 'Links to it stop working.')
						await refresh()
						return
					}
					if (removing?.a.kind !== 'own') return
					await api(`${wsPath(w.id)}/domains/${removing.a.id}`, { method: 'DELETE' })
					const shared = lines.some((l) => l.a.host === removing.a.host && l.a !== removing.a)
					const next = roleOf(removing.a) === 'main' ? nextMain(removing) : undefined
					say(
						`${fullName(removing.a)} removed`,
						next
							? `${next} is the main address now.`
							: shared
								? undefined
								: 'Its certificate is no longer renewed.',
					)
					await refresh()
				}}
			/>
		</div>
	)
}

/** A v10 panel, as its own container so its table folds by its own width. */
const PANEL = '@container min-w-0 rounded-card border border-line bg-surface shadow-panel max-page:rounded-13'

/** A field of More options, as the add row's own. */
const FIELD = 'h-9 rounded-9 bg-surface px-2.75 shadow-edge transition-edge outline-none focus:shadow-focus'

/** The … of an address's row. */
function RowMenu({
	open,
	set,
	children,
}: {
	open: boolean
	set: (open: boolean) => void
	children: ReactNode
}) {
	return (
		<span className="relative">
			<button
				type="button"
				aria-label="More"
				aria-expanded={open}
				onClick={(e) => {
					e.stopPropagation()
					set(!open)
				}}
				className={buttonVariants({ variant: 'ghost', size: 'icon-sm' })}
			>
				<Glyph name="more" />
			</button>
			{open && (
				<div
					role="menu"
					data-match="menu"
					className="absolute top-8.5 right-0 z-40 w-max min-w-55 rounded-13 bg-surface p-1.5 shadow-float"
				>
					{children}
				</div>
			)}
		</span>
	)
}

/** One yes or no of More options. */
function Tick({ on, set, children }: { on: boolean; set: (on: boolean) => void; children: ReactNode }) {
	return (
		<label className="inline-flex items-center gap-2">
			<input
				type="checkbox"
				checked={on}
				onChange={(e) => set(e.target.checked)}
				className="size-3.75 accent-brand"
			/>
			{children}
		</label>
	)
}

/** A section's heading (the v7 drawing .sec-h .h2): its name and count, and a quiet line at its right. */
function SecH({ title, n, note }: { title: string; n: number; note: string }) {
	return (
		<div
			data-match="sec-h"
			className="flex flex-wrap items-center justify-between gap-3 px-5.5 py-4 @max-history:px-4"
		>
			<h2 className="flex items-center gap-1.75 text-h2 leading-snug font-panel tracking-panel">
				{title} <span className="font-medium text-ink-3 tabular-nums">{n}</span>
			</h2>
			<span className="ml-auto text-note text-ink-3">{note}</span>
		</div>
	)
}

function MenuItem({
	icon,
	bad,
	checked,
	onClick,
	children,
}: {
	icon: GlyphName
	bad?: boolean
	/** A switch in the menu: on or off. */
	checked?: boolean
	onClick: () => void
	children: ReactNode
}) {
	const look = cn(
		'group/item flex min-h-8.5 w-full items-center gap-2.25 rounded-8 px-2.5 py-1.25 text-left text-ui',
		bad ? 'text-err-ink hover:bg-err-soft' : 'hover:bg-brand-soft hover:text-brand',
	)
	const inner = (
		<>
			<Glyph name={icon} className="size-4 text-ink-3 group-hover/item:text-current" />
			<span className="flex-1">{children}</span>
		</>
	)
	if (checked === undefined)
		return (
			<button type="button" role="menuitem" data-match="menu-item" onClick={onClick} className={look}>
				{inner}
			</button>
		)
	return (
		<button
			type="button"
			role="menuitemcheckbox"
			aria-checked={checked}
			data-match="menu-item"
			onClick={onClick}
			className={look}
		>
			{inner}
			<span
				aria-hidden="true"
				className={cn(
					'relative h-4 w-7 shrink-0 rounded-full transition-colors',
					checked ? 'bg-brand' : 'bg-line-strong',
				)}
			>
				<span
					className={cn(
						'absolute top-0.5 size-3 rounded-full bg-knob transition-transform',
						checked ? 'translate-x-3.5' : 'translate-x-0.5',
					)}
				/>
			</span>
		</button>
	)
}
