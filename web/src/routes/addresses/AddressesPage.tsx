// Addresses, v6 (redesign/v6 views/addresses.js, gap 2, approved 2026-11-24):
// every address across the apps on one line (its state, its 90 days, the share
// up, its last answer time, a certificate that needs you), grouped by app, with
// All and Needs you. An address opens in place (?open=<check>): its figures,
// the last day of answer times, when it was not simply up, and what the check
// asks. Then the jobs that check in. In place of Uptime.
import { useMutation, useQueries, useQuery, useQueryClient } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import {
	ChevronDownIcon,
	ChevronRightIcon,
	CopyIcon,
	ExternalLinkIcon,
	LockIcon,
	SparklesIcon,
	XIcon,
} from 'lucide-react'
import { toast } from 'sonner'
import { projectsQuery } from '@/api/apps'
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
import { InfoHint } from '@/components/hint'
import { LineChart } from '@/components/line-chart'
import { LinedTable } from '@/components/lined-table'
import { Go } from '@/components/link'
import { ListHead } from '@/components/list-head'
import { PageSum } from '@/components/page-sum'
import { ProblemStrip } from '@/components/problem-strip'
import { Seg } from '@/components/seg'
import { StateWord } from '@/components/state'
import { Tag } from '@/components/tag'
import { Button } from '@/components/ui/button'
import { zoneName } from '@/lib/format'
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
			className="flex h-5.5 min-w-0 items-stretch gap-px"
		>
			{cells.map((c) => {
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
				return <span key={c.day} title={text} className={cn('min-w-px flex-1 rounded-tick', tone)} />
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

function when(iso: string): string {
	return new Date(iso).toLocaleString(undefined, {
		day: 'numeric',
		month: 'short',
		hour: '2-digit',
		minute: '2-digit',
	})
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
	const assistant = useOptionalAssistant()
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

	// Group by app: a check is for a part, and the part is in an app. Rows of one app run together.
	const appOf = new Map<string, { id: string; name: string; slug?: string }>()
	for (const p of projects.data ?? [])
		for (const e of p.environments)
			for (const s of e.services) appOf.set(s.id, { id: p.id, name: p.name, slug: p.slug })
	type Row = { c: UptimeCheck; app: { id: string; name: string; slug?: string } }
	const byApp = new Map<string, Row[]>()
	for (const c of needs ? bad : all) {
		const app = appOf.get(c.serviceId) ?? { id: '', name: c.serviceName }
		byApp.set(app.id || app.name, [...(byApp.get(app.id || app.name) ?? []), { c, app }])
	}
	const rows = [...byApp.values()].flat()

	let lead = q.isError ? 'The addresses could not be read.' : 'Looking at the addresses…'
	// One strip for each address that needs you, in the list's order: a certificate, else its DNS.
	const strips = bad.flatMap((c): { c: UptimeCheck; off?: (typeof dnsOff)[number] }[] => {
		const off = dnsOff.find((a) => a.host === c.address)
		return certWarn(c) ? [{ c }] : off ? [{ c, off }] : []
	})
	const control = info.data?.name ?? 'the control server'
	if (q.data) lead = `Every address your apps answer on, checked every minute from ${control}.`
	const kind = (host: string) =>
		settings.data?.appDomain && host.endsWith(settings.data.appDomain)
			? 'Its Stackstead address'
			: 'Your domain'
	const known = all.flatMap((c) => c.days)

	return (
		<div>
			<ListHead
				title="Addresses"
				lead={
					<>
						{lead}{' '}
						<InfoHint
							text={`An address is down only after two failed checks, 30 seconds apart. Grey days were not checked and count neither way.\nNothing outside your servers checks them yet, so if ${control} itself stops, nothing here can tell you.`}
						/>
					</>
				}
			/>
			{q.data && (
				<PageSum
					label="The addresses in numbers"
					className="mt-5.5"
					items={[
						{ label: 'Addresses', value: all.length },
						{ label: 'Answering', value: answering, tone: 'text-ok-ink' },
						{ label: 'Needs you', value: bad.length, tone: bad.length > 0 ? 'text-warn-ink' : undefined },
						{ label: 'Up, 90 days', value: upShare(known) },
					]}
				/>
			)}

			{strips.length > 0 && (
				<div className="@container mt-5.5 grid gap-2.5">
					{strips.map(({ c, off }) =>
						off ? (
							<ProblemStrip
								key={`dns-${c.id}`}
								tone="warn"
								title={`${off.host} does not point here yet`}
								cause={[
									off.dns.records.length > 0 && `It points to ${off.dns.records.join(', ')}.`,
									off.dns.fix ??
										'Where its DNS is kept, change it to point here; the certificate follows by itself.',
								]
									.filter(Boolean)
									.join(' ')}
							>
								{recordOf(off.dns.fix) && (
									<Button size="sm" onClick={() => copy(recordOf(off.dns.fix) ?? '')}>
										<CopyIcon aria-hidden="true" />
										Copy the record
									</Button>
								)}
							</ProblemStrip>
						) : (
							<ProblemStrip
								key={`cert-${c.id}`}
								tone="warn"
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
										<SparklesIcon aria-hidden="true" />
										Ask why
									</Button>
								)}
							</ProblemStrip>
						),
					)}
				</div>
			)}

			{all.length > 0 && (
				<div className="mt-5.5 flex flex-wrap items-center gap-2.5">
					<Seg
						label="Show"
						value={needs ? 'needs' : 'all'}
						options={[
							['all', 'All'],
							[
								'needs',
								<>
									Needs you
									<span className="ml-1 inline-flex h-4.25 items-center rounded-md bg-warn-soft px-1.5 text-tag font-medium text-warn-ink tabular-nums">
										{bad.length}
									</span>
								</>,
							],
						]}
						onChange={(v) => go({ needs: v === 'needs', open })}
					/>
					<span className="flex-1" />
					<span className="text-note text-ink-3 max-sm:hidden">
						90 days, newest on the right. Times in {zoneName()}.
					</span>
				</div>
			)}

			{all.length > 0 && (
				<LinedTable<Row>
					label="The addresses"
					className="mt-3.5"
					rows={rows}
					rowKey={(r) => r.c.id}
					emptyInside
					empty="Every address is answering, with its certificate in order."
					group={{
						of: (r) => r.app.id || r.app.name,
						head: (r) => (
							<span className="inline-flex items-center gap-2 text-ink">
								<AppTile name={r.app.name} row />
								{r.app.id ? (
									<Go
										href={`/${w.id}/apps/${r.app.slug ?? r.app.id}/domains`}
										className="text-ui font-semibold hover:text-brand"
									>
										{r.app.name}
									</Go>
								) : (
									<b className="text-ui font-semibold">{r.app.name}</b>
								)}
							</span>
						),
					}}
					rowClass={(r) => (open === r.c.id ? 'bg-brand-soft' : undefined)}
					detail={(r) =>
						open === r.c.id ? <Opened c={r.c} kind={kind(r.c.address)} close={() => go({ needs })} /> : null
					}
					cols={[
						{
							id: 'address',
							h: 'Address',
							w: 'minmax(220px, 1.4fr)',
							cell: ({ c }) => (
								<button
									type="button"
									aria-expanded={open === c.id}
									aria-label={c.address}
									onClick={() => go({ needs, open: open === c.id ? undefined : c.id })}
									className="flex w-full min-w-0 text-left text-ink after:absolute after:inset-0 after:content-['']"
								>
									<span className="block min-w-0">
										<b className="block truncate font-mono text-mono font-semibold">{c.address}</b>
										<small className="block text-fine text-ink-3">{kind(c.address)}</small>
									</span>
								</button>
							),
						},
						{
							id: 'state',
							h: 'State',
							w: 'minmax(150px, 1fr)',
							cell: ({ c }) => (
								<span>
									<StateWord tone={STATE[c.state].tone}>{STATE[c.state].word}</StateWord>
									{certWarn(c) && (
										<span className="ml-1 inline-flex items-center gap-1 text-note text-warn-ink">
											<LockIcon className="size-3" aria-hidden="true" />
											{certDays(c)} d
										</span>
									)}
								</span>
							),
						},
						{ id: 'days', h: '90 days', w: 'minmax(180px, 1.3fr)', cell: ({ c }) => <Bars days={c.days} /> },
						{
							id: 'up',
							h: 'Up',
							w: '76px',
							cell: ({ c }) => <span className="tabular-nums">{upShare(c.days)}</span>,
						},
						{
							id: 'ms',
							h: 'Answers',
							w: '80px',
							cell: ({ c }) =>
								c.lastMs != null ? (
									<span className="tabular-nums">{c.lastMs} ms</span>
								) : (
									<span className="text-ink-3">—</span>
								),
						},
						{
							id: 'open',
							h: '',
							hLabel: 'Open',
							w: '24px',
							cell: ({ c }) =>
								open === c.id ? (
									<ChevronDownIcon className="size-3.75 text-ink-3" aria-hidden="true" />
								) : (
									<ChevronRightIcon className="size-3.75 text-ink-3" aria-hidden="true" />
								),
						},
					]}
				/>
			)}
			{q.data && all.length === 0 && (
				<p className="mt-6 text-ink-2">No app has a public address yet, so there is nothing to check.</p>
			)}

			<div className="mt-10">
				<Checkins />
			</div>
		</div>
	)
}

/** One address, opened in place. */
function Opened({ c, kind, close }: { c: UptimeCheck; kind: string; close: () => void }) {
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
			tip: 'A GET to this path. An answer below 500 counts as up.',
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
			k: 'slow',
			label: 'Slow after',
			type: 'pick',
			value: 1000,
			opts: [[1000, '1 s']],
			soon: 'answers are not called slow yet.',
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
		<section aria-label={c.address} className="mb-4 mt-1 rounded-2xl px-5 py-4.5 ring-1 ring-line">
			<div className="flex flex-wrap items-center gap-x-3 gap-y-2">
				<b className="font-mono font-semibold break-all">{c.address}</b>
				<StateWord tone={st.tone}>{st.word}</StateWord>
				<span className="text-note text-ink-3">
					{c.serviceName}, {kind}
				</span>
				<span className="ml-auto flex items-center gap-1">
					<Button size="sm" variant="ghost" disabled title="Coming soon: asks it once now, alerting nobody.">
						Check now <Tag>Coming soon</Tag>
					</Button>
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
						{days != null ? `${days} days left` : 'Not known yet'}
					</dd>
					<dd className="text-note text-ink-3">Renews by itself at 30, Let’s Encrypt</dd>
				</div>
			</dl>

			{certWarn(c) && (
				<div className="mt-5 flex flex-wrap items-start gap-3 rounded-xl bg-warn-soft p-3.5">
					<LockIcon className="mt-0.5 size-4 shrink-0 text-warn-ink" aria-hidden="true" />
					<div className="min-w-0 flex-1">
						<p className="font-medium">Its certificate ends in {days} days</p>
						<p className="text-note text-ink-2">
							Stackstead renews it by itself at 30 days, so it should have renewed by now. Renewal is failing.
						</p>
					</div>
					<Button size="sm" disabled title="Coming soon: asks the proxy to answer the address and renew now.">
						Let Stackstead's proxy answer it, and renew <Tag>Coming soon</Tag>
					</Button>
				</div>
			)}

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
		</section>
	)
}
