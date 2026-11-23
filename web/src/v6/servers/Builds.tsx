// A server's builds (design 6.2, v6): the limits builds run within, each beside
// the default for the server's size, changed or reset by owners and admins;
// the build cache in use of its cap, with a way to clear it; and the builds
// running now.
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { type ReactNode, useState } from 'react'
import { toast } from 'sonner'
import { api } from '@/api/client'
import type { Server } from '@/api/types'
import { FormError } from '@/auth/layout'
import { Confirm } from '@/components/confirm'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { gb } from '@/lib/format'
import { atLeast, useCurrentWorkspace } from '@/workspace'
import { Section } from '../section'

/** One server's build limits (internal/servers BuildLimits). */
export type BuildLimits = { cpu: number; memoryBytes: number; cacheBytes: number; slots: number }

/** What GET .../servers/{id} says about builds. */
export type ServerBuilds = {
	limits: BuildLimits
	defaults: BuildLimits
	cacheUsedBytes: number
	running: { service: string; deploymentId: string; startedAt: string }[]
}

const GiB = 1024 ** 3
const HINT =
	'Images built from Git are built on this server, inside these limits, so the apps it runs keep their share.'

/** Sizes as people read them: "9 GB", "1.6 GB". */
const size = (n: number) => gb(n).replace('.0 ', ' ')
const cpus = (n: number) => `${n} CPU${n === 1 ? '' : 's'}`
const slots = (n: number) => `${n} at a time`

/** A row: its label and a quiet line under it on the left, its value on the right. */
function Row({ label, help, children }: { label: string; help?: ReactNode; children: ReactNode }) {
	return (
		<div className="grid gap-1.5 py-3 sm:grid-cols-3 sm:gap-4">
			<div className="min-w-0">
				<p className="text-ui font-medium">{label}</p>
				{help && <p className="mt-0.5 text-note text-ink-3">{help}</p>}
			</div>
			<div className="min-w-0 text-ui sm:col-span-2">{children}</div>
		</div>
	)
}

/** The Builds section of a server's settings. */
export function BuildsSection({ s }: { s: Server & { builds?: ServerBuilds } }) {
	const w = useCurrentWorkspace()
	const qc = useQueryClient()
	const b = s.builds
	const admin = atLeast(w.role, 'admin')
	const [cpu, setCpu] = useState(String(b?.limits.cpu ?? ''))
	const [mem, setMem] = useState(b ? String(+(b.limits.memoryBytes / GiB).toFixed(1)) : '')
	const [slot, setSlot] = useState(String(b?.limits.slots ?? ''))
	const [cache, setCache] = useState(b ? String(Math.round(b.limits.cacheBytes / GiB)) : '')
	const [clearing, setClearing] = useState(false)
	const path = `/api/v1/workspaces/${w.id}/servers/${s.id}`
	const refresh = () => qc.invalidateQueries({ queryKey: ['servers', w.id, s.id] })

	const save = useMutation({
		mutationFn: () =>
			api(`${path}/build-limits`, {
				method: 'PUT',
				body: {
					cpu: Number(cpu),
					memoryBytes: Math.round(Number(mem) * GiB),
					slots: Number(slot),
					cacheBytes: Math.round(Number(cache) * GiB),
				},
			}),
		onSuccess: async () => {
			await refresh()
			toast.success('Saved. The next builds use these limits.')
		},
	})
	const reset = useMutation({
		mutationFn: () => api(`${path}/build-limits`, { method: 'DELETE' }),
		onSuccess: async () => {
			await refresh()
			toast.success("Builds follow the defaults for this server's size again.")
		},
	})

	if (!b)
		return (
			<Section title="Builds">
				<p className="text-ink-2">
					This server has not said its size yet, so it does not build. It does once its helper reports.
				</p>
			</Section>
		)

	const row = (label: string, value: string, def: string, input?: ReactNode) => (
		<Row label={label} help={`Default ${def}`}>
			<div className="flex items-center gap-3">{admin && input ? input : <span>{value}</span>}</div>
		</Row>
	)
	const num = (id: string, label: string, v: string, set: (v: string) => void, unit: string) => (
		<span className="inline-flex items-center gap-2">
			<Input
				id={id}
				aria-label={label}
				className="h-8 w-24"
				inputMode="decimal"
				value={v}
				onChange={(e) => set(e.target.value)}
			/>
			<span className="text-ink-3">{unit}</span>
		</span>
	)

	return (
		<>
			<Section
				title="Builds"
				hint={HINT}
				action={
					admin && (
						<div className="flex flex-wrap items-center gap-2">
							<Button size="sm" variant="ghost" disabled={reset.isPending} onClick={() => reset.mutate()}>
								Reset to defaults
							</Button>
							<Button size="sm" disabled={save.isPending} onClick={() => save.mutate()}>
								Save build limits
							</Button>
						</div>
					)
				}
			>
				<div className="divide-y divide-line border-t border-line">
					{row(
						'CPU',
						cpus(b.limits.cpu),
						cpus(b.defaults.cpu),
						num('build-cpu', 'CPUs for builds', cpu, setCpu, 'CPUs'),
					)}
					{row(
						'Memory',
						size(b.limits.memoryBytes),
						size(b.defaults.memoryBytes),
						num('build-mem', 'Memory for builds', mem, setMem, 'GB'),
					)}
					{row(
						'Builds at once',
						slots(b.limits.slots),
						slots(b.defaults.slots),
						num('build-slots', 'Builds at once', slot, setSlot, 'at a time'),
					)}
					{row(
						'Build cache',
						size(b.limits.cacheBytes),
						size(b.defaults.cacheBytes),
						num('build-cache', 'Build cache size', cache, setCache, 'GB'),
					)}
					<Row
						label="Cache in use"
						help="Old layers go first once the cache is full, and are never removed while a build runs."
					>
						<div className="flex flex-wrap items-center gap-3">
							<span>
								{size(b.cacheUsedBytes)} of {size(b.limits.cacheBytes)}
							</span>
							{admin && (
								<Button size="sm" variant="outline" onClick={() => setClearing(true)}>
									Clear the build cache
								</Button>
							)}
						</div>
					</Row>
					<Row label="Building now">
						{b.running.length === 0 ? (
							<span className="text-ink-3">Nothing is building.</span>
						) : (
							<ul>
								{b.running.map((r) => (
									<li key={r.deploymentId + r.service} className="break-all">
										{r.service}
									</li>
								))}
							</ul>
						)}
					</Row>
				</div>
				<FormError>{save.error?.message ?? reset.error?.message}</FormError>
			</Section>
			<Confirm
				open={clearing}
				onOpenChange={setClearing}
				title="Clear the build cache?"
				desc="The next builds on this server start from nothing and take longer. Builds running now finish first."
				action="Clear the cache"
				onConfirm={async () => {
					await api(`${path}/build-cache`, { method: 'DELETE' })
					await refresh()
					toast.success('The build cache is being cleared.')
				}}
			/>
		</>
	)
}
