// An app's preview rules as setting lines, opened by Change beside its previews on Environments
// (the v7 drawing environments.js previewSettings; #1306, decision 0019; their one home, #2463). Only what the server does is
// drawn: the switch, the copy they come from, when they go, the password,
// how many at once and pull requests from outside. "Which parts" and
// "Sleep" are not built, so they are not drawn. Owners and admins change
// them; everyone else sees them.
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { type ReactNode, useState } from 'react'
import type { Project } from '@/api/apps'
import {
	type PreviewLogin,
	previewRulesQuery,
	type RulesChange,
	revealPreviewPassword,
	setPreviewRules,
} from '@/api/previews'
import { Confirm } from '@/components/confirm'
import { copy } from '@/components/copy'
import { Button } from '@/components/ui/button'
import type { Line } from '@/routes/settings/engine'

/** The rules' lines, and the dialog the password line opens. */
export function usePreviewLines(
	ws: string,
	p: Project,
	admin: boolean,
): { lines: Line[]; dialog: ReactNode } {
	const qc = useQueryClient()
	const rules = useQuery(previewRulesQuery(ws, p.id))
	const [login, setLogin] = useState<PreviewLogin | null>(null)
	const [renewing, setRenewing] = useState(false)
	const r = rules.data
	const readonly = admin ? undefined : 'Only an owner or admin changes how previews work.'
	const save = async (change: RulesChange) => {
		const out = await setPreviewRules(ws, p.id, change)
		await qc.invalidateQueries({ queryKey: ['previews', ws, p.id] })
		// The first save makes the password: shown once, here.
		if (out.password && out.username) setLogin({ username: out.username, password: out.password })
	}
	const dialog = admin ? (
		<>
			<Confirm
				open={renewing}
				onOpenChange={setRenewing}
				title="Make a new preview password?"
				desc={`Every preview of ${p.name} asks for the new one at once. The old one stops working; nothing else changes.`}
				action="Make a new password"
				onConfirm={() => save({ newPassword: true })}
			/>
			<Confirm
				open={!!login}
				onOpenChange={(o) => !o && setLogin(null)}
				title={`${p.name}'s preview password`}
				desc="Every preview asks for it. Share it only with people who should see work in progress."
				body={
					login && (
						<div className="mt-3.5 grid gap-1.5 text-ui">
							<span>
								User name <b className="font-mono font-medium">{login.username}</b>
							</span>
							<span className="flex items-center gap-2">
								Password <b className="font-mono font-medium">{login.password}</b>
								<Button variant="ghost" size="sm" onClick={() => copy(login.password)}>
									Copy
								</Button>
							</span>
						</div>
					)
				}
				action="Done"
				destructive={false}
				onConfirm={async () => {}}
			/>
		</>
	) : null
	if (!r) return { lines: [], dialog }
	const copies = p.environments.filter((e) => e.pullRequest == null)
	const on: Line = {
		k: 'pv.on',
		label: 'A preview for each pull request',
		type: 'switch',
		value: r.on,
		def: false,
		apply: 'now',
		readonly,
		tip: 'Each pull request gets its own copy at its own address, kept up to date as it changes, and deleted when it closes.',
		save: (x) => save({ on: !!x }),
	}
	if (!r.on) return { lines: [on], dialog }
	const lines: Line[] = [
		on,
		{
			k: 'pv.from',
			label: 'Copied from',
			type: 'pick',
			value: r.fromEnvironmentId ?? '',
			opts: copies.map((e) => [e.id, e.name]),
			apply: 'now',
			readonly,
			tip: 'Its parts, settings and the variables you let into previews come from this copy. Its databases start new and empty.',
			save: (x) => save({ fromEnvironmentId: String(x) }),
		},
		{
			k: 'pv.end',
			label: 'Delete it',
			type: 'pick',
			value: r.keepDays,
			def: 0,
			opts: [
				[0, 'When the pull request closes'],
				[3, '3 days after it closes'],
			],
			apply: 'now',
			readonly,
			tip: 'Its parts, data and address go. Nothing of the copy it came from is touched.',
			save: (x) => save({ keepDays: Number(x) }),
		},
		{
			k: 'pv.lock',
			label: 'Password on every preview',
			type: 'switch',
			value: r.password,
			def: true,
			apply: 'now',
			readonly,
			tip: 'Visitors see a password prompt first. A preview from outside always asks for it, and no preview is shown to search engines either way.',
			save: (x) => save({ password: !!x }),
		},
		{
			k: 'pv.password',
			label: 'The preview password',
			type: 'custom',
			readonly: admin ? undefined : 'Only an owner or admin sees the preview password.',
			tip: 'One password for every preview of this app, with the user name preview. Reading it is recorded in Activity.',
			render: () =>
				admin ? (
					<span className="flex flex-wrap items-center gap-2">
						<Button
							variant="outline"
							size="sm"
							disabled={!r.hasPassword}
							onClick={async () => setLogin(await revealPreviewPassword(ws, p.id))}
						>
							Show
						</Button>
						<Button variant="ghost" size="sm" onClick={() => setRenewing(true)}>
							Make a new one
						</Button>
					</span>
				) : (
					<span className="text-ink-3">Owners and admins</span>
				),
		},
		{
			k: 'pv.max',
			label: 'At most at once',
			type: 'number',
			value: r.maxOpen,
			def: 3,
			min: 1,
			max: 6,
			apply: 'now',
			readonly,
			tip: 'A pull request over the limit waits until another preview goes.',
			save: (x) => save({ maxOpen: Number(x) }),
		},
		{
			k: 'pv.forks',
			label: 'From outside',
			type: 'pick',
			value: r.outside,
			def: 'ask',
			opts: [
				['ask', 'Ask an owner or admin first'],
				['never', 'Never'],
			],
			apply: 'now',
			readonly,
			tip: 'A pull request from a fork, a bot or someone outside the workspace waits until an owner or admin has looked at its commit, or never gets a preview.',
			save: (x) => save({ outside: x === 'never' ? 'never' : 'ask' }),
		},
		{
			k: 'pv.secrets',
			label: 'Secret values',
			type: 'info',
			text: 'Only those you let into previews',
			tip: 'A preview gets the variables of the copy it came from, and only the secrets marked "In previews" on Variables. One from outside gets none of them.',
		},
	]
	return { lines, dialog }
}
