// Addresses, v10 (redesign/v10 management.js VIEWS.addresses and host81, opened with ?now=1): every
// address across the apps on one line (its app, its state, its 90 days, the share up, its last
// answer time), what needs you first with its cause and its fix right under it, found by address or
// app. An address opens in place (?open=<check>): its figures, the last day of answer times, when it
// was not simply up, and what the check asks. Then the jobs that check in.
import { useMutation, useQueries, useQuery, useQueryClient } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { ExternalLinkIcon, XIcon } from 'lucide-react'
import { type ReactNode, useState } from 'react'
import { toast } from 'sonner'
import { copyQuery, projectsQuery } from '@/api/apps'
import { controlInfoQuery } from '@/api/updates'
import {
	type CheckState,
	checkQuery,
	setCheck,
	type UptimeCheck,
	type UptimeDay,
	uptimeQuery,
} from '@/api/uptime'
import { useOptionalAssistant } from '@/assistant/useAssistant'
import { FormError } from '@/auth/layout'
import { copy } from '@/components/copy'
import type { DotTone } from '@/components/dot'
import { FindBox } from '@/components/find-box'
import { Glyph } from '@/components/glyph'
import { InfoHint } from '@/components/hint'
import { LineChart } from '@/components/line-chart'
import { PageHead, PanelBar, PanelNote } from '@/components/page-head'
import { Jump, Panel, StateBadge } from '@/components/panel'
import { Seg } from '@/components/seg'
import { StateWord } from '@/components/state'
import { Button } from '@/components/ui/button'
import { when, zoneName } from '@/lib/format'
import { cn } from '@/lib/utils'
import { Checkins } from '@/routes/addresses/Checkins'
import { AppTile } from '@/routes/apps/app-header'
import { addressesQuery } from '@/routes/services/queries'
import { type Line, SettingLine } from '@/routes/settings/engine'
import { workspaceSettingsQuery } from '@/routes/settings/ws/queries'
import { atLeast, useCurrentWorkspace } from '@/workspace'

const DAY = 86_400_000

/** "host TYPE value" from the fix sentence "Add an A record for host pointing to value.", or undefined. */
const recordOf = (fix?: string) => {
	const m = /^Add an? (\S+) record for (\S+) pointing to (\S+?)\.$/.exec(fix ?? '')
	return m ? `${m[2]} ${m[1]} ${m[3]}` : undefined
}

/** An address's state now, in words. */
export const STATE: Record<CheckState, { tone: DotTone; word: string }> = {
	up: { tone: 'ok', word: 'Answering' },
	down: { tone: 'err', word: 'Not answering' },
	failing: { tone: 'warn', word: 'Checking again' },
	unknown: { tone: 'off', word: 'Not checked yet' },
	stopped: { tone: 'off', word: 'Stopped' },
}

/** Days left on a certificate, or null. */
const certDays = (c: Pick<UptimeCheck, 'certExpiresAt'>) =>
	c.certExpiresAt ? Math.floor((Date.parse(c.certExpiresAt) - Date.now()) / DAY) : null
const certWarn = (c: UptimeCheck) => {
	const d = certDays(c)
	return d != null && d < 30
}
const needsYou = (c: UptimeCheck) => c.state === 'down' || c.state === 'failing' || certWarn(c)

/**
 * The last 90 days up to today, oldest first, one bar a day; a day not checked is grey.
 * One image for screen readers; each bar names its own day on hover.
 */
export function Bars({ days }: { days: UptimeDay[] }) {
	const byDay = new Map(days.map((d) => [d.day, d]))
	const today = new Date()
	const cells = Array.from({ length: 90 }, (_, i) => {
		const d = new Date(today.getTime() - (89 - i) * DAY).toISOString().slice(0, 10)
		return byDay.get(d) ?? { day: d, upShare: null, slowestMs: null }
	})
	return (
		<div
			role="img"
			aria-label={
				days.some((d) => d.upShare != null) ? `90 days, ${upShare(days)} up` : '90 days, not checked yet'
			}
			className="flex h-4.5 w-full min-w-0 items-stretch"
		>
			{cells.map((c, i) => {
				const pct = c.upShare == null ? null : Math.round(c.upShare * 1000) / 10
				const tone =
					c.upShare == null
						? 'bg-fill-2'
						: c.upShare * 100 >= 99.95
							? 'bg-ok opacity-75'
							: c.upShare * 100 >= 99
								? 'bg-warn'
								: 'bg-err'
				const text = pct == null ? `${c.day}: not checked` : `${c.day}: up ${pct}%`
				return (
					<span key={c.day} title={text} className={cn('min-w-0 flex-1', i % 7 === 6 && 'mr-0.5', tone)} />
				)
			})}
		</div>
	)
}

/** The share of checked time an address was up, over its days. */
export function upShare(days: UptimeDay[]): string {
	const known = days.filter((d) => d.upShare != null)
	if (known.length === 0) return '—'
	const avg = known.reduce((s, d) => s + (d.upShare ?? 0), 0) / known.length
	return avg >= 0.99995 ? '100%' : `${(Math.floor(avg * 10000) / 100).toFixed(2)}%`
}

function lasted(from: string, to: string | null) {
	const min = Math.max(1, Math.round(((to ? Date.parse(to) : Date.now()) - Date.parse(from)) / 60_000))
	return min < 120 ? `${min} min` : `${Math.round(min / 60)} h`
}

/** The Addresses page; open is the address opened in place, needs shows only what needs you. */
export function AddressesPage({ open, needs }: { open?: string; needs?: boolean }) {
	const w = useCurrentWorkspace()
	const navigate = useNavigate()
	const q = useQuery(uptimeQuery(w.id))
	const projects = useQuery(projectsQuery(w.id))
	const settings = useQuery(workspaceSettingsQuery(w.id))
	const info = useQuery(controlInfoQuery)
	const all = q.data ?? []
	// What each own address's DNS says, for the services whose checks are not simply answering.
	const dnsServices = [...new Set(all.filter((c) => c.state !== 'up').map((c) => c.serviceId))]
	const dns = useQueries({ queries: dnsServices.map((id) => addressesQuery(w.id, id)) })
	const dnsOff = dns
		.flatMap((r) => r.data ?? [])
		.flatMap((a) =>
			a.kind === 'own' && a.dns.state !== 'points-here' && a.dns.state !== 'proxied-cloudflare' ? [a] : [],
		)
	const bad = all.filter(needsYou)
	const answering = all.filter((c) => c.state === 'up').length
	const go = (o: { open?: string; needs?: boolean }) => {
		const p = new URLSearchParams()
		if (o.needs) p.set('needs', '1')
		if (o.open) p.set('open', o.open)
		const s = p.toString()
		navigate({ href: `/${w.id}/addresses${s ? `?${s}` : ''}` })
	}

	// A check is for a part, and the part is in an app.
	const appOf = new Map<string, { id: string; name: string; slug?: string; keep: string }>()
	for (const p of projects.data ?? [])
		for (const e of p.environments)
			for (const s of e.services)
				appOf.set(s.id, { id: p.id, name: p.name, slug: p.slug, keep: copyQuery(p, e) })
	const [find, setFind] = useState('')
	const query = find.trim().toLowerCase()
	const nameOf = (c: UptimeCheck) => appOf.get(c.serviceId)?.name ?? c.serviceName
	// What needs you first, then every other, each in the server's order.
	const rows = (needs ? bad : [...bad, ...all.filter((c) => !needsYou(c))]).filter(
		(c) => !query || `${c.address} ${nameOf(c)}`.toLowerCase().includes(query),
	)
	const control = info.data?.name ?? 'the control server'
	const kind = (host: string) =>
		settings.data?.appDomain && host.endsWith(settings.data.appDomain)
			? 'Its Stackstead address'
			: 'Your domain'

	return (
		<div className="@container/page tracking-body">
			<PageHead title="Addresses" count={q.data ? all.length : undefined}>
				{all.length > 0 && (
					<FindBox
						label="Find an address or app"
						value={find}
						onChange={setFind}
						className="w-55 @max-perf-s/page:w-full"
					/>
				)}
			</PageHead>
			<div className="grid min-w-0 grid-cols-1 gap-5 max-page:gap-3.75">
				<Panel label="The addresses" match="hosts" className="overflow-hidden">
					<PanelBar match="hosts-head">
						<Seg
							label="Show"
							value={needs ? 'needs' : 'all'}
							small
							options={[
								['all', 'All addresses'],
								['needs', `Needs attention${q.data ? ` · ${bad.length}` : ''}`],
							]}
							onChange={(v) => go({ needs: v === 'needs', open })}
						/>
						<p className="text-fine text-ink-3">
							Checked every minute from {control}{' '}
							<InfoHint
								text={`An address is down only after two failed checks, 30 seconds apart. Grey days were not checked and count neither way.\nNothing outside your servers checks them yet, so if ${control} itself stops, nothing here can tell you.`}
							/>
						</p>
					</PanelBar>
					{q.isPending && <PanelNote status>Looking at the addresses…</PanelNote>}
					{q.isError && (
						<PanelNote>
							<p className="mb-3 text-ink-2">The addresses could not be read. {q.error.message}</p>
							<Button size="sm" variant="outline" onClick={() => q.refetch()}>
								Try again
							</Button>
						</PanelNote>
					)}
					{q.data && rows.length === 0 && (
						<PanelNote>
							{all.length === 0
								? 'No app has a public address yet, so there is nothing to check.'
								: query
									? 'No matches. Try a different app or address.'
									: 'Every address is answering, with its certificate in order.'}
						</PanelNote>
					)}
					{rows.map((c) => (
						<Host
							key={c.id}
							c={c}
							app={appOf.get(c.serviceId)}
							name={nameOf(c)}
							kind={kind(c.address)}
							off={dnsOff.find((a) => a.host === c.address)}
							open={open === c.id}
							onOpen={() => go({ needs, open: open === c.id ? undefined : c.id })}
						/>
					))}
					{all.length > 0 && (
						<footer
							data-match="sum"
							className="border-t border-line px-5.5 py-3 text-note text-ink-3 @max-dash-m/page:px-4"
						>
							{answering} of {all.length} answering · {upShare(all.flatMap((c) => c.days))} up over 90 days,
							newest on the right. Times in {zoneName()}.
						</footer>
					)}
				</Panel>
				<Checkins />
			</div>
		</div>
	)
}

/** One address (redesign/v10 management.js host81): its app, its state, its 90 days and its answer time; what is wrong with it under it, and everything about it when opened. */
function Host({
	c,
	app,
	name,
	kind,
	off,
	open,
	onOpen,
}: {
	c: UptimeCheck
	app?: { id: string; name: string; slug?: string; keep: string }
	name: string
	kind: string
	/** Its DNS, when that does not point here. */
	off?: { host: string; dns: { records: string[]; fix?: string } }
	open: boolean
	onOpen: () => void
}) {
	const w = useCurrentWorkspace()
	const assistant = useOptionalAssistant()
	const checked = c.days.some((d) => d.upShare != null)
	const cert = certWarn(c)
	const badge = cert
		? ({
				tone: 'warn',
				word: c.state === 'up' ? `Renew in ${certDays(c)} days` : STATE[c.state].word,
			} as const)
		: off && c.state === 'unknown'
			? ({ tone: 'warn', word: 'Check DNS' } as const)
			: STATE[c.state]
	const record = recordOf(off?.dns.fix)
	return (
		<article aria-label={c.address} data-match="host" className="border-t border-line">
			<div
				data-match="host-row"
				className={cn(
					'relative grid grid-cols-address items-center gap-3.75 px-5.5 py-3.75 text-more transition-bg hover:bg-fill @max-dash-m/page:px-4 @max-host:grid-cols-address-m @max-perf-s:grid-cols-address-s @max-perf-s:gap-2.5',
					open && 'bg-fill',
				)}
			>
				<AppTile name={name} mark />
				<button
					type="button"
					aria-expanded={open}
					aria-label={c.address}
					onClick={onOpen}
					className="min-w-0 text-left after:absolute after:inset-0"
				>
					<b className="block font-name wrap-anywhere text-ink">{c.address}</b>
					<small className="mt-1 block text-fine wrap-anywhere text-ink-3">
						{name} · {kind}
					</small>
				</button>
				<StateBadge
					tone={badge.tone}
					wrap
					className="justify-self-start @max-perf-s:col-span-2 @max-perf-s:col-start-2 @max-perf-s:row-start-2"
				>
					{badge.word}
				</StateBadge>
				<span className="min-w-0 @max-host:col-start-2">
					<Bars days={c.days} />
					<small className="mt-1 block text-fine text-ink-3">
						{checked ? `${upShare(c.days)} over 90 days` : off ? 'Waiting for DNS' : 'Not checked yet'}
					</small>
				</span>
				<span className="text-ink-2 tabular-nums">
					{c.lastMs != null ? `${c.lastMs} ms` : <span className="text-ink-3">No answer yet</span>}
				</span>
				<Glyph
					name={open ? 'down' : 'right'}
					size="sm"
					className="text-ink-3 @max-host:col-start-4 @max-host:row-start-1 @max-perf-s:col-start-3"
				/>
			</div>
			{cert && (
				<Fix
					title={`The certificate for ${c.address} ends in ${certDays(c)} days`}
					cause="Stackstead renews it by itself at 30 days, so it should have renewed by now. Renewal is failing."
				>
					{assistant && (
						<Button
							size="sm"
							variant="ghost"
							className="text-brand"
							onClick={() =>
								assistant.shortcut(
									{ label: c.address, context: { kind: 'investigate', serviceId: c.serviceId } },
									`Why does the certificate for ${c.address} not renew?`,
								)
							}
						>
							<Glyph name="sparkle" size="sm" />
							Ask why
						</Button>
					)}
				</Fix>
			)}
			{!cert && off && (
				<Fix
					title={`${off.host} does not point here yet`}
					cause={[
						off.dns.records.length > 0 && `It points to ${off.dns.records.join(', ')}.`,
						off.dns.fix ??
							'Where its DNS is kept, change it to point here; the certificate follows by itself.',
					]
						.filter(Boolean)
						.join(' ')}
				>
					{record && (
						<Button size="sm" variant="outline" onClick={() => copy(record)}>
							<Glyph name="copy" size="sm" />
							Copy the record
						</Button>
					)}
				</Fix>
			)}
			{open && (
				<Opened
					c={c}
					kind={kind}
					manage={
						app ? `/${w.id}/apps/${app.slug ?? app.id}/domains${app.keep && `?${app.keep}`}` : undefined
					}
					close={onOpen}
				/>
			)}
		</article>
	)
}

/** What is wrong with an address and what to do about it, right under it. */
function Fix({ title, cause, children }: { title: string; cause: string; children?: ReactNode }) {
	return (
		<div
			data-tone="warn"
			data-match="host-fix"
			className="mx-5.5 mb-4 flex flex-wrap items-center gap-x-3 gap-y-2 rounded-9 bg-warn-soft px-3.5 py-3 @max-dash-m/page:mx-4"
		>
			<Glyph name="warn" className="shrink-0 text-warn-ink" />
			<div className="min-w-0 flex-1 basis-60">
				<h3 className="text-more font-name wrap-anywhere">{title}</h3>
				<p className="mt-0.5 text-note wrap-anywhere text-ink-2">{cause}</p>
			</div>
			{children}
		</div>
	)
}

/** One address, opened in place. */
function Opened({
	c,
	kind,
	manage,
	close,
}: {
	c: UptimeCheck
	kind: string
	/** The app's own addresses, where one is changed. */
	manage?: string
	close: () => void
}) {
	const w = useCurrentWorkspace()
	const qc = useQueryClient()
	const d = useQuery(checkQuery(w.id, c.id))
	const admin = atLeast(w.role, 'admin')
	const st = STATE[c.state]
	const days = certDays(c)
	const save = useMutation({
		mutationFn: (v: { path: string; word: string }) => setCheck(w.id, c.id, v.path, v.word),
		onSuccess: () => {
			toast.success('Saved. The next check uses it, within a minute.')
			void qc.invalidateQueries({ queryKey: ['uptime', w.id] })
		},
	})
	const results = [...(d.data?.results ?? [])].reverse()
	const ms = results.map((r) => r.ms)
	const incidents = d.data?.incidents ?? []
	const notAdmin = admin ? undefined : 'Owners and admins change it.'
	const lines: Line[] = [
		{
			k: 'path',
			label: 'Asks for',
			type: 'text',
			mono: true,
			value: c.path,
			tip: 'A GET to this path. Any answer below 500 except 404 and 410 counts as up.',
			readonly: notAdmin,
			apply: 'now',
			save: (v) => save.mutateAsync({ path: String(v) || '/', word: c.word }),
		},
		{
			k: 'word',
			label: 'And the page holds',
			type: 'text',
			value: c.word,
			empty: 'Any answer',
			tip: 'A word or phrase the page must contain, so an error page that answers 200 is caught. Empty: any answer will do.',
			readonly: notAdmin,
			apply: 'now',
			save: (v) => save.mutateAsync({ path: c.path, word: String(v) }),
		},
		{
			k: 'down',
			label: 'Called down after',
			type: 'info',
			text: '2 failed checks, 30 s apart',
			tip: 'One failure can be the network. Two in a row, 30 seconds apart, is the address.',
		},
	]
	return (
		<section
			aria-label={c.address}
			data-match="host-open"
			className="border-t border-line bg-fill px-5.5 py-5 @max-dash-m/page:px-4"
		>
			<div className="flex flex-wrap items-center gap-x-3 gap-y-2">
				<b className="font-mono font-semibold break-all">{c.address}</b>
				<StateWord tone={st.tone}>{st.word}</StateWord>
				<span className="text-note text-ink-3">
					{c.serviceName}, {kind}
				</span>
				<span className="ml-auto flex items-center gap-1">
					<Button
						size="sm"
						variant="ghost"
						nativeButton={false}
						render={<a href={`https://${c.address}`} target="_blank" rel="noreferrer" />}
					>
						<ExternalLinkIcon data-icon="inline-start" />
						Open
					</Button>
					<Button size="icon-sm" variant="ghost" aria-label="Close" onClick={close}>
						<XIcon />
					</Button>
				</span>
			</div>

			<dl className="mt-4 grid grid-cols-1 gap-4 sm:grid-cols-3">
				<div>
					<dt className="text-note text-ink-3">Up, 90 days</dt>
					<dd className="text-lg font-semibold tabular-nums">{upShare(c.days)}</dd>
					<dd className="text-note text-ink-3">
						{incidents.length
							? `${incidents.length} time${incidents.length === 1 ? '' : 's'} not simply up`
							: 'Not once down'}
					</dd>
				</div>
				<div>
					<dt className="text-note text-ink-3">Answers in</dt>
					<dd className="text-lg font-semibold tabular-nums">{c.lastMs != null ? `${c.lastMs} ms` : '—'}</dd>
					<dd className="text-note text-ink-3">
						{c.lastAt ? `Last asked ${when(c.lastAt)}` : 'Not asked yet'}
					</dd>
				</div>
				<div>
					<dt className="text-note text-ink-3">Certificate</dt>
					<dd className={cn('text-lg font-semibold', certWarn(c) && 'text-warn-ink')}>
						{days != null ? `${days} days left` : c.certMissing ? 'None on the server' : 'Not known yet'}
					</dd>
					<dd className="text-note text-ink-3">
						{days == null && c.certMissing
							? 'Let’s Encrypt could not check the domain yet'
							: 'Renews by itself at 30, Let’s Encrypt'}
					</dd>
				</div>
			</dl>

			<h3 className="mt-5 text-note font-semibold text-ink-3">Answer time, the last day</h3>
			{d.isError ? (
				<FormError>{d.error.message}</FormError>
			) : ms.some((v) => v != null) ? (
				<LineChart
					name={`Answer time of ${c.address}, the last day`}
					values={ms}
					axis={[results[0] ? when(results[0].at) : '', '', 'now']}
					height={70}
					className="mt-2"
				/>
			) : (
				<p className="mt-1 text-note text-ink-3">{d.data ? 'No answers in the last day.' : 'Looking…'}</p>
			)}

			<h3 className="mt-5 text-note font-semibold text-ink-3">When it was not simply up</h3>
			{incidents.length === 0 ? (
				<p className="mt-1 text-note text-ink-3">{d.data ? 'Not once in 90 days.' : 'Looking…'}</p>
			) : (
				<ul className="divide-y divide-line">
					{incidents.map((i) => (
						<li key={i.startedAt} className="py-2.5">
							<b className="font-medium">Did not answer</b>, for {lasted(i.startedAt, i.endedAt)}
							<span className="block text-note text-ink-3">
								{when(i.startedAt)}. {i.cause}
							</span>
						</li>
					))}
				</ul>
			)}

			<h3 className="mt-5 text-note font-semibold text-ink-3">What the check asks</h3>
			<div>
				{lines.map((l) => (
					<SettingLine key={l.k} l={l} />
				))}
			</div>
			{manage && (
				<Jump href={manage} className="mt-4">
					Manage app addresses
				</Jump>
			)}
		</section>
	)
}
