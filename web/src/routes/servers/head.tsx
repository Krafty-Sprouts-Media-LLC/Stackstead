// The head of one server's page, the same on each of its tabs: its name and
// state, its facts in a line (apps, size), what its helper reports (Helper,
// Docker, Proxy, Firewall), Show install command while it waits for its helper, and the
// tabs Overview, Logs (the helper's own log, #880), Terminal and Settings (redesign/v6 views/servers.js).
import { useQuery } from '@tanstack/react-query'
import { CopyIcon, ServerIcon, SparklesIcon, TerminalSquareIcon } from 'lucide-react'
import { type Alert, alertsQuery } from '@/api/alerts'
import { overviewQuery } from '@/api/overview'
import type { Server } from '@/api/types'
import { useOptionalAssistant } from '@/assistant/useAssistant'
import { copy } from '@/components/copy'
import { Dot, type DotTone } from '@/components/dot'
import { hueStyle } from '@/components/lane'
import { StateWord } from '@/components/state'
import { Tabs } from '@/components/tabs'
import { Button, buttonVariants } from '@/components/ui/button'
import { ago, chartTime, when } from '@/lib/format'
import { CONN, closedPorts, type Software, unreachable, usage, version } from '@/routes/servers/parts'
import { atLeast, useCurrentWorkspace } from '@/workspace'

/** A server's tabs. */
export type ServerTab = 'overview' | 'logs' | 'terminal' | 'settings'

/**
 * The word beside a server's name: Healthy, a full disk, or its connection state. In its own header
 * the drawing says "Running, disk 81% full" and "Running, but visitors cannot reach it"; in a row of
 * a list it says "Disk 81% full" and "Visitors cannot reach it".
 */
export function serverState(
	s: Server,
	where: 'head' | 'row' = 'row',
	forecast?: Pick<Alert, 'severity' | 'fullInDays'>,
): { tone: DotTone; word: string } {
	const head = where === 'head'
	const online = s.status === 'online'
	if (online && unreachable(s as Server & Software))
		return { tone: 'warn', word: head ? 'Running, but visitors cannot reach it' : 'Visitors cannot reach it' }
	// A forecast within days is red whatever the percentage says; one weeks away is amber (#1798).
	if (online && forecast?.severity === 'outage')
		return {
			tone: 'err',
			word:
				forecast.fullInDays == null ? 'Disk filling fast' : `Disk full in ${daysLeft(forecast.fullInDays)}`,
		}
	const u = usage(s)
	if (u && u.disk >= 80)
		return { tone: 'warn', word: head ? `Running, disk ${u.disk}% full` : `Disk ${u.disk}% full` }
	const [tone, word] = CONN[s.status]
	// One story (#1798): never Healthy beside an open disk forecast.
	if (online && forecast) return { tone: 'warn', word: 'Healthy · disk filling' }
	return online ? { tone, word: 'Healthy' } : { tone, word }
}

/** Days left as people say it: "about 2 days", "about 1 day", "less than a day". */
const daysLeft = (days: number) =>
	days < 1 ? 'less than a day' : Math.round(days) === 1 ? 'about 1 day' : `about ${Math.round(days)} days`

/** The open disk forecast of one server among the open alerts, if there is one (#1798). */
export const diskForecast = (alerts: Alert[] | undefined, serverId: string): Alert | undefined =>
	alerts?.find((a) => a.state === 'open' && a.kind === 'disk-filling' && a.subjectId === serverId)

/** The header and tabs. onInstall opens the install command. */
export function ServerHead({ s, tab, onInstall }: { s: Server; tab: ServerTab; onInstall: () => void }) {
	const w = useCurrentWorkspace()
	const assistant = useOptionalAssistant()
	const alerts = useQuery(alertsQuery(w.id))
	const st = serverState(s, 'head', diskForecast(alerts.data, s.id))
	const ov = useQuery(overviewQuery(w.id, '1h'))
	const apps = ov.data?.servers.find((x) => x.id === s.id)?.apps.length
	const sw = s as Server & Software
	// What the helper reports about the machine; a line it has not reported is left out.
	const checks: [string, DotTone, string][] = []
	const lastReported = ago(s.lastSeenAt) === 'just now' ? 'a moment ago' : ago(s.lastSeenAt)
	if (s.status === 'online')
		checks.push(['Helper', 'ok', `Connected${s.agentVersion ? `, ${version(s.agentVersion)}` : ''}`])
	else if (s.status === 'reconnecting')
		checks.push(['Helper', 'warn', `Reconnecting, last reported ${lastReported}`])
	else if (s.status === 'offline') checks.push(['Helper', 'err', `Last reported ${lastReported}`])
	else checks.push(['Helper', 'run', 'Waiting to connect'])
	const from = checks.length
	if (sw.dockerVersion)
		checks.push([
			'Docker',
			sw.dockerBehind ? 'warn' : 'ok',
			sw.dockerBehind ? `${sw.dockerVersion}, behind` : sw.dockerVersion,
		])
	// The proxy as visitors see it (#455): it answers from outside, or which ports do not.
	if (sw.reach && !sw.reach.reached)
		checks.push([
			'Proxy',
			sw.reach.serves ? 'err' : 'warn',
			`Not answering from outside on ${closedPorts(sw.reach)}`,
		])
	else if (sw.reach?.serves) checks.push(['Proxy', 'ok', 'Answers from outside'])
	else if (sw.caddyVersion) checks.push(['Proxy', 'ok', sw.caddyVersion])
	// The server's own firewall (#456), when its helper found one.
	if (sw.firewall?.kind)
		checks.push([
			'Firewall',
			sw.firewall.closed ? 'warn' : 'ok',
			sw.firewall.closed ? `${sw.firewall.kind}, 80 and 443 closed` : `${sw.firewall.kind}, 80 and 443 open`,
		])
	// What the helper reports about the machine is as of its last report: while it is silent it is
	// greyed and says when, not shown green as if it were checked now (#1953).
	if (s.status !== 'online' && s.status !== 'waiting' && s.lastSeenAt) {
		// With the day when it was long ago, so "as of 09:10" is never yesterday's; a date past the week.
		const long = Date.now() - Date.parse(s.lastSeenAt) > 20 * 3_600_000
		const at = long ? when(s.lastSeenAt) : chartTime(s.lastSeenAt, false)
		for (let i = from; i < checks.length; i++)
			checks[i] = [checks[i][0], 'off', `${checks[i][2]}, as of ${at}`]
	}
	const base = `/${w.id}/servers/${s.name}`
	return (
		<>
			<header className="flex flex-wrap items-start justify-between gap-4.5">
				<div className="flex min-w-0 items-center gap-3.5">
					<span
						className="hue-tile grid size-11.5 shrink-0 place-items-center rounded-tile"
						style={hueStyle(220)}
						aria-hidden="true"
					>
						<ServerIcon className="size-4.5" />
					</span>
					<div className="min-w-0">
						<h1 className="flex min-w-0 flex-wrap items-center gap-3 text-title font-semibold tracking-tight break-all max-md:text-title-s">
							{s.name}{' '}
							<StateWord tone={st.tone} className="text-more">
								{st.word}
							</StateWord>
						</h1>
						<p className="mt-1.25 flex flex-wrap gap-x-4 gap-y-1 text-ui text-ink-3">
							{apps != null && (
								<span>
									{apps} {apps === 1 ? 'app' : 'apps'}
								</span>
							)}
							{s.ip && (
								<button
									type="button"
									className="inline-flex items-center gap-1.5 font-mono hover:text-ink"
									aria-label={`Copy the address ${s.ip}`}
									onClick={() => copy(s.ip ?? '')}
								>
									{s.ip}
									<CopyIcon className="size-3.75" aria-hidden="true" />
								</button>
							)}
						</p>
						{s.status !== 'online' && <p className="mt-1 text-ink-2">{s.statusSentence}</p>}
						{s.moveDamaged && (
							<p role="alert" className="mt-1 max-w-2xl text-note text-warn-ink">
								{s.moveDamaged}
							</p>
						)}
						<p className="mt-2 flex flex-wrap gap-x-4 gap-y-1 text-note">
							{checks.map(([n, tone, v]) => (
								<span key={n} className="inline-flex items-center gap-1.5">
									<Dot tone={tone} />
									<b className="font-medium">{n}</b>
									<span className="text-ink-3">{v}</span>
								</span>
							))}
						</p>
					</div>
				</div>
				<div className="flex flex-wrap gap-2">
					{assistant && (
						<Button variant="ghost" className="text-brand" onClick={() => assistant.setOpen(true)}>
							<SparklesIcon data-icon="inline-start" />
							Ask
						</Button>
					)}
					{s.status === 'waiting' && atLeast(w.role, 'admin') && (
						<button type="button" className={buttonVariants({ size: 'sm' })} onClick={onInstall}>
							<TerminalSquareIcon aria-hidden="true" />
							Show install command
						</button>
					)}
				</div>
			</header>
			<Tabs
				label="Server sections"
				tabs={[
					['Overview', base, tab === 'overview'],
					// The helper's own log (#880), for admins and owners.
					...(atLeast(w.role, 'admin')
						? [['Logs', `${base}/logs`, tab === 'logs'] as [string, string, boolean]]
						: []),
					...(atLeast(w.role, 'owner')
						? [['Terminal', `${base}/terminal`, tab === 'terminal'] as [string, string, boolean]]
						: []),
					['Settings', `${base}/settings`, tab === 'settings'],
				]}
			/>
		</>
	)
}
