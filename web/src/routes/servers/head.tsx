// The head of one server's page, the same on each of its tabs: its name and
// state, its facts in a line (apps, address), its Terminal and Add app on the Overview, Show install
// command while it waits for its helper, what its helper says is wrong on the other tabs, and the
// tabs Overview, Logs (the helper's own log, #880), Terminal and Settings (the v6 drawing views/servers.js).
import { useQuery } from '@tanstack/react-query'
import { type Alert, alertsQuery } from '@/api/alerts'
import { overviewQuery } from '@/api/overview'
import type { Server } from '@/api/types'
import { useOptionalAssistant } from '@/assistant/useAssistant'
import { copy } from '@/components/copy'
import type { DotTone } from '@/components/dot'
import { Glyph } from '@/components/glyph'
import { Go } from '@/components/link'
import { Tabs } from '@/components/tabs'
import { Button, buttonVariants } from '@/components/ui/button'
import { ago, chartTime, when } from '@/lib/format'
import { type Check, MachineHead } from '@/routes/servers/machine-head'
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

/** What the helper reports about the machine; a line it has not reported is left out. */
export function serverChecks(s: Server): Check[] {
	const sw = s as Server & Software
	const checks: Check[] = []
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
	return checks
}

/** The header and tabs. onInstall opens the install command. */
export function ServerHead({ s, tab, onInstall }: { s: Server; tab: ServerTab; onInstall: () => void }) {
	const w = useCurrentWorkspace()
	const assistant = useOptionalAssistant()
	const alerts = useQuery(alertsQuery(w.id))
	const st = serverState(s, 'head', diskForecast(alerts.data, s.id))
	const ov = useQuery(overviewQuery(w.id, '1h'))
	const apps = ov.data?.servers.find((x) => x.id === s.id)?.apps.length
	const base = `/${w.id}/servers/${s.name}`
	return (
		<>
			<MachineHead
				name={s.name}
				state={st}
				meta={
					<>
						<span>App server{apps != null && ` · ${apps} ${apps === 1 ? 'app' : 'apps'}`}</span>
						{s.ip && (
							<button
								type="button"
								className="inline-flex items-center gap-1.5 font-medium text-brand hover:underline"
								aria-label={`Copy the address ${s.ip}`}
								onClick={() => copy(s.ip ?? '')}
							>
								{s.ip}
								<Glyph name="copy" size="sm" />
							</button>
						)}
					</>
				}
				notes={
					<>
						{s.status !== 'online' && <p className="mt-1 text-ink-2">{s.statusSentence}</p>}
						{s.moveDamaged && (
							<p role="alert" className="mt-1 max-w-2xl text-note text-warn-ink">
								{s.moveDamaged}
							</p>
						)}
					</>
				}
				checks={
					tab === 'overview' ? [] : serverChecks(s).filter(([, tone]) => tone !== 'ok' && tone !== 'off')
				}
				actions={
					<>
						{assistant && (
							<Button variant="ghost" className="text-brand" onClick={() => assistant.setOpen(true)}>
								<Glyph name="sparkle" />
								Ask AI
							</Button>
						)}
						{tab === 'overview' && s.status !== 'waiting' && atLeast(w.role, 'owner') && (
							<Go href={`${base}/terminal`} className={buttonVariants({ variant: 'outline' })}>
								<Glyph name="terminal" />
								Terminal
							</Go>
						)}
						{tab === 'overview' && s.status !== 'waiting' && atLeast(w.role, 'admin') && (
							<Go href={`/${w.id}/new/app?server=${s.id}`} className={buttonVariants()}>
								<Glyph name="plus" />
								Add app
							</Go>
						)}
						{s.status === 'waiting' && atLeast(w.role, 'admin') && (
							<Button size="sm" onClick={onInstall}>
								<Glyph name="terminal" size="sm" />
								Show install command
							</Button>
						)}
					</>
				}
			/>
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
