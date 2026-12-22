// The app's previews on Environments, under its copies, in v10's panel and table (redesign/v10
// operations.js; v7 envs7.js tabEnvs7b "Previews" before, #1306): how previews work in one sentence with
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
	const head =
		'grid grid-cols-previews items-center gap-3.5 px-4.5 text-sm leading-5.25 @max-strip:grid-cols-dl @max-strip:gap-x-3.5 @max-strip:gap-y-1.5'
	return (
		<section
			aria-label="Previews"
			data-v7="previews"
			className="@container min-w-0 rounded-card border border-line bg-surface p-5.5 shadow-panel max-page:rounded-13 max-page:p-4"
		>
			<h2 className="mb-3.5 text-h2 font-panel tracking-panel">
				Previews <span className="font-normal text-ink-3 tabular-nums">{list.data ? all.length : ''}</span>
			</h2>
			{rules.data ? (
				<div className="mb-3 flex flex-wrap items-start gap-x-3 gap-y-1 rounded-12 bg-sunken px-4 py-2.5 text-note text-ink-2">
					<GitBranchIcon className="mt-0.5 size-4 shrink-0 text-ink-3" aria-hidden="true" />
					<span className="min-w-0 flex-1">{rulesSentence(p, rules.data)}</span>
					<Go href={settings} className={cn(buttonVariants({ variant: 'ghost', size: 'sm' }))}>
						Change
					</Go>
				</div>
			) : (
				<p className="mb-3 text-note text-ink-3">
					{rules.isError ? 'The preview rules could not be read.' : 'Looking at the preview rules…'}
				</p>
			)}
			{rules.data?.on || all.length > 0 ? (
				<div data-v7="previews-table" className="overflow-hidden rounded-14 border border-line">
					<div
						className={cn(
							head,
							'border-b border-line py-2.5 text-fine font-medium text-ink-3 @max-strip:hidden',
						)}
					>
						<span>Pull request</span>
						<span>State</span>
						<span>By</span>
						<span>Runs</span>
						<span>Address</span>
						<span>Opened</span>
						<span className="sr-only">Actions</span>
					</div>
					{waiting.map((pv) => (
						<div
							key={pv.id}
							className={cn(head, 'border-b border-line bg-warn-soft py-3 last:border-b-0 last:rounded-b-14')}
						>
							<div className="@max-strip:col-start-1 flex min-w-0 items-start gap-2">
								<TriangleAlertIcon className="mt-0.5 size-4 shrink-0 text-warn-ink" aria-hidden="true" />
								<b className="min-w-0 font-semibold wrap-anywhere">
									#{pv.number} {pv.title}
								</b>
							</div>
							<div className="@max-strip:col-start-1">
								<StateWord tone="warn">{PREVIEW_STATE[pv.state][1]}</StateWord>
							</div>
							<div className="@max-strip:col-start-1 min-w-0 text-ink-2 wrap-anywhere">{pv.author}</div>
							<div className="@max-strip:col-start-1 text-ink-2">
								From outside
								<span className="block font-mono text-fine text-ink-3">{short(pv.headSha)}</span>
							</div>
							<div className="@max-strip:col-start-1 text-ink-3">None until allowed</div>
							<div className="@max-strip:col-start-1 text-ink-3">{ago(pv.openedAt)}</div>
							<div className="flex flex-wrap items-center justify-end gap-1.5 @max-strip:col-start-2 @max-strip:row-start-1">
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
										className={cn(buttonVariants({ variant: 'ghost', size: 'sm' }))}
									>
										See the changes
									</a>
								)}
							</div>
							<p className="col-span-full text-note text-ink-2">
								{pv.outsideReason ? `From outside (${pv.outsideReason}). ` : ''}Allowing it builds and runs
								their code as a preview, behind its password, with none of the app's secrets. A newer commit
								asks again.
							</p>
						</div>
					))}
					{rest.map((pv) => {
						const [tone, word] = PREVIEW_STATE[pv.state]
						return (
							<div key={pv.id} className={cn(head, 'border-b border-line py-3 last:border-b-0')}>
								<div className="@max-strip:col-start-1 flex min-w-0 items-start gap-2">
									<GitBranchIcon className="mt-0.5 size-4 shrink-0 text-ink-3" aria-hidden="true" />
									<b className="min-w-0 font-semibold wrap-anywhere">
										#{pv.number} {pv.title}
									</b>
								</div>
								<div className="@max-strip:col-start-1">
									<StateWord tone={tone}>{word}</StateWord>
								</div>
								<div className="@max-strip:col-start-1 min-w-0 text-ink-2 wrap-anywhere">{pv.author}</div>
								<div className="@max-strip:col-start-1 font-mono text-ink-2">{short(pv.headSha)}</div>
								<div className="@max-strip:col-start-1 min-w-0">
									{pv.address && pv.state === 'running' ? (
										<a
											href={`https://${pv.address}`}
											target="_blank"
											rel="noreferrer"
											className="text-brand wrap-anywhere hover:underline"
										>
											{pv.address}
										</a>
									) : (
										<span className="text-ink-3">None yet</span>
									)}
								</div>
								<div className="@max-strip:col-start-1 text-ink-3">{ago(pv.openedAt)}</div>
								<div className="flex justify-end @max-strip:col-start-2 @max-strip:row-start-1">
									{pv.environmentId && pv.state !== 'closed' && (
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
									)}
								</div>
								{(pv.reason || pv.note || pv.commentProblem) && (
									<div className="col-span-full grid gap-1 text-note">
										{(pv.reason || pv.note) && <p className="text-ink-2">{pv.reason || pv.note}</p>}
										{pv.commentProblem && (
											<p className="text-ink-3">Comment not posted: {pv.commentProblem}</p>
										)}
									</div>
								)}
							</div>
						)
					})}
					{list.data && all.length === 0 && (
						<p className="px-4 py-3.5 text-note text-ink-3">
							No pull request is open. The next one gets a preview by itself.
						</p>
					)}
					{!list.data && (
						<p className="px-4 py-3.5 text-note text-ink-3">
							{list.isError ? 'The previews could not be read.' : 'Looking at the previews…'}
						</p>
					)}
				</div>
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
