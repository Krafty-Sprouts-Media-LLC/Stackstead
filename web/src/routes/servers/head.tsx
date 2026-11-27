// The head of one server's page, the same on each of its tabs: its name and
// state, its facts in a line (apps, size), what its helper reports (Helper,
// Docker, Proxy, Firewall), Show install command while it waits for its helper, and the
// tabs Overview, Terminal and Settings (redesign/v6 views/servers.js).
import { useQuery } from '@tanstack/react-query'
import { ServerIcon, SparklesIcon, TerminalSquareIcon } from 'lucide-react'
import { overviewQuery } from '@/api/overview'
import type { Server } from '@/api/types'
import { useOptionalAssistant } from '@/assistant/useAssistant'
import { Dot, type DotTone } from '@/components/dot'
import { Go } from '@/components/link'
import { StateWord } from '@/components/state'
import { Tabs } from '@/components/tabs'
import { Button, buttonVariants } from '@/components/ui/button'
import { ago } from '@/lib/format'
import { CONN, closedPorts, type Software, size, unreachable, usage, version } from '@/routes/servers/parts'
import { atLeast, useCurrentWorkspace } from '@/workspace'

/** A server's tabs. */
export type ServerTab = 'overview' | 'terminal' | 'settings'

/** The word beside a server's name: Healthy, Running with a full disk, or its connection state. */
export function serverState(s: Server): { tone: DotTone; word: string } {
	if (s.status === 'online' && unreachable(s as Server & Software))
		return { tone: 'warn', word: 'Running, but visitors cannot reach it' }
	const u = usage(s)
	if (u && u.disk >= 80) return { tone: 'warn', word: `Running, disk ${u.disk}% full` }
	const [tone, word] = CONN[s.status]
	return s.status === 'online' ? { tone, word: 'Healthy' } : { tone, word }
}

/** The header and tabs. onInstall opens the install command. */
export function ServerHead({ s, tab, onInstall }: { s: Server; tab: ServerTab; onInstall: () => void }) {
	const w = useCurrentWorkspace()
	const assistant = useOptionalAssistant()
	const st = serverState(s)
	const ov = useQuery(overviewQuery(w.id, '1h'))
	const apps = ov.data?.servers.find((x) => x.id === s.id)?.apps.length
	const sw = s as Server & Software
	// What the helper reports about the machine; a line it has not reported is left out.
	const checks: [string, DotTone, string][] = []
	if (s.status === 'online')
		checks.push(['Helper', 'ok', `Connected${s.agentVersion ? `, ${version(s.agentVersion)}` : ''}`])
	else if (s.status === 'offline') checks.push(['Helper', 'err', `Last reported ${ago(s.lastSeenAt)}`])
	else checks.push(['Helper', 'run', 'Waiting to connect'])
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
	const base = `/${w.id}/servers/${s.name}`
	return (
		<>
			<header className="flex flex-wrap items-start justify-between gap-4">
				<div className="flex min-w-0 items-start gap-3.5">
					<span
						className="grid size-11.5 shrink-0 place-items-center rounded-xl bg-sunken text-ink-2"
						aria-hidden="true"
					>
						<ServerIcon className="size-5" />
					</span>
					<div className="min-w-0">
						<div className="flex flex-wrap items-center gap-2.5">
							<h1 className="min-w-0 text-title font-semibold tracking-tight break-all">{s.name}</h1>
							<StateWord tone={st.tone} className="text-ui">
								{st.word}
							</StateWord>
						</div>
						<p className="mt-1 flex flex-wrap gap-x-4 gap-y-1 text-ink-2">
							{apps != null && (
								<span>
									{apps} {apps === 1 ? 'app' : 'apps'}
								</span>
							)}
							{size(s) && <span>{`${size(s)}${s.arch ? `, ${s.arch}` : ''}`}</span>}
							{s.hostname && <span className="font-mono text-ink-3 break-all">{s.hostname}</span>}
						</p>
						{s.status !== 'online' && <p className="mt-1 text-ink-2">{s.statusSentence}</p>}
					</div>
				</div>
				<div className="flex flex-wrap gap-2">
					{assistant && (
						<Button size="sm" variant="ghost" className="text-brand" onClick={() => assistant.setOpen(true)}>
							<SparklesIcon data-icon="inline-start" />
							Ask
						</Button>
					)}
					{s.status === 'waiting' && atLeast(w.role, 'admin') ? (
						<button type="button" className={buttonVariants({ size: 'sm' })} onClick={onInstall}>
							<TerminalSquareIcon aria-hidden="true" />
							Show install command
						</button>
					) : (
						atLeast(w.role, 'owner') && (
							<Go href={`${base}/terminal`} className={buttonVariants({ size: 'sm', variant: 'outline' })}>
								<TerminalSquareIcon aria-hidden="true" />
								Terminal
							</Go>
						)
					)}
				</div>
			</header>
			<p className="mt-4 flex flex-wrap gap-x-5 gap-y-1 text-note">
				{checks.map(([n, tone, v]) => (
					<span key={n} className="inline-flex items-center gap-1.5">
						<Dot tone={tone} />
						<b className="font-medium">{n}</b>
						<span className="text-ink-3">{v}</span>
					</span>
				))}
			</p>
			<Tabs
				label="Server sections"
				tabs={[
					['Overview', base, tab === 'overview'],
					...(atLeast(w.role, 'owner')
						? [['Terminal', `${base}/terminal`, tab === 'terminal'] as [string, string, boolean]]
						: []),
					['Settings', `${base}/settings`, tab === 'settings'],
				]}
			/>
		</>
	)
}
