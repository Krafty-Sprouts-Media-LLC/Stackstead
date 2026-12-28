// An app's Settings, Notifications (alert routing, issue 426, spec section 9):
// first where this app's outages go right now, in one sentence; then whether
// the app matters less, who else is told, which copy is production, and for
// each other copy whether it is quiet (waits for the morning) or as loud as
// production. Data at risk always wakes, whatever is set here. Under the
// first line sit the limits a person set on this app (Phase 8 rest), each with
// Change and Remove, and Add a limit.
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { XIcon } from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'
import type { Project } from '@/api/apps'
import { api } from '@/api/client'
import { type Limit, limitsQuery, removeLimit } from '@/api/limits'
import type { Member } from '@/api/types'
import { Button } from '@/components/ui/button'
import { emptyLimit, type LimitDraft, LimitSheet } from '@/routes/apps/part/settings/LimitForm'
import { MoveProductionSheet } from '@/routes/apps/part/settings/MoveProduction'
import type { Line } from '@/routes/settings/engine'
import { membersQuery } from '@/routes/settings/members'
import { type AppNotify, appNotifyQuery } from '@/routes/settings/notify'
import { atLeast, useCurrentWorkspace } from '@/workspace'

/** The lines of an app's Notifications section. */
export function useAppNotify(p: Project): Line[] {
	const w = useCurrentWorkspace()
	const qc = useQueryClient()
	const dev = atLeast(w.role, 'developer')
	const q = useQuery(appNotifyQuery(w.id, p.id))
	const members = useQuery({ ...membersQuery(w.id), enabled: dev })
	const limits = useQuery(limitsQuery(w.id, p.id))
	const [draft, setDraft] = useState<LimitDraft | null>(null)
	const [moving, setMoving] = useState(false)
	const a = q.data
	const notDev = dev ? undefined : 'Developers and above change it.'
	const set = async (body: Partial<{ mattersLess: boolean; people: string[]; loudEnvIds: string[] }>) => {
		await api(`/api/v1/workspaces/${w.id}/projects/${p.id}/notifications`, { method: 'PUT', body })
		await qc.invalidateQueries({ queryKey: ['notifications', w.id] })
	}
	// The people list saves outside a settings line, so it says a failure itself (#2411).
	const setPeople = (people: string[]) =>
		set({ people }).catch((e) => {
			toast.error('Who is told was not changed', { description: e instanceof Error ? e.message : String(e) })
		})
	if (!a)
		return [
			{
				k: 'nWhere',
				label: 'Its outages go to',
				type: 'info',
				text: q.isError ? 'Could not read this app’s notifications.' : 'Loading…',
			},
		]
	const change = (l: Limit): LimitDraft => ({
		id: l.id,
		environmentId: l.environmentId,
		serviceId: l.serviceId,
		measure: l.measure,
		direction: l.direction,
		value: String(l.value),
		minutes: String(l.minutes),
		level: l.level,
	})
	const remove = async (l: Limit) => {
		try {
			await removeLimit(w.id, p.id, l.id)
			await qc.invalidateQueries({ queryKey: ['projects', w.id, p.id, 'limits'] })
			toast.success('Limit removed', { description: l.line })
		} catch (e) {
			toast.error('The limit was not removed', { description: e instanceof Error ? e.message : String(e) })
		}
	}
	const limitLines: Line[] = (limits.data ?? []).map((l) => ({
		k: `nLimit-${l.id}`,
		label: l.line,
		type: 'custom',
		tip: `A limit you set: you hear when it stays past it for ${l.minutes} minutes. Set by ${l.createdBy ?? 'someone who has since left'}.`,
		render: () =>
			dev ? (
				<span className="flex items-center gap-2">
					<Button
						variant="outline"
						size="sm"
						aria-label={`Change: ${l.line}`}
						onClick={() => setDraft(change(l))}
					>
						Change
					</Button>
					<Button variant="ghost" size="sm" aria-label={`Remove: ${l.line}`} onClick={() => void remove(l)}>
						Remove
					</Button>
				</span>
			) : null,
	}))
	if (dev)
		limitLines.push({
			k: 'nAddLimit',
			label: 'Add a limit',
			type: 'action',
			cta: 'Add a limit',
			tip: 'Tell me when requests, response time, errors, CPU or memory stay past a number you choose.',
			run: () => setDraft(emptyLimit(p)),
			after: () => <LimitSheet p={p} draft={draft} onClose={() => setDraft(null)} />,
		})
	const loud = (x: AppNotify) =>
		x.environments.filter((e) => e.loud && e.id !== x.productionEnvId).map((e) => e.id)
	const people = a.people.map((x) => x.userId)
	const addable = (members.data ?? []).filter((m: Member) => !people.includes(m.userId))
	const lines: Line[] = [
		{
			k: 'nWhere',
			label: 'Its outages go to',
			type: 'info',
			hint: 'From the workspace',
			tip: 'Outages of the production copy wake people, at any hour. Data at risk always wakes, for every app and copy.',
			text: <span className="text-ink-2">{a.outageSentence}</span>,
		},
		...limitLines,
		{
			k: 'nLess',
			label: 'This app matters less',
			type: 'switch',
			value: a.mattersLess,
			def: false,
			apply: 'now',
			readonly: notDev,
			tip: 'Its outages wait for the morning, like Tell me today. Data at risk still wakes. For a side project whose downtime can wait.',
			save: (v) => set({ mattersLess: Boolean(v) }),
		},
		{
			k: 'nPeople',
			label: 'Also tell',
			type: 'custom',
			tip: 'People of the workspace for whom this app’s alerts are theirs: with Only what is mine, they hear about it. Just keep it is never emailed.',
			render: () => (
				<span className="flex min-w-0 flex-wrap items-center justify-end gap-2">
					{a.people.length === 0 && <span className="text-ink-3">Nobody added</span>}
					{a.people.map((x) => (
						<span
							key={x.userId}
							className="inline-flex items-center gap-1 rounded-md border border-line px-2 py-0.5 text-ink-2"
						>
							{x.email}
							{dev && (
								<button
									type="button"
									aria-label={`Stop telling ${x.email}`}
									className="text-ink-3 hover:text-ink"
									onClick={() => void setPeople(people.filter((id) => id !== x.userId))}
								>
									<XIcon className="size-3.5" />
								</button>
							)}
						</span>
					))}
					{dev && addable.length > 0 && (
						<select
							aria-label="Add a person to tell"
							value=""
							onChange={(e) => e.target.value && void setPeople([...people, e.target.value])}
							className="h-8 rounded-lg border border-line bg-surface px-2 text-ui"
						>
							<option value="">Add a person…</option>
							{addable.map((m) => (
								<option key={m.userId} value={m.userId}>
									{m.email}
								</option>
							))}
						</select>
					)}
				</span>
			),
		},
	]
	if (a.environments.length > 0) {
		const prod = a.environments.find((e) => e.id === a.productionEnvId)
		const owner = atLeast(w.role, 'owner')
		lines.push({
			k: 'nProd',
			label: 'Production is',
			type: 'custom',
			// Production decides its parts' bare addresses (#1351) and which
			// secrets previews may get (#1306): owners only, and moving it shows
			// what moves first.
			readonly: owner ? undefined : 'Only an owner changes it.',
			tip: 'The copy whose outages wake people, and whose parts get the bare addresses. Other copies are quiet unless you make them as loud.',
			render: () => (
				<span className="flex items-center gap-3">
					<span className="font-medium">{prod?.name ?? 'None'}</span>
					{owner && (a.environments.length > 1 || !prod) && (
						<Button variant="outline" size="sm" onClick={() => setMoving(true)}>
							Move production
						</Button>
					)}
				</span>
			),
			after: () => (
				<MoveProductionSheet
					p={p}
					open={moving}
					current={a.productionEnvId}
					copies={a.environments}
					onClose={() => setMoving(false)}
				/>
			),
		})
	}
	for (const e of a.environments) {
		if (e.id === a.productionEnvId) continue
		lines.push({
			k: `nEnv-${e.id}`,
			label: `${e.name} copy`,
			type: 'pick',
			value: e.loud ? 'loud' : 'quiet',
			def: 'quiet',
			opts: [
				['quiet', 'Quiet (waits for the morning)'],
				['loud', 'As loud as production'],
			],
			apply: 'now',
			readonly: notDev,
			tip: 'A copy other than production is quiet by default: its outages wait for the morning. Data at risk still wakes.',
			save: (v) => {
				const others = loud(a).filter((id) => id !== e.id)
				return set({ loudEnvIds: v === 'loud' ? [...others, e.id] : others })
			},
		})
	}
	return lines
}
