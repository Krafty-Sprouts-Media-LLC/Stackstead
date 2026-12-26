// One request of an AI (redesign/3-2-0-ai card32): who asks, why, what it changes from what to
// what, what that means, how to undo it, and Approve or Decline. The same card stands on the AI
// page and in the assistant. A person decides; Stackstead worked out everything but why.
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useId, useState } from 'react'
import { toast } from 'sonner'
import { type AIRequest, approveRequest, declineRequest, undoRequest } from '@/api/ai'
import { ApiError } from '@/api/client'
import { FormError } from '@/auth/layout'
import { useMe } from '@/auth/session'
import { Glyph } from '@/components/glyph'
import { Go } from '@/components/link'
import { SecretInput } from '@/components/secret-input'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { agoTiny, when } from '@/lib/format'
import { cn } from '@/lib/utils'
import { AppTile } from '@/routes/apps/app-header'

/** The AI's name: the assistant, or the client's own. */
export const whoAsks = (r: Pick<AIRequest, 'source' | 'client'>) =>
	r.source === 'assistant' ? 'The assistant' : r.client || 'An AI client'

/** What it changes, one line each: from (struck through) to. */
export function Rows({ rows, narrow }: { rows: AIRequest['rows']; narrow?: boolean }) {
	return (
		<dl data-match="ai-rows" className="m-0 overflow-hidden rounded-lg border border-line text-more">
			{rows.map((x, i) => (
				<div
					// biome-ignore lint/suspicious/noArrayIndexKey: a request's lines never move
					key={i}
					className={cn(
						'grid gap-x-3 gap-y-0.75 px-3.25 py-2.25 not-first:border-t not-first:border-line',
						!narrow && 'sm:grid-cols-ai-change',
					)}
				>
					<dt className="text-ink-3 wrap-anywhere">{x.label}</dt>
					<dd className="m-0 flex min-w-0 flex-wrap items-center gap-2 wrap-anywhere">
						{x.from && (
							<>
								<del className="text-ink-3">
									<span className="sr-only">from </span>
									{x.from}
								</del>
								<Glyph name="arrow" size="sm" className="shrink-0 text-ink-3" />
							</>
						)}
						<ins className="max-h-60 min-w-0 overflow-y-auto font-name whitespace-pre-wrap no-underline">
							{x.from && <span className="sr-only">to </span>}
							{x.to}
						</ins>
					</dd>
				</div>
			))}
		</dl>
	)
}

/** A line with its state: done, going, failed or still to come. */
function Steps({ r }: { r: AIRequest }) {
	return (
		<ol className="m-0 grid list-none gap-2.25 p-0 text-more">
			{r.steps.map((s, i) => {
				const st = i < r.step ? 'done' : i > r.step ? 'later' : r.state === 'failed' ? 'failed' : 'now'
				return (
					<li
						// biome-ignore lint/suspicious/noArrayIndexKey: a request's steps never move
						key={i}
						aria-current={st === 'now' ? 'step' : undefined}
						className={cn(
							'flex items-center gap-2.5',
							st === 'later' && 'text-ink-3',
							st === 'failed' && 'text-err-ink',
						)}
					>
						<Glyph
							name={st === 'done' ? 'check' : st === 'failed' ? 'x' : st === 'now' ? 'refresh' : 'clock'}
							size="sm"
							className={cn(
								'shrink-0',
								st === 'done' && 'text-ok-ink',
								st === 'now' && 'text-brand motion-safe:animate-spin',
							)}
						/>
						<span className="wrap-anywhere">{s}</span>
						<span className="sr-only">
							{{ done: ', done', now: ', going on', failed: ', failed', later: '' }[st]}
						</span>
					</li>
				)
			})}
		</ol>
	)
}

const NOTE = {
	ok: 'bg-ok-soft text-ok-ink',
	err: 'bg-err-soft text-err-ink',
	warn: 'bg-warn-soft text-warn-ink',
	off: 'bg-fill text-ink-2',
}

function Note({ tone, children }: { tone: keyof typeof NOTE; children: React.ReactNode }) {
	return (
		<p className={cn('m-0 flex gap-2.5 rounded-lg px-3.25 py-2.75 text-more leading-edit', NOTE[tone])}>
			<Glyph
				name={tone === 'ok' ? 'okc' : tone === 'off' ? 'info' : 'alert'}
				size="sm"
				className="mt-0.5 shrink-0"
			/>
			<span className="min-w-0 wrap-anywhere">{children}</span>
		</p>
	)
}

/** Everything that depends on a request once it is decided. */
export function useSettled(ws: string) {
	const qc = useQueryClient()
	return () => {
		void qc.invalidateQueries({ queryKey: ['ai', ws] })
		void qc.invalidateQueries({ queryKey: ['alerts', ws] })
	}
}

/** The card's body: what is asked and its buttons, or how it goes and how it ended. */
export function RequestBody({
	ws,
	r,
	narrow,
	onAsk,
}: {
	ws: string
	r: AIRequest
	narrow?: boolean
	/** Asks the assistant about it, where there is one. */
	onAsk?: () => void
}) {
	const id = useId()
	const settled = useSettled(ws)
	const [secrets, setSecrets] = useState<Record<string, string>>({})
	const [known, setKnown] = useState(false)
	const [declining, setDeclining] = useState(false)
	const [reason, setReason] = useState('')
	const approve = useMutation({
		mutationFn: () => approveRequest(ws, r.id, secrets, known),
		onSuccess: () => setSecrets({}),
		onError: (e) => {
			// Worked out again: what is shown now is not what was ticked.
			if (e instanceof ApiError && e.code === 'request_changed') setKnown(false)
		},
		onSettled: settled,
	})
	const decline = useMutation({
		mutationFn: () => declineRequest(ws, r.id, reason.trim()),
		onSuccess: () => toast.success('Declined. Nothing was changed.'),
		onSettled: settled,
	})
	const undo = useMutation({
		mutationFn: () => undoRequest(ws, r.id),
		onSuccess: () => toast.success('Undone.'),
		onError: (e) => toast.error(e.message),
		onSettled: settled,
	})
	const who = whoAsks(r)
	const me = useMe().data?.user.email
	if (r.state === 'running') return <Steps r={r} />
	if (r.state === 'failed')
		return (
			<>
				<Steps r={r} />
				<Note tone="err">
					<b className="font-name">It did not work.</b> {r.reason}
				</Note>
			</>
		)
	if (r.state === 'done')
		return (
			<>
				<Note tone={r.undoneAt ? 'off' : 'ok'}>
					<b className="font-name">{r.undoneAt ? 'Undone.' : 'Done.'}</b> Approved by{' '}
					{r.decidedBy === me ? 'you' : r.decidedBy}
					{r.decidedAt && `, ${when(r.decidedAt)}`}.
				</Note>
				{r.canUndo && !r.undoneAt && r.mayDecide && (
					<footer>
						<Button size="sm" variant="outline" disabled={undo.isPending} onClick={() => undo.mutate()}>
							{undo.isPending ? 'Undoing…' : 'Undo'}
						</Button>
					</footer>
				)}
			</>
		)
	if (r.state !== 'waiting')
		return (
			<Note tone="off">
				<b className="font-name">
					{
						{
							declined: `Declined by ${r.decidedBy === me ? 'you' : r.decidedBy}.`,
							withdrawn: `${who} took it back.`,
							expired: 'Nobody decided it in a week, so it ended.',
						}[r.state]
					}
				</b>{' '}
				{r.reason || 'Nothing was changed.'}
			</Note>
		)
	const ready = r.secrets.every((n) => secrets[n]?.trim()) && (r.careful.length === 0 || known)
	const error = approve.error ?? decline.error
	return (
		<>
			<p className="m-0 max-w-180 leading-edit whitespace-pre-wrap text-ink-2 wrap-anywhere">{r.why}</p>
			<Rows rows={r.rows} narrow={narrow} />
			{r.careful.map((c) => (
				<Note key={c} tone="warn">
					<b className="font-name">{c}</b>
				</Note>
			))}
			<ul className="m-0 grid list-none gap-1.5 p-0 text-more text-ink-2">
				{r.effects.map((e) => (
					<li key={e} className="flex gap-2">
						<Glyph name="info" size="sm" className="mt-0.5 shrink-0 text-ink-3" />
						<span>{e}</span>
					</li>
				))}
				<li className="flex gap-2">
					<Glyph name="undo" size="sm" className="mt-0.5 shrink-0 text-ink-3" />
					<span className="wrap-anywhere">
						{r.canUndo ? `To undo: ${r.undo.join('; ')}.` : 'There is no Undo button for this one.'}
					</span>
				</li>
			</ul>
			{!r.mayDecide ? (
				<Note tone="off">
					{r.minRole === 'owner' ? 'An owner decides this one.' : 'An admin or owner decides this one.'}
				</Note>
			) : (
				<form
					className="grid gap-3"
					onSubmit={(e) => {
						e.preventDefault()
						if (ready && !approve.isPending) approve.mutate()
					}}
				>
					{r.secrets.map((n) => (
						<div
							key={n}
							className={cn(
								'grid items-center gap-2.5 rounded-lg border border-line-strong px-3.25 py-2.75',
								!narrow && 'sm:grid-cols-ai-secret',
							)}
						>
							<label htmlFor={`${id}-${n}`} className="min-w-0 text-more">
								<b className="font-name wrap-anywhere">{n}</b>
								<small className="block text-note text-ink-3">Type it here. The AI never sees it.</small>
							</label>
							<SecretInput
								id={`${id}-${n}`}
								value={secrets[n] ?? ''}
								onChange={(e) => setSecrets((s) => ({ ...s, [n]: e.target.value }))}
							/>
						</div>
					))}
					{r.careful.length > 0 && (
						<label htmlFor={`${id}-known`} className="flex cursor-pointer items-start gap-2.5 text-more">
							<Checkbox id={`${id}-known`} checked={known} onCheckedChange={(v) => setKnown(!!v)} />I read
							this, and want it
						</label>
					)}
					{declining && (
						<label htmlFor={`${id}-why`} className="grid gap-1.5 text-more">
							Tell the AI why (optional)
							<Input
								id={`${id}-why`}
								autoFocus
								value={reason}
								maxLength={600}
								onChange={(e) => setReason(e.target.value)}
								onKeyDown={(e) => {
									if (e.key === 'Enter') {
										e.preventDefault()
										decline.mutate()
									}
								}}
							/>
						</label>
					)}
					<FormError>{error?.message}</FormError>
					<footer className="flex flex-wrap items-center gap-2">
						{declining ? (
							<>
								<Button
									type="button"
									variant="outline"
									disabled={decline.isPending}
									onClick={() => decline.mutate()}
								>
									Decline
								</Button>
								<Button type="button" variant="ghost" onClick={() => setDeclining(false)}>
									Back
								</Button>
							</>
						) : (
							<>
								<Button type="submit" disabled={!ready || approve.isPending}>
									<Glyph name="check" size="sm" />
									Approve
								</Button>
								<Button type="button" variant="outline" onClick={() => setDeclining(true)}>
									Decline
								</Button>
								{onAsk && (
									<Button type="button" variant="ghost" onClick={onAsk}>
										<Glyph name="sparkle" size="sm" />
										Ask about it
									</Button>
								)}
							</>
						)}
					</footer>
				</form>
			)}
		</>
	)
}

/** A request as a card. */
export function RequestCard({
	ws,
	r,
	narrow,
	onAsk,
}: {
	ws: string
	r: AIRequest
	narrow?: boolean
	onAsk?: () => void
}) {
	const id = useId()
	const me = useMe().data?.user.email
	return (
		<article
			aria-labelledby={id}
			id={`request-${r.id}`}
			data-match="ai-card"
			className={cn(
				'grid min-w-0 gap-3.25 rounded-card border border-line bg-surface shadow-panel',
				narrow ? 'p-3.75 text-ui' : 'px-5 py-4.5 max-sm:p-4',
			)}
		>
			<div className="flex flex-wrap items-center gap-x-1.75 gap-y-1 text-more text-ink-3">
				<span
					aria-hidden="true"
					className="grid size-6.5 shrink-0 place-items-center rounded-lg bg-brand-soft text-brand"
				>
					<Glyph name={r.source === 'assistant' ? 'sparkle' : 'terminal'} size="sm" />
				</span>
				<b className="font-name text-ink">{whoAsks(r)}</b>
				<span title={when(r.createdAt)}>
					asks · {agoTiny(r.createdAt)}
					{r.source === 'mcp' && r.person && r.person !== me && ` · for ${r.person}`}
				</span>
				{r.project && !narrow && (
					<Go
						href={`/${ws}/apps/${r.projectId}`}
						className="ml-auto flex items-center gap-1.75 text-ink-2 hover:text-brand"
					>
						<AppTile name={r.project} tiny />
						{r.project}
					</Go>
				)}
			</div>
			<h3 id={id} className="m-0 text-sec font-panel wrap-anywhere">
				{r.title}
			</h3>
			<RequestBody ws={ws} r={r} narrow={narrow} onAsk={onAsk} />
		</article>
	)
}
