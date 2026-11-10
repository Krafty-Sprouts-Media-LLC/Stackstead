// Service settings (demo v4 service-settings.tsx): one page with a list of
// sections. Setting changes are staged (PATCH .../settings) and go live
// together with the next deploy from the dashboard; domains, the deploy
// group and the danger zone apply at once. Developers and above only.
import { useQuery } from '@tanstack/react-query'
import { type ReactNode, useState } from 'react'
import { toast } from 'sonner'
import { type HealthKind, type Service, type ServiceSettings, stagedQuery } from '@/api/apps'
import { api } from '@/api/client'
import { FormError } from '@/auth/layout'
import { Pick } from '@/components/confirm'
import { A, Hint, Panel, Status } from '@/components/kit'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Spinner } from '@/components/ui/spinner'
import { Switch } from '@/components/ui/switch'
import { cn } from '@/lib/utils'
import { useCurrentWorkspace } from '@/workspace'
import { dur, toGo, useRefreshService, wsPath } from './queries'
import { DangerZone, DeployBehaviour, splitCommand } from './settings/Behaviour'
import { DomainsSection } from './settings/Domains'
import { SourceSection } from './settings/Source'
import { VariablesSection } from './settings/Variables'
import { Field, Rows } from './settings/words'

const SECTIONS: [id: string, label: string, keys: string[]][] = [
	['source', 'Source', ['image', 'tag']],
	['variables', 'Variables', []],
	['domains', 'Domains', []],
	['health', 'Health check', ['health']],
	['resources', 'Resources & copies', ['replicas', 'cpu', 'memoryBytes', 'oneCopyAtATime', 'stopGrace']],
	['network', 'Network & ports', ['port', 'ports', 'command']],
	['schedule', 'Schedule', ['schedule']],
	['deploy', 'Deploy behaviour', []],
	['danger', 'Danger zone', []],
]

/** Stages a change to a service's settings, image or tag. */
function useStage(s: Service) {
	const w = useCurrentWorkspace()
	const refresh = useRefreshService()
	const [busy, setBusy] = useState(false)
	const [error, setError] = useState('')
	const save = async (body: { settings?: Partial<ServiceSettings>; image?: string; tag?: string }) => {
		setBusy(true)
		setError('')
		try {
			await api(`${wsPath(w.id)}/services/${s.id}/settings`, { method: 'PATCH', body })
			toast('Staged. It goes live with the next deploy from the dashboard.')
			await refresh(w.id, s.id, s.environmentId)
		} catch (e) {
			setError(e instanceof Error ? e.message : 'Nothing was staged. Try again.')
		} finally {
			setBusy(false)
		}
	}
	return { busy, error, save }
}

/** A section's Stage button and its error. */
function StageButton({
	busy,
	disabled,
	onClick,
}: {
	busy: boolean
	disabled?: boolean
	onClick: () => void
}) {
	return (
		<Button size="sm" disabled={busy || disabled} onClick={onClick}>
			{busy && <Spinner data-icon="inline-start" />}
			Stage changes
		</Button>
	)
}

/** The Settings tab. */
export function SettingsTab({ s }: { s: Service }) {
	const w = useCurrentWorkspace()
	const staged = useQuery(stagedQuery(w.id, s.environmentId))
	const mine = (staged.data ?? []).filter((c) => c.serviceId === s.id)
	const [active, setActive] = useState('source')
	const stagedIn = (keys: string[]) =>
		mine.some(
			(c) =>
				(c.kind === 'settings' && keys.includes(c.target)) || (c.kind === 'image' && keys.includes('image')),
		)
	const badge = (id: string): ReactNode => {
		const keys = SECTIONS.find(([k]) => k === id)?.[2] ?? []
		if (id === 'variables')
			return mine.some((c) => c.kind === 'variable') ? <Status tone="warn">Staged</Status> : null
		return stagedIn(keys) ? <Status tone="warn">Staged</Status> : null
	}

	return (
		<div className="grid gap-6 lg:grid-cols-[200px_1fr]">
			<nav aria-label="Settings sections" className="hidden lg:block">
				<div className="sticky top-28 space-y-0.5">
					{SECTIONS.map(([id, l]) => (
						<a
							key={id}
							href={`#set-${id}`}
							onClick={(e) => {
								e.preventDefault()
								setActive(id)
								document.getElementById(`set-${id}`)?.scrollIntoView({ behavior: 'smooth', block: 'start' })
							}}
							aria-current={active === id ? 'true' : undefined}
							className={cn(
								'block rounded px-2 py-1 text-[13px] text-muted-foreground hover:text-foreground',
								active === id && 'bg-muted font-medium text-foreground',
								id === 'danger' && 'text-rose-700 dark:text-rose-400',
							)}
						>
							{l}
						</a>
					))}
					<Hint className="px-2 pt-3 text-[11px]">
						Setting changes are staged. Nothing goes live until you deploy them from the bar at the top.
					</Hint>
					{mine.length > 0 && (
						<p className="px-2 pt-1 text-[12px]">
							<Status tone="warn">
								{mine.length} staged change{mine.length > 1 ? 's' : ''}
							</Status>
						</p>
					)}
				</div>
			</nav>

			<div className="min-w-0 space-y-5">
				<SourceSection s={s} badge={badge('source')} registry={<RegistrySource s={s} />} />
				<VariablesSection s={s} />
				<DomainsSection s={s} />
				<HealthSection s={s} badge={badge('health')} />
				<ResourcesSection s={s} badge={badge('resources')} />
				<NetworkSection s={s} badge={badge('network')} />
				<ScheduleSection s={s} badge={badge('schedule')} />
				<DeployBehaviour s={s} />
				<DangerZone s={s} />
			</div>
		</div>
	)
}

/* ---------- Source ---------- */

function RegistrySource({ s }: { s: Service }) {
	const st = useStage(s)
	const [image, setImage] = useState(s.image)
	const [tag, setTag] = useState(s.tag)
	const host =
		s.image.includes('/') && s.image.split('/')[0].includes('.') ? s.image.split('/')[0] : 'docker.io'
	return (
		<Panel
			id="set-registry"
			title="Image from a registry"
			hint="The image this service runs. A new image or tag is staged; CI and registry watching change only the tag."
			actions={
				<StageButton
					busy={st.busy}
					disabled={(image === s.image && tag === s.tag) || !image.trim() || !tag.trim()}
					onClick={() => st.save({ image: image.trim(), tag: tag.trim() })}
				/>
			}
		>
			<Rows>
				<Field label="Image" htmlFor="set-image" help="Without the tag, for example ghcr.io/your-org/app.">
					<Input
						id="set-image"
						className="h-8 font-mono text-[12px]"
						value={image}
						onChange={(e) => setImage(e.target.value)}
					/>
				</Field>
				<Field label="Tag" htmlFor="set-tag" help="The version to run, for example v2.3.1 or latest.">
					<Input
						id="set-tag"
						className="h-8 w-48 font-mono text-[12px]"
						value={tag}
						onChange={(e) => setTag(e.target.value)}
					/>
				</Field>
				<Field label="Registry" help="Private registries need a credential in Settings, Integrations.">
					<p className="text-[13px]">
						<span className="font-mono text-[12px]">{host}</span>{' '}
						<span className="text-muted-foreground">
							A saved registry credential for this host is used by itself when the image is pulled.
						</span>
					</p>
				</Field>
			</Rows>
			<FormError>{st.error}</FormError>
		</Panel>
	)
}

/* ---------- Health check ---------- */

const HEALTH: [HealthKind, string][] = [
	['http', 'http: a path answers'],
	['tcp', 'tcp: the port accepts connections'],
	['exec', 'command: exits with 0'],
	['image', "the image's own check"],
	['stays-up', 'stays up for 10 seconds (weak)'],
]

function HealthSection({ s, badge }: { s: Service; badge: ReactNode }) {
	const st = useStage(s)
	const h = s.settings.health
	const [kind, setKind] = useState<HealthKind>(h.kind)
	const [path, setPath] = useState(h.path ?? '/')
	const [port, setPort] = useState(String(h.port ?? s.settings.port ?? ''))
	const [cmd, setCmd] = useState((h.command ?? []).join(' '))
	const [timeout, setTimeout_] = useState(dur(h.timeout))
	const goTimeout = toGo(timeout)
	const stage = () =>
		st.save({
			settings: {
				health: {
					kind,
					...(kind === 'http' ? { path } : {}),
					...(kind === 'http' || kind === 'tcp' ? { port: Number(port) || undefined } : {}),
					...(kind === 'exec' ? { command: splitCommand(cmd) } : {}),
					timeout: goTimeout ?? h.timeout,
				},
			},
		})
	return (
		<Panel
			id="set-health"
			title={<span className="inline-flex items-center gap-2">Health check {badge}</span>}
			hint="Decides when a new version is ready. Visitors switch only after it passes."
			actions={<StageButton busy={st.busy} disabled={!goTimeout} onClick={stage} />}
		>
			<Rows>
				<Field label="Check">
					<div className="space-y-2">
						<div className="flex flex-wrap gap-2">
							<Pick
								label="Health check kind"
								value={kind}
								onChange={(v) => setKind(v as HealthKind)}
								options={HEALTH}
								className="w-64"
							/>
							{kind === 'http' && (
								<Input
									aria-label="Health check path"
									className="h-8 w-48 font-mono text-[12px]"
									value={path}
									onChange={(e) => setPath(e.target.value)}
								/>
							)}
							{(kind === 'http' || kind === 'tcp') && (
								<Input
									aria-label="Health check port"
									className="h-8 w-24 text-[13px]"
									value={port}
									onChange={(e) => setPort(e.target.value.replace(/\D/g, ''))}
								/>
							)}
							{kind === 'exec' && (
								<Input
									aria-label="Health check command"
									className="h-8 w-64 font-mono text-[12px]"
									placeholder="pg_isready"
									value={cmd}
									onChange={(e) => setCmd(e.target.value)}
								/>
							)}
						</div>
						{kind === 'image' && (
							<p className="text-[12px] text-muted-foreground">
								Uses the HEALTHCHECK written into the image. If the image has none, the deploy says so and
								uses "stays up for 10 seconds".
							</p>
						)}
						{kind === 'stays-up' && (
							<p className="text-[12px]">
								<Status tone="warn">Weak</Status>{' '}
								<span className="text-muted-foreground">
									Only checks that it does not stop in its first 10 seconds. A version that starts but cannot
									answer requests still goes live.
								</span>
							</p>
						)}
					</div>
				</Field>
				<Field
					label="Wait at most"
					htmlFor="set-health-timeout"
					help="How long a new version may take to pass, before the deploy fails. Default 5 min, up to 60 min."
				>
					<Input
						id="set-health-timeout"
						className="h-8 w-28 text-[13px]"
						value={timeout}
						onChange={(e) => setTimeout_(e.target.value)}
					/>
					{!goTimeout && <p className="mt-1 text-[12px] text-destructive">Write it like 30 s or 5 min.</p>}
				</Field>
			</Rows>
			<FormError>{st.error}</FormError>
		</Panel>
	)
}

/* ---------- Resources and copies ---------- */

function ResourcesSection({ s, badge }: { s: Service; badge: ReactNode }) {
	const st = useStage(s)
	const v = s.settings
	const [replicas, setReplicas] = useState(String(v.replicas))
	const [cpu, setCpu] = useState(v.cpu ? String(v.cpu) : '')
	const [mem, setMem] = useState(v.memoryBytes ? String(Math.round(v.memoryBytes / 1024 ** 2)) : '')
	const [one, setOne] = useState(!!v.oneCopyAtATime)
	const [grace, setGrace] = useState(dur(v.stopGrace))
	const goGrace = toGo(grace)
	const n = Number(replicas)
	const ok = Number.isInteger(n) && n >= 0 && n <= 20 && !!goGrace && (cpu === '' || Number(cpu) > 0)
	return (
		<Panel
			id="set-resources"
			title={<span className="inline-flex items-center gap-2">Resources & copies {badge}</span>}
			hint="Limits stop one service from slowing down everything else on the server."
			actions={
				<StageButton
					busy={st.busy}
					disabled={!ok}
					onClick={() =>
						st.save({
							settings: {
								replicas: n,
								cpu: cpu === '' ? 0 : Number(cpu),
								memoryBytes: mem === '' ? 0 : Math.round(Number(mem) * 1024 ** 2),
								oneCopyAtATime: one,
								stopGrace: goGrace ?? v.stopGrace,
							},
						})
					}
				/>
			}
		>
			<Rows>
				<Field
					label="Copies"
					htmlFor="set-replicas"
					help="More copies share traffic and keep the app up during restarts. Up to 20."
				>
					<Input
						id="set-replicas"
						className="h-8 w-20 text-[13px]"
						value={replicas}
						onChange={(e) => setReplicas(e.target.value.replace(/\D/g, ''))}
					/>
				</Field>
				<Field label="CPU limit" htmlFor="set-cpu" help="In cores. Leave empty for no limit.">
					<div className="flex items-center gap-2">
						<Input
							id="set-cpu"
							className="h-8 w-20 text-[13px]"
							value={cpu}
							onChange={(e) => setCpu(e.target.value.replace(/[^\d.]/g, ''))}
						/>
						<span className="text-[13px] text-muted-foreground">cores</span>
					</div>
				</Field>
				<Field
					label="Memory limit"
					htmlFor="set-mem"
					help="If the app goes over it, it is restarted. Leave empty for no limit."
				>
					<div className="flex items-center gap-2">
						<Input
							id="set-mem"
							className="h-8 w-24 text-[13px]"
							value={mem}
							onChange={(e) => setMem(e.target.value.replace(/\D/g, ''))}
						/>
						<span className="text-[13px] text-muted-foreground">MB</span>
					</div>
				</Field>
				<Field
					label="One copy at a time"
					help="Off by default: the new copy starts next to the old one, so there is no downtime."
				>
					<div className="space-y-2">
						<Switch aria-label="One copy at a time" checked={one} onCheckedChange={setOne} />
						{one ? (
							<p className="text-[13px]">
								<Status tone="warn">Downtime on each deploy</Status>{' '}
								<span className="text-muted-foreground">
									Stops the old copy before starting the new one: a few seconds of downtime on each deploy.
									For apps that must never run twice, such as one using a SQLite file or a lock.
								</span>
							</p>
						) : (
							<Hint>
								For apps that must never run twice, such as one using a SQLite file or a lock, turn this on.
							</Hint>
						)}
					</div>
				</Field>
				<Field
					label="Graceful stop"
					htmlFor="set-grace"
					help="How long a copy gets to finish open requests after it is asked to stop, before it is stopped hard. Default 30 s, up to 60 min."
				>
					<Input
						id="set-grace"
						className="h-8 w-28 text-[13px]"
						value={grace}
						onChange={(e) => setGrace(e.target.value)}
					/>
					{!goGrace && <p className="mt-1 text-[12px] text-destructive">Write it like 30 s or 5 min.</p>}
				</Field>
			</Rows>
			<FormError>{st.error}</FormError>
		</Panel>
	)
}

/* ---------- Network and published ports ---------- */

type Port = NonNullable<ServiceSettings['ports']>[number]

function NetworkSection({ s, badge }: { s: Service; badge: ReactNode }) {
	const st = useStage(s)
	const v = s.settings
	const [port, setPort] = useState(v.port ? String(v.port) : '')
	const [cmd, setCmd] = useState((v.command ?? []).join(' '))
	const [ports, setPorts] = useState<Port[]>(v.ports ?? [])
	const [host, setHost] = useState('')
	const [inner, setInner] = useState(v.port ? String(v.port) : '')
	const [proto, setProto] = useState('tcp')
	const [portError, setPortError] = useState('')
	const addPort = () => {
		const h = Number(host)
		const c = Number(inner)
		if (!Number.isInteger(h) || h < 1 || h > 65535 || !Number.isInteger(c) || c < 1 || c > 65535)
			return setPortError('Enter ports between 1 and 65535.')
		if (h === 80 || h === 443)
			return setPortError('Ports 80 and 443 belong to the web proxy. Add a domain instead.')
		if (ports.some((p) => p.host === h && (p.proto ?? 'tcp') === proto))
			return setPortError(`${h}/${proto} is already published.`)
		setPortError('')
		setPorts((x) => [...x, { host: h, container: c, proto }])
		setHost('')
	}
	return (
		<Panel
			id="set-network"
			title={<span className="inline-flex items-center gap-2">Network & ports {badge}</span>}
			actions={
				<StageButton
					busy={st.busy}
					onClick={() =>
						st.save({
							settings: { port: Number(port) || 0, command: splitCommand(cmd), ports },
						})
					}
				/>
			}
		>
			<Rows>
				<Field
					label="Port the app listens on"
					htmlFor="set-port"
					help="Web traffic for its domains goes here. Leave empty for apps without a web side."
				>
					<Input
						id="set-port"
						className="h-8 w-24 text-[13px]"
						value={port}
						onChange={(e) => setPort(e.target.value.replace(/\D/g, ''))}
					/>
				</Field>
				<Field label="Internal address" help="Other services in this environment reach it here.">
					<span className="font-mono text-[13px]">
						{s.name}
						{port ? `:${port}` : ''}
					</span>
				</Field>
				<Field label="Command" htmlFor="set-cmd" help="Leave empty to run the image's own command.">
					<Input
						id="set-cmd"
						className="h-8 font-mono text-[12px]"
						value={cmd}
						onChange={(e) => setCmd(e.target.value)}
					/>
				</Field>
				<Field
					label="Published ports"
					help="Opens a port on the server straight to the app, around the web proxy. Only for traffic that is not web, such as SMTP or MQTT."
				>
					{ports.length === 0 ? (
						<p className="text-[13px] text-muted-foreground">
							No published ports. The app is reached through its web address only.
						</p>
					) : (
						<ul className="space-y-1.5">
							{ports.map((p) => (
								<li
									key={`${p.host}/${p.proto ?? 'tcp'}`}
									className="flex flex-wrap items-center gap-2 text-[13px]"
								>
									<span className="font-mono text-[12px]">
										{p.host} → {p.container}/{p.proto ?? 'tcp'}
									</span>
									<Status tone="warn">This port is open to the internet.</Status>
									<Button
										size="xs"
										variant="ghost"
										aria-label={`Remove port ${p.host}`}
										onClick={() => setPorts((x) => x.filter((y) => y !== p))}
									>
										Remove
									</Button>
								</li>
							))}
						</ul>
					)}
					<div className="mt-2 flex flex-wrap items-center gap-2">
						<Input
							aria-label="Port on the server"
							className="h-8 w-24 text-[13px]"
							placeholder="2525"
							value={host}
							onChange={(e) => setHost(e.target.value.replace(/\D/g, ''))}
						/>
						<span className="text-[13px] text-muted-foreground">to</span>
						<Input
							aria-label="Port in the app"
							className="h-8 w-24 text-[13px]"
							value={inner}
							onChange={(e) => setInner(e.target.value.replace(/\D/g, ''))}
						/>
						<Pick
							label="Protocol"
							value={proto}
							onChange={setProto}
							options={[
								['tcp', 'tcp'],
								['udp', 'udp'],
							]}
							className="w-20"
						/>
						<Button size="sm" variant="outline" className="h-8" onClick={addPort}>
							Add port
						</Button>
					</div>
					{portError && <p className="mt-1 text-[12px] text-destructive">{portError}</p>}
				</Field>
			</Rows>
			<FormError>{st.error}</FormError>
		</Panel>
	)
}

/* ---------- Schedule ---------- */

const CRON = /^(\S+\s+){4}\S+$/

function ScheduleSection({ s, badge }: { s: Service; badge: ReactNode }) {
	const w = useCurrentWorkspace()
	const st = useStage(s)
	const live = s.settings.schedule ?? ''
	const [on, setOn] = useState(!!live)
	const [cron, setCron] = useState(live || '0 3 * * *')
	const next = on ? cron.trim() : ''
	return (
		<Panel
			id="set-schedule"
			title={<span className="inline-flex items-center gap-2">Schedule {badge}</span>}
			hint="A service with a schedule is not kept running. It starts for each run and stops when the command exits."
			actions={
				<StageButton
					busy={st.busy}
					disabled={next === live || (on && !CRON.test(next))}
					onClick={() => st.save({ settings: { schedule: next } })}
				/>
			}
		>
			<Rows>
				<Field
					label="Run on a schedule"
					help="If a run is still going when the next one is due, the next one is skipped."
				>
					<div className="flex flex-wrap items-center gap-3">
						<Switch aria-label="Run on a schedule" checked={on} onCheckedChange={setOn} />
						{live && (
							<A
								to="/w/$ws/services/$id"
								params={{ ws: w.id, id: s.id }}
								search={{ tab: 'runs' }}
								className="text-[13px]"
							>
								See its runs
							</A>
						)}
					</div>
				</Field>
				{on && (
					<Field
						label="When"
						htmlFor="set-cron"
						help="Five-field cron, like 0 3 * * * for every day at 03:00, in the server's time zone."
					>
						<Input
							id="set-cron"
							className="h-8 w-48 font-mono text-[13px]"
							value={cron}
							onChange={(e) => setCron(e.target.value)}
						/>
						{!CRON.test(cron.trim()) && (
							<p className="mt-1 text-[12px] text-destructive">
								Write five fields, like 0 3 * * * or */15 * * * *.
							</p>
						)}
					</Field>
				)}
			</Rows>
			<FormError>{st.error}</FormError>
		</Panel>
	)
}
