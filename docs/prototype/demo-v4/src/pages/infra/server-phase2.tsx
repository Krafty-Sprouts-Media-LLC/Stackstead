// Phase 2 parts of the server pages: software versions (helper, Docker Engine,
// web proxy), the helper's update state, what runs on a server (including the
// control server when it shares the machine), and the instance admin's
// "Helper updates" card that updates every server in stages.
import { PauseIcon, PlayIcon } from 'lucide-react'
import { useEffect } from 'react'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { Progress } from '@/components/ui/progress'
import { A, Hint, Panel, Status, Tag, type Tone } from '../../components/kit'
import type { Server, Service } from '../../data/types'
import { useApp } from '../../state'
import { conn, Row, Rows } from './common'
import { DOCKER_VERSION, HELPER_LATEST, type HelperState, helperState, helperVersion, PROXY_VERSION, runsControl, setP2, useP2 } from './phase2'

const HELPER: Record<HelperState, [Tone, (v: string) => string]> = {
	current: ['ok', () => 'Up to date'],
	available: ['idle', (v) => `Update available (v${v})`],
	updating: ['run', () => 'Updating'],
	updated: ['ok', () => 'Updated'],
}

/** Up to date, Update available (v0.2.0), Updating or Updated. */
export function HelperWord({ s }: { s: Server }) {
	const p = useP2()
	const [tone, word] = HELPER[helperState(p, s)]
	return <Status tone={tone}>{word(HELPER_LATEST)}</Status>
}

/** The servers list's Software column. */
export function SoftwareCell({ s }: { s: Server }) {
	const p = useP2()
	if (conn(s) === 'waiting') return <span className="text-[12px] text-muted-foreground">Not known yet</span>
	return (
		<div className="whitespace-nowrap">
			<div className="flex items-center gap-2">
				<span className="text-[12px]">Helper v{helperVersion(p, s)}</span>
				<HelperWord s={s} />
			</div>
			<div className="text-[12px] text-muted-foreground">
				Docker {DOCKER_VERSION}, {PROXY_VERSION}
			</div>
		</div>
	)
}

/** "Runs the control server too", under a server's name. */
export function ControlNote({ s }: { s: Server }) {
	if (!runsControl(s)) return null
	return (
		<div className="mt-0.5">
			<Tag>Runs the control server too</Tag>
		</div>
	)
}

/** The Helper fact on the server page. */
export function helperFact(p: ReturnType<typeof useP2>, s: Server): string {
	const c = conn(s)
	if (c === 'waiting') return 'Not connected yet'
	const [, word] = HELPER[helperState(p, s)]
	return `v${helperVersion(p, s)}, ${c === 'offline' ? `last seen ${s.seen}` : s.seen}. ${word(HELPER_LATEST)}`
}

/** What runs on a server: the helper, Docker, the web proxy, the control server, apps. */
export function WhatRunsHere({ s, svcs }: { s: Server; svcs: Service[] }) {
	const p = useP2()
	const c = conn(s)
	const apps = svcs.filter((x) => x.kind === 'app')
	const dbs = svcs.filter((x) => x.kind === 'database')
	const appsOn = s.role !== 'Builds'
	const last = c === 'offline' ? ' (last reported)' : ''
	if (c === 'waiting')
		return (
			<Panel title="What runs here" className="mt-5">
				<p className="text-[13px] text-muted-foreground">Versions appear once the helper connects: the helper itself, Docker Engine and the web proxy.</p>
			</Panel>
		)
	return (
		<Panel title="What runs here" className="mt-5" hint="Stackstead installs and keeps these up to date. Apps and databases are yours.">
			<Rows>
				<Row label="Stackstead helper" help="Connects out to the control server and does the work on this machine.">
					<span className="inline-flex flex-wrap items-center gap-2">
						v{helperVersion(p, s)}
						{last}
						<HelperWord s={s} />
					</span>
				</Row>
				<Row label="Docker Engine">
					{DOCKER_VERSION}
					{last}
				</Row>
				<Row label="Web proxy" help="Serves your addresses and gets their HTTPS certificates.">
					{PROXY_VERSION}
					{last}
				</Row>
				{runsControl(s) && (
					<Row label="Control server">
						<p>Runs the control server too.</p>
						{appsOn && <p className="text-muted-foreground">Apps run beside the control server; its web proxy serves the dashboard.</p>}
					</Row>
				)}
				<Row label="Your services">
					{svcs.length ? (
						<A to={`#/server/${s.id}?tab=services`}>
							{apps.length} app{apps.length === 1 ? '' : 's'}, {dbs.length} database{dbs.length === 1 ? '' : 's'}
						</A>
					) : (
						<span className="text-muted-foreground">{s.role === 'Builds' ? 'None: this server only builds images.' : 'None yet.'}</span>
					)}
				</Row>
			</Rows>
		</Panel>
	)
}

/** The Connection panel's "Update helper" button, aware of the update state. */
export function UpdateHelperButton({ s }: { s: Server }) {
	const p = useP2()
	const { update } = useApp()
	const h = helperState(p, s)
	const c = conn(s)
	if (h === 'available')
		return (
			<div className="flex flex-wrap items-center gap-2">
				<Button
					size="sm"
					variant="outline"
					disabled={c !== 'online'}
					onClick={() => {
						setP2((x) => {
							x.helperDone[s.id] = true
						})
						update((w) => {
							w.activity.unshift({ t: 'now', day: 'Today', actor: 'user', who: 'Kingsley', what: `updated the helper to v${HELPER_LATEST}`, target: s.id })
						})
						toast.success(`The helper on ${s.name} updated to v${HELPER_LATEST}. The download matched its checksum; services kept running.`)
					}}
				>
					Update to v{HELPER_LATEST}
				</Button>
				{c !== 'online' && <span className="text-[12px] text-muted-foreground">Updates once the server is back online.</span>}
			</div>
		)
	if (h === 'updating')
		return (
			<Button size="sm" variant="outline" disabled>
				Updating
			</Button>
		)
	return (
		<Button size="sm" variant="outline" disabled={c === 'waiting'} onClick={() => toast(`The helper on ${s.name} is up to date (v${helperVersion(p, s)}).`)}>
			Check for update
		</Button>
	)
}

/** Instance admins only: the staged rollout of a new helper to every server. */
export function HelperUpdatesCard() {
	const p = useP2()
	const r = p.rollout
	useEffect(() => {
		if (r.state !== 'running') return
		const t = setInterval(() => {
			setP2((s) => {
				const x = s.rollout
				if (x.state !== 'running') return
				x.updated = Math.min(x.total, x.updated + 2)
				if (!x.failed && x.updated >= 5) {
					x.state = 'stopped'
					x.failed = true
				} else if (x.updated >= x.total) x.state = 'done'
			})
		}, 6000)
		return () => clearInterval(t)
	}, [r.state])
	const set = (state: typeof r.state) =>
		setP2((s) => {
			s.rollout.state = state
		})
	const word: [Tone, string] =
		r.state === 'running' ? ['run', 'Updating'] : r.state === 'paused' ? ['idle', 'Paused'] : r.state === 'stopped' ? ['err', 'Stopped'] : ['ok', 'Finished']
	return (
		<Panel
			className="mb-5"
			title={
				<span className="inline-flex flex-wrap items-center gap-2">
					Helper updates <Tag>Instance admin</Tag>
				</span>
			}
			hint="Only instance admins see this. It covers every server on this installation, in every workspace."
			actions={
				r.state === 'running' ? (
					<Button
						size="sm"
						variant="outline"
						onClick={() => {
							set('paused')
							toast('Paused. Servers that are updating finish; no new ones start.')
						}}
					>
						<PauseIcon data-icon="inline-start" />
						Pause
					</Button>
				) : r.state === 'paused' || r.state === 'stopped' ? (
					<Button
						size="sm"
						variant="outline"
						onClick={() => {
							set('running')
							toast('Resumed. The next stage starts now.')
						}}
					>
						<PlayIcon data-icon="inline-start" />
						Resume
					</Button>
				) : undefined
			}
		>
			<div className="space-y-2 text-[13px]">
				<div className="flex flex-wrap items-center gap-2">
					<span className="font-medium">Helper v{HELPER_LATEST}</span>
					<Status tone={word[0]}>{word[1]}</Status>
				</div>
				{r.state === 'done' ? (
					<p>
						All {r.total} servers run v{HELPER_LATEST}.
					</p>
				) : (
					<p>
						Updating in stages: one server first, then up to a quarter at a time. {r.updated} of {r.total} servers updated.
					</p>
				)}
				<Progress value={(r.updated / r.total) * 100} aria-label="Servers updated" />
				{r.state === 'stopped' && <p className="text-destructive">Stopped: a server could not update: the download does not match its checksum. Resume when fixed.</p>}
				{r.state === 'paused' && <p className="text-muted-foreground">Paused. Servers keep running their current helper until you resume.</p>}
				<Hint>A server that is offline updates when it comes back. A helper that fails to start goes back to the version it had.</Hint>
			</div>
		</Panel>
	)
}
