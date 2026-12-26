// The app's previews on Environments, under its copies (redesign/v10-refresh refresh-tools.js copiesDesk10;
// #1306): how previews work in one sentence with Change, then a pull request from outside that waits for an
// owner or admin first (Allow this commit, Decline, See the changes), then each preview with its state,
// author, commit and address. Only what the server does is drawn: no memory, sleep or delete.
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { useState } from 'react'
import type { Project } from '@/api/apps'
import {
	answerPreview,
	type Preview,
	type PreviewState,
	previewListQuery,
	previewRulesQuery,
} from '@/api/previews'
import { Confirm } from '@/components/confirm'
import { DataRow } from '@/components/data-row'
import type { DotTone } from '@/components/dot'
import { Glyph } from '@/components/glyph'
import { Panel } from '@/components/panel'
import { StateWord } from '@/components/state'
import { Button, buttonVariants } from '@/components/ui/button'
import { ago } from '@/lib/format'
import { usePreviewLines } from '@/routes/apps/preview-rules'
import { RowBleed, SettingLine } from '@/routes/settings/engine'

/** A preview's state as a tone and a word. */
export const PREVIEW_STATE: Record<PreviewState, [DotTone, string]> = {
	waiting_approval: ['warn', 'Waits for an owner or admin'],
	not_approved: ['off', 'Nobody allowed it'],
	declined: ['off', 'Declined'],
	never: ['off', 'Not made'],
	waiting: ['warn', 'Waits for room'],
	ready: ['run', 'Making its copy'],
	making: ['run', 'Making its copy'],
	building: ['run', 'Building'],
	running: ['ok', 'Running'],
	failed: ['err', 'Failed'],
	closed: ['off', 'Closed'],
}

/** The sentence saying how the app's previews work, from its rules. */
export function rulesSentence(
	p: Project,
	r: {
		on: boolean
		fromEnvironmentId: string | null
		keepDays: number
		password: boolean
		maxOpen: number
		outside: string
	},
): string {
	if (!r.on) return 'Off: pull requests deploy nothing.'
	const from = p.environments.find((e) => e.id === r.fromEnvironmentId)?.name ?? 'a copy'
	return [
		`Each pull request gets its own copy of ${from}, with new empty databases and only the secrets you let into previews`,
		r.password ? ', behind a password.' : '. Only one from outside asks for a password.',
		` It goes ${r.keepDays ? `${r.keepDays} days after` : 'when'} the pull request closes. At most ${r.maxOpen} at once;`,
		r.outside === 'never' ? ' one from outside gets none.' : ' one from outside waits for an owner or admin.',
	].join('')
}

/** The previews section of Environments, with the rules for them under Change. */
export function PreviewsSection({
	ws,
	p,
	admin,
	base,
}: {
	ws: string
	p: Project
	admin: boolean
	/** The app's own address, /<ws>/apps/<app>. */
	base: string
}) {
	const qc = useQueryClient()
	const navigate = useNavigate()
	const rules = useQuery(previewRulesQuery(ws, p.id))
	const list = useQuery(previewListQuery(ws, p.id))
	const how = usePreviewLines(ws, p, admin)
	const [changing, setChanging] = useState(false)
	const [answering, setAnswering] = useState<{ pv: Preview; allow: boolean } | null>(null)
	const all = list.data ?? []
	const waiting = all.filter((x) => x.state === 'waiting_approval')
	const rest = all.filter((x) => x.state !== 'waiting_approval')
	const answer = async (pv: Preview, allow: boolean) => {
		await answerPreview(ws, pv.id, allow, pv.headSha)
		await qc.invalidateQueries({ queryKey: ['previews', ws, p.id] })
	}
	const short = (sha: string) => sha.slice(0, 7)
	return (
		<Panel match="previews" label="Previews" title="Previews" count={list.data && all.length}>
			{rules.data ? (
				<div
					data-match="preview-rules"
					className="mx-5.5 mb-4.5 flex flex-wrap items-start gap-x-3 gap-y-1 rounded-10 bg-bg px-4 py-2.5 text-note text-ink-2 max-page:mx-4"
				>
					<Glyph name="branch" size="sm" className="mt-0.5 shrink-0 text-ink-3" />
					<span className="min-w-0 flex-1">{rulesSentence(p, rules.data)}</span>
					<Button variant="ghost" size="sm" aria-expanded={changing} onClick={() => setChanging(!changing)}>
						{changing ? 'Close' : 'Change'}
					</Button>
				</div>
			) : (
				<p className="px-5.5 pb-4.5 text-note text-ink-3 max-page:px-4">
					{rules.isError ? 'The preview rules could not be read.' : 'Looking at the preview rules…'}
				</p>
			)}
			{changing && (
				<RowBleed.Provider value={true}>
					<section
						aria-label="How previews work"
						className="@container border-t border-line px-5.5 max-page:px-4"
					>
						{how.lines.map((l) => (
							<SettingLine key={l.k} l={l} />
						))}
					</section>
				</RowBleed.Provider>
			)}
			{how.dialog}
			{waiting.map((pv) => (
				<DataRow
					key={pv.id}
					match="preview"
					className="bg-warn-soft"
					label={`#${pv.number} ${pv.title}`}
					icon="branch"
					name={
						<span>
							#{pv.number} {pv.title}
						</span>
					}
					state={
						<StateWord tone="warn" className="whitespace-normal">
							{PREVIEW_STATE[pv.state][1]}
						</StateWord>
					}
					actions={
						<>
							{admin && (
								<>
									<Button size="sm" onClick={() => setAnswering({ pv, allow: true })}>
										Allow this commit
									</Button>
									<Button variant="ghost" size="sm" onClick={() => setAnswering({ pv, allow: false })}>
										Decline
									</Button>
								</>
							)}
							{pv.repo && (
								<a
									href={`https://github.com/${pv.repo}/pull/${pv.number}/files`}
									target="_blank"
									rel="noreferrer"
									className={buttonVariants({ variant: 'ghost', size: 'sm' })}
								>
									See the changes
									<Glyph name="external" size="sm" />
								</a>
							)}
						</>
					}
					cells={[
						{ label: 'Author', value: pv.author },
						{
							label: 'Version',
							value: (
								<span>
									From outside, <span className="font-mono">{short(pv.headSha)}</span>
								</span>
							),
						},
						{ label: 'Address', value: 'None until allowed' },
						{ label: 'Opened', value: ago(pv.openedAt) },
					]}
				>
					<p>
						{pv.outsideReason ? `From outside (${pv.outsideReason}). ` : ''}Allowing it builds and runs their
						code as a preview, behind its password, with none of the app's secrets. A newer commit asks again.
					</p>
				</DataRow>
			))}
			{rest.map((pv) => {
				const [tone, word] = PREVIEW_STATE[pv.state]
				return (
					<DataRow
						key={pv.id}
						match="preview"
						label={`#${pv.number} ${pv.title}`}
						icon="branch"
						name={
							<span>
								#{pv.number} {pv.title}
							</span>
						}
						state={
							<StateWord tone={tone} className="whitespace-normal">
								{word}
							</StateWord>
						}
						actions={
							pv.environmentId &&
							pv.state !== 'closed' && (
								<Button
									variant="ghost"
									size="sm"
									onClick={() => {
										const e = p.environments.find((x) => x.id === pv.environmentId)
										if (e) navigate({ href: `${base}?env=${encodeURIComponent(e.name)}` })
									}}
								>
									Look
								</Button>
							)
						}
						cells={[
							{ label: 'Author', value: pv.author },
							{ label: 'Version', value: <span className="font-mono">{short(pv.headSha)}</span> },
							{
								label: 'Address',
								value:
									pv.address && pv.state === 'running' ? (
										<a
											href={`https://${pv.address}`}
											target="_blank"
											rel="noreferrer"
											className="font-medium text-brand wrap-anywhere hover:underline"
										>
											{pv.address}
										</a>
									) : (
										<span className="text-ink-3">None yet</span>
									),
							},
							{ label: 'Opened', value: ago(pv.openedAt) },
						]}
					>
						{(pv.reason || pv.note) && <p>{pv.reason || pv.note}</p>}
						{pv.commentProblem && <p className="text-ink-3">Comment not posted: {pv.commentProblem}</p>}
					</DataRow>
				)
			})}
			{rules.data?.on && list.data && all.length === 0 && (
				<p className="border-t border-line px-5.5 py-5 text-note text-ink-3 max-page:px-4">
					No pull request is open. The next one gets a preview by itself.
				</p>
			)}
			{rules.data?.on && !list.data && (
				<p className="border-t border-line px-5.5 py-5 text-note text-ink-3 max-page:px-4">
					{list.isError ? 'The previews could not be read.' : 'Looking at the previews…'}
				</p>
			)}
			<Confirm
				open={!!answering}
				onOpenChange={(o) => !o && setAnswering(null)}
				title={
					answering?.allow
						? `Allow commit ${short(answering.pv.headSha)} of #${answering.pv.number}?`
						: `Decline #${answering?.pv.number ?? ''}?`
				}
				desc={
					answering?.allow
						? `Their code builds and runs as a preview of ${p.name}, behind its password, with none of the app's secrets. Only this commit: a newer one asks again.`
						: 'This commit gets no preview. A newer commit asks again.'
				}
				action={answering?.allow ? 'Allow this commit' : 'Decline'}
				destructive={false}
				onConfirm={() => (answering ? answer(answering.pv, answering.allow) : Promise.resolve())}
			/>
		</Panel>
	)
}
