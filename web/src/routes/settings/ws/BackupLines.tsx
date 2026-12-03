// The workspace's Settings, Backups (redesign/v6 settings.js, workspace.backups):
// where backups are kept, the night they run and how long they are kept (the
// default policy), and (the owner's ruling, 2026-11-23) the other policies and
// the recovery key. Storages, policies and the key open in a side panel. Test a
// restore is live (Phase 8 rest): every week, every month, or never.
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { type ReactNode, useState } from 'react'
import {
	backupsPath,
	keyQuery,
	type Policy,
	policiesQuery,
	post,
	storagesQuery,
	testsQuery,
} from '@/api/backups'
import { Confirm } from '@/components/confirm'
import { StateWord } from '@/components/state'
import { Button } from '@/components/ui/button'
import { Sheet, SheetContent, SheetHeader, SheetTitle } from '@/components/ui/sheet'
import { Key } from '@/routes/backups/Key'
import { Policies } from '@/routes/backups/Policies'
import { Storage } from '@/routes/backups/Storage'
import { askedToConfirm, removesIn } from '@/routes/backups/shared'
import type { Line } from '@/routes/settings/engine'
import { atLeast, useCurrentWorkspace } from '@/workspace'

type Panel = 'storage' | 'policies' | 'key' | null
const TITLE: Record<Exclude<Panel, null>, string> = {
	storage: 'Where backups are kept',
	policies: 'Policies',
	key: 'The recovery key',
}
const HOURS = Array.from({ length: 24 }, (_, h) => `${String(h).padStart(2, '0')}:00`)

/** The lines of Backups, and the side panel they open. */
export function useBackupLines(): { lines: Line[]; dialogs: ReactNode } {
	const w = useCurrentWorkspace()
	const qc = useQueryClient()
	const admin = atLeast(w.role, 'admin')
	const storages = useQuery(storagesQuery(w.id))
	const policies = useQuery(policiesQuery(w.id))
	const key = useQuery(keyQuery(w.id))
	const tests = useQuery(testsQuery(w.id))
	const [panel, setPanel] = useState<Panel>(null)
	const [lowering, setLowering] = useState<{ words: string; answer: (yes: boolean) => void } | null>(null)
	const def = (policies.data ?? []).find((p) => p.isDefault)
	const others = (policies.data ?? []).filter((p) => !p.isDefault)
	const ready = (storages.data ?? []).filter((s) => s.ready)
	const readonly = admin ? undefined : 'Owners and admins change it.'
	const saveDefault = async (change: Partial<Policy>) => {
		if (!def)
			throw new Error('There is no default policy yet: it is made when the first storage passes its test.')
		const p = { ...def, ...change }
		const ask = (words: string) => new Promise<boolean>((answer) => setLowering({ words, answer }))
		// Fewer points kept removes points at the next backup: ask first,
		// saying how many (#1271).
		let confirmLower = false
		let confirmedRemoves: number | undefined
		if (
			p.keepHourly < def.keepHourly ||
			p.keepDaily < def.keepDaily ||
			p.keepWeekly < def.keepWeekly ||
			p.keepMonthly < def.keepMonthly
		) {
			const r = (await post(`${backupsPath(w.id)}/policies/${def.id}/lowering`, {
				keepHourly: p.keepHourly,
				keepDaily: p.keepDaily,
				keepWeekly: p.keepWeekly,
				keepMonthly: p.keepMonthly,
			})) as { lowers: boolean; removes?: number; words?: string }
			if (r.lowers) {
				const yes = await ask(r.words ?? 'This keeps fewer restore points than before.')
				if (!yes) throw new Error('Not changed: the restore points there are now are kept.')
				confirmLower = true
				confirmedRemoves = r.removes
			}
		}
		const put = () =>
			post(
				`${backupsPath(w.id)}/policies/${def.id}`,
				{
					confirmLower,
					confirmedRemoves,
					name: p.name,
					every: p.every,
					hours: p.hours,
					at: p.at,
					at2: p.at2,
					days: p.days,
					monthDay: p.monthDay,
					keepHourly: p.keepHourly,
					keepDaily: p.keepDaily,
					keepWeekly: p.keepWeekly,
					keepMonthly: p.keepMonthly,
					storageIds: p.storageIds,
				},
				'PUT',
			)
		for (;;) {
			try {
				await put()
				break
			} catch (e) {
				// Backups ran meanwhile and more points would go, or the server
				// found points this screen did not: say how many, ask again (#1290).
				const words = askedToConfirm(e)
				if (!words) throw e
				if (!(await ask(words))) throw new Error('Not changed: the restore points there are now are kept.')
				confirmLower = true
				confirmedRemoves = removesIn(words)
			}
		}
		await qc.invalidateQueries({ queryKey: ['backups', w.id] })
	}
	const manage = (p: Exclude<Panel, null>, word = 'Manage') => (
		<Button size="sm" variant="outline" onClick={() => setPanel(p)}>
			{word}
		</Button>
	)

	const lines: Line[] = [
		{
			k: 'bk-store',
			label: 'Kept in',
			type: 'custom',
			tip: 'Off the servers, so a lost server does not take its backups with it. Each storage gets its own copy.',
			render: () => (
				<span className="flex min-w-0 items-center gap-3">
					<span className={ready.length ? 'min-w-0 truncate' : 'text-ink-3'}>
						{ready.length ? `${ready.map((s) => s.name).join(', ')}, encrypted` : 'No storage yet'}
					</span>
					{admin && manage('storage', ready.length ? 'Manage' : 'Add storage')}
				</span>
			),
		},
	]
	// One time every day: a plan with two times or chosen days is changed in Policies (#987).
	if (def?.every === 'day' && !def.at2 && !def.days?.length)
		lines.push({
			k: 'bk-at',
			label: 'Every night at',
			type: 'pick',
			value: def.at,
			def: '03:00',
			opts: HOURS.map((h) => [h, `${h} UTC`]),
			tip: 'When the default policy runs. Services on another policy follow theirs.',
			apply: 'now',
			readonly,
			save: (v) => saveDefault({ at: String(v) }),
		})
	// Nightly points to keep: a weekly or monthly plan makes none (#987).
	if (def && (def.every === 'day' || def.every === 'hour'))
		lines.push({
			k: 'bk-keep',
			label: 'Kept for',
			type: 'pick',
			value: def.keepDaily,
			def: 7,
			opts: [
				[7, '7 nights'],
				[14, '14 nights'],
				[30, '30 nights'],
			],
			tip: 'Older nightly backups are removed after this. Points you keep for good are never removed.',
			apply: 'now',
			readonly,
			save: (v) => saveDefault({ keepDaily: Number(v) }),
		})
	lines.push(
		{
			k: 'bk-policies',
			label: 'Other policies',
			type: 'custom',
			tip: 'Services that need another rhythm, such as every hour, follow a policy of their own.',
			render: () => (
				<span className="flex items-center gap-3">
					<span className="text-ink-2">{others.length ? others.map((p) => p.name).join(', ') : 'None'}</span>
					{admin && manage('policies')}
				</span>
			),
		},
		{
			k: 'bk-key',
			label: 'The recovery key',
			type: 'custom',
			tip: 'The one key that opens every backup. Your servers hold it; owners keep the recovery kit somewhere else.',
			render: () => (
				<span className="flex items-center gap-3">
					{key.data && (
						<StateWord tone={key.data.made ? 'ok' : 'off'}>{key.data.made ? 'Made' : 'Not yet'}</StateWord>
					)}
					{manage('key', 'Open')}
				</span>
			),
		},
		{
			k: 'bk-test',
			label: 'Test a restore',
			type: 'pick',
			value: tests.data?.setting ?? 'week',
			def: 'week',
			opts: [
				['week', 'Every week'],
				['month', 'Every month'],
				['never', 'Never'],
			],
			tip: 'Restores the newest backup into a throwaway copy and checks it opens. A backup never tested is a hope.',
			apply: 'now',
			readonly,
			save: async (v) => {
				await post(`${backupsPath(w.id)}/tests`, { setting: String(v) }, 'PUT')
				await qc.invalidateQueries({ queryKey: ['backups', w.id] })
			},
		},
	)
	return {
		lines,
		dialogs: (
			<>
				<Confirm
					open={lowering !== null}
					onOpenChange={(o) => {
						if (!o && lowering) {
							lowering.answer(false)
							setLowering(null)
						}
					}}
					title="Keep fewer restore points?"
					desc={lowering?.words ?? ''}
					action="Keep fewer"
					onConfirm={async () => {
						lowering?.answer(true)
						setLowering(null)
					}}
				/>
				<Sheet open={panel !== null} onOpenChange={(o) => !o && setPanel(null)}>
					<SheetContent side="right" className="w-full overflow-y-auto sm:max-w-3xl">
						<SheetHeader>
							<SheetTitle>{panel ? TITLE[panel] : ''}</SheetTitle>
						</SheetHeader>
						<div className="px-4 pb-6">
							{panel === 'storage' && <Storage />}
							{panel === 'policies' && <Policies />}
							{panel === 'key' && <Key />}
						</div>
					</SheetContent>
				</Sheet>
			</>
		),
	}
}
