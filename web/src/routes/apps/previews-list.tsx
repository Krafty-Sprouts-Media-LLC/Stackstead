// The app's previews on Environments, under its copies (redesign/v7 envs7.js
// tabEnvs7b "Previews", #1306): how previews work in one sentence with
// Change, then a pull request from outside that waits for an owner or admin
// first (Allow this commit, Decline, See the changes), then each preview with
// its state, author, commit and address. Only what the server does is drawn:
// no memory, sleep or delete column.
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { GitBranchIcon, TriangleAlertIcon } from 'lucide-react'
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
import type { DotTone } from '@/components/dot'
import { Go } from '@/components/link'
import { StateWord } from '@/components/state'
import { Button, buttonVariants } from '@/components/ui/button'
import { ago } from '@/lib/format'
import { cn } from '@/lib/utils'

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

/** The previews section of Environments. `settings` is the app's Copies & previews group. */
export function PreviewsSection({
	ws,
	p,
	admin,
	base,
	settings,
}: {
	ws: string
	p: Project
	admin: boolean
	/** The app's own address, /<ws>/apps/<app>. */
	base: string
	settings: string
}) {
	const qc = useQueryClient()
	const navigate = useNavigate()
	const rules = useQuery(previewRulesQuery(ws, p.id))
	const list = useQuery(previewListQuery(ws, p.id))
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
		<section aria-label="Previews" className="mt-7 border-t border-line pt-5">
			<h2 className="font-semibold">
				Previews <span className="font-normal text-ink-3 tabular-nums">{all.length}</span>
			</h2>
			{rules.data && (
				<p className="mt-1.5 flex max-w-155 flex-wrap items-start gap-x-2.5 gap-y-1 text-note text-ink-3">
					<span className="flex-1">{rulesSentence(p, rules.data)}</span>
					<Go href={settings} className={cn(buttonVariants({ variant: 'ghost', size: 'sm' }))}>
						Change
					</Go>
				</p>
			)}
			{rules.data?.on || all.length > 0 ? (
				<ul className="mt-2.5 divide-y divide-line">
					{waiting.map((pv) => (
						<li key={pv.id} className="flex flex-wrap items-start gap-3.5 py-3.5">
							<TriangleAlertIcon className="mt-0.5 size-4 shrink-0 text-warn-ink" aria-hidden="true" />
							<div className="min-w-0 flex-1">
								<div className="flex flex-wrap items-center gap-2">
									<b className="font-semibold">
										#{pv.number} {pv.title}
									</b>
									<StateWord tone="warn">{PREVIEW_STATE[pv.state][1]}</StateWord>
								</div>
								<p className="mt-1 text-note text-ink-3">
									By {pv.author}, from outside{pv.outsideReason ? ` (${pv.outsideReason})` : ''}, commit{' '}
									<span className="font-mono">{short(pv.headSha)}</span>. Allowing it builds and runs their
									code as a preview, behind its password, with none of the app's secrets. A newer commit asks
									again.
								</p>
							</div>
							<span className="flex shrink-0 flex-wrap items-center gap-2">
								{pv.repo && (
									<a
										href={`https://github.com/${pv.repo}/pull/${pv.number}/files`}
										target="_blank"
										rel="noreferrer"
										className={cn(buttonVariants({ variant: 'ghost', size: 'sm' }))}
									>
										See the changes
									</a>
								)}
								{admin && (
									<>
										<Button variant="ghost" size="sm" onClick={() => setAnswering({ pv, allow: false })}>
											Decline
										</Button>
										<Button size="sm" onClick={() => setAnswering({ pv, allow: true })}>
											Allow this commit
										</Button>
									</>
								)}
							</span>
						</li>
					))}
					{rest.map((pv) => {
						const [tone, word] = PREVIEW_STATE[pv.state]
						return (
							<li key={pv.id} className="flex flex-wrap items-start gap-3.5 py-3.5">
								<GitBranchIcon className="mt-0.5 size-4 shrink-0 text-ink-3" aria-hidden="true" />
								<div className="min-w-0 flex-1">
									<div className="flex flex-wrap items-center gap-2">
										<b className="font-semibold">
											#{pv.number} {pv.title}
										</b>
										<StateWord tone={tone}>{word}</StateWord>
									</div>
									<p className="mt-1 flex flex-wrap items-center gap-x-3.5 gap-y-1 text-note text-ink-3">
										<span>By {pv.author}</span>
										<span>
											Commit <span className="font-mono">{short(pv.headSha)}</span>
										</span>
										{pv.address && pv.state === 'running' && (
											<a
												href={`https://${pv.address}`}
												target="_blank"
												rel="noreferrer"
												className="font-mono hover:text-ink"
											>
												{pv.address}
											</a>
										)}
										<span>Opened {ago(pv.openedAt)}</span>
									</p>
									{(pv.reason || pv.note) && (
										<p className="mt-1 max-w-155 text-note text-ink-2">{pv.reason || pv.note}</p>
									)}
									{pv.commentProblem && (
										<p className="mt-1 max-w-155 text-note text-ink-3">
											Comment not posted: {pv.commentProblem}
										</p>
									)}
								</div>
								{pv.environmentId && pv.state !== 'closed' && (
									<Button
										variant="ghost"
										size="sm"
										onClick={() => {
											const e = p.environments.find((x) => x.id === pv.environmentId)
											if (e) navigate({ href: `${base}?env=${encodeURIComponent(e.name)}` })
										}}
									>
										Open
									</Button>
								)}
							</li>
						)
					})}
					{all.length === 0 && (
						<li className="py-3.5 text-note text-ink-3">
							No pull request is open. The next one gets a preview by itself.
						</li>
					)}
				</ul>
			) : null}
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
		</section>
	)
}
