// A database's Memory & CPU, Stop and Start, and Protect from deletion
// (#1034), as redesign/v7 settings2.js draws them (SETTINGS.pdb's Memory &
// CPU, and s2Danger for a database). Each one saves at once on the server,
// which records it in Activity.
import { type ReactNode, useState } from 'react'
import { toast } from 'sonner'
import type { Service } from '@/api/apps'
import { api } from '@/api/client'
import { Confirm } from '@/components/confirm'
import { engineOf } from '@/routes/apps/part/database/queries'
import type { Line } from '@/routes/settings/engine'

const MB = 1024 ** 2
const SIZES = [0, 128, 256, 384, 512, 768, 1024, 1536, 2048, 3072, 4096]
/** PostgreSQL needs 256 MB to start and back up; Redis and Valkey 64 MB (the server refuses less). */
const floorMb = (s: Service) => (engineOf(s).engine === 'postgres' ? 256 : 64)
const CPUS = [0, 0.5, 1, 2, 4]

export function fmtMb(m: number) {
	return m >= 1024 ? `${m / 1024} GB` : `${m} MB`
}

export function cpuWord(c: number) {
	return c === 0 ? 'No limit' : c === 0.5 ? 'Half a CPU' : c === 1 ? '1 CPU' : `${c} CPUs`
}

export type ControlDeps = {
	ws: string
	app: string
	admin: boolean
	owner: boolean
	/** Called after a change, to read the part again. */
	refresh: () => Promise<unknown>
	/** Asks before Stop. */
	askStop: (s: Service) => void
	/** Sends a request; throws with the server's words when it is refused. */
	send?: (path: string, method: string, body?: unknown) => Promise<unknown>
}

const sendWith = (d: ControlDeps) =>
	d.send ?? ((path: string, method: string, body?: unknown) => api(path, { method, body }))

/** A database's Memory & CPU lines. */
export function sizeLines(s: Service, d: ControlDeps): Line[] {
	const path = `/api/v1/workspaces/${d.ws}/databases/${s.id}/size`
	const mem = Math.round((s.settings.memoryBytes ?? 0) / MB)
	const cpu = s.settings.cpu ?? 0
	const readonly = d.admin ? undefined : 'Owners and admins change it.'
	const save = async (body: { memoryBytes?: number; cpu?: number }) => {
		await sendWith(d)(path, 'PUT', body)
		await d.refresh()
	}
	return [
		{
			k: 'mem',
			label: 'Memory',
			type: 'pick',
			apply: 'restart',
			value: mem,
			def: 0,
			readonly,
			opts: [...new Set([...SIZES.filter((m) => m === 0 || m >= floorMb(s)), mem])]
				.sort((a, b) => a - b)
				.map((m) => [m, m ? fmtMb(m) : 'No limit']),
			tip: `The most memory ${s.name} may use; above it, it is restarted. A change restarts it once (or applies when it starts again, while stopped); its data stays.`,
			save: (v) => save({ memoryBytes: Number(v) * MB }),
		},
		{
			k: 'cpu',
			label: 'CPU limit',
			type: 'pick',
			apply: 'restart',
			value: cpu,
			def: 0,
			readonly,
			opts: [...new Set([...CPUS, cpu])].sort((a, b) => a - b).map((c) => [c, cpuWord(c)]),
			tip: 'The most CPU it may use, so one busy part cannot slow its neighbours.',
			save: (v) => save({ cpu: Number(v) }),
		},
	]
}

/** A database's Danger zone lines before Delete: Protect from deletion, and Stop (or Start, while stopped). */
export function dangerLines(s: Service, d: ControlDeps): Line[] {
	const send = sendWith(d)
	const base = `/api/v1/workspaces/${d.ws}/databases/${s.id}`
	const stopped = !!s.settings.paused
	const started = !!s.liveSettings
	return [
		{
			k: 'protect',
			label: 'Protect from deletion',
			type: 'switch',
			value: s.protected !== false,
			def: true,
			apply: 'now',
			readonly: d.owner ? undefined : 'Only owners change it, as only owners delete apps.',
			tip: 'Delete is hidden until this is off. On by itself for a database.',
			save: async (v) => {
				await send(`${base}/protect`, 'PUT', { on: !!v })
				await d.refresh()
			},
		},
		...(!started
			? []
			: stopped
				? [
						{
							k: 'stop',
							label: `Start ${s.name}`,
							type: 'action' as const,
							cta: 'Start',
							readonly: d.admin ? undefined : 'Owners and admins start it.',
							tip: 'It is stopped. Its data and settings were kept; it starts as it was.',
							run: d.admin
								? () =>
										void send(`${base}/start`, 'POST')
											.then(() => {
												toast.success(`${s.name} is starting`)
												return d.refresh()
											})
											.catch((e: Error) => toast.error(e.message))
								: undefined,
						},
					]
				: [
						{
							k: 'stop',
							label: `Stop ${s.name}`,
							type: 'action' as const,
							cta: 'Stop',
							readonly: d.admin ? undefined : 'Owners and admins stop it.',
							tip: 'Its data and settings are kept. Start it again here.',
							run: d.admin ? () => d.askStop(s) : undefined,
						},
					]),
	]
}

/** The Stop confirm: as drawn (s2StopPart), plus what it means for the parts that use it. */
export function useStopDatabase(
	ws: string,
	app: string,
	refresh: () => Promise<unknown>,
): {
	ask: (s: Service) => void
	dialog: ReactNode
} {
	const [stopping, setStopping] = useState<Service | null>(null)
	return {
		ask: setStopping,
		dialog: (
			<Confirm
				open={!!stopping}
				onOpenChange={(o) => !o && setStopping(null)}
				title={`Stop ${stopping?.name ?? 'it'}?`}
				desc={`Only ${stopping?.name ?? 'it'} stops; the rest of ${app} keeps running, but the parts that use ${stopping?.name ?? 'it'} cannot reach it until it starts again. Its data and settings are kept.`}
				action={`Stop ${stopping?.name ?? 'it'}`}
				onConfirm={async () => {
					if (!stopping) return
					await api(`/api/v1/workspaces/${ws}/databases/${stopping.id}/stop`, { method: 'POST' })
					toast.success(`${stopping.name} stopped`, { description: 'Its data and settings are kept.' })
					setStopping(null)
					await refresh()
				}}
			/>
		),
	}
}
