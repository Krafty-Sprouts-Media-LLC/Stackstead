// An app's Deployments tab, V7 (redesign/v7/views/deploys7.js). The content is
// deployments-2's (one list for the app, each deploy once with how each part
// did, a rollback as its own entry, one trigger log); V7 changes how it uses
// the screen. What is live now leads, with today's numbers. Each deploy is one
// line in lined-up columns, a dot per part, so twenty fit. The chosen deploy
// opens beside the list (its steps, a failed part's last lines, Explain, Roll
// back with what changes, Every step and log), or under its row when the page
// is narrower than the split.

import { useQueries, useQuery, useQueryClient } from '@tanstack/react-query'
import { useRouterState } from '@tanstack/react-router'
import { useEffect, useRef, useState } from 'react'
import { toast } from 'sonner'
import type { Environment, Project } from '@/api/apps'
import { serviceQuery } from '@/api/apps'
import { api } from '@/api/client'
import { useOptionalAssistant } from '@/assistant/useAssistant'
import { FormError } from '@/auth/layout'
import { useMe } from '@/auth/session'
import { Glyph, type GlyphName } from '@/components/glyph'
import { Go } from '@/components/link'
import { PageSum } from '@/components/page-sum'
import { EVERY_PART, PartPick, type PickPart } from '@/components/part-pick'
import { Button, buttonVariants } from '@/components/ui/button'
import { useWidth } from '@/hooks/use-width'
import { when, whenIn, zoneName } from '@/lib/format'
import { cn } from '@/lib/utils'
import { updateWords, versionLabel } from '@/lib/version'
import { BuiltOnGitHub } from '@/routes/apps/build-where'
import {
	appDeploysQuery,
	appTriggersQuery,
	arrivalsLine,
	canRollBack,
	type Entry,
	entryWord,
	failedDeploymentId,
	isGoing,
	type PartResult,
	partChip,
	rollbackLine,
	shortVersion,
} from '@/routes/apps/deploy-entries'
import { useRefreshService, wsPath } from '@/routes/services/queries'
import { useCurrentWorkspace } from '@/workspace'

/** From this width (styles.css --container-beside) the chosen deploy opens beside the list. */
const SPLIT = 1240

const WORD_TONE: Record<string, string> = {
	ok: 'text-ok-ink',
	bad: 'text-err-ink',
	warn: 'text-warn-ink',
	run: 'text-brand',
	off: 'text-ink-3',
}

/** Who asked for a deploy, in the trigger log's words. */
const FROM: Record<string, string> = {
	git: 'GitHub',
	dashboard: 'You',
	ci: 'CI',
	registry: 'Registry',
	watch: 'Registry',
	rollback: 'Rollback',
	promote: 'Promotion',
	refresh: 'Password refresh',
}

const OUTCOME: Record<string, string> = {
	deployed: 'Deployed',
	failed: 'Failed',
	ignored: 'Ignored',
	queued: 'Queued',
}

/** Seconds between two times, in words: "38 s" or "6 min 30 s". */
function took(a: string | null, b: string | null): string {
	if (!a || !b) return ''
	const s = Math.max(0, Math.round((Date.parse(b) - Date.parse(a)) / 1000))
	return s < 60 ? `${s} s` : `${Math.floor(s / 60)} min ${String(s % 60).padStart(2, '0')} s`
}

type StepState = 'ok' | 'bad' | 'run' | 'wait' | 'skip'

/** A step's mark (drawing D7_MARK): its icon, colour and ring. */
const STEP_MARK: Record<StepState, { icon: GlyphName; tone: string; ring: string; label: string }> = {
	ok: { icon: 'check', tone: 'text-ok-ink', ring: 'bg-ok-soft', label: 'done' },
	bad: { icon: 'x', tone: 'text-err-ink', ring: 'bg-err-soft', label: 'failed' },
	run: { icon: 'spin', tone: 'animate-spin text-brand', ring: 'bg-brand-soft', label: 'running' },
	wait: { icon: 'clock', tone: 'text-ink-3', ring: 'bg-bg shadow-line', label: 'waiting' },
	skip: { icon: 'minus', tone: 'text-ink-3', ring: 'bg-bg shadow-line', label: 'skipped' },
}

const DOT_TONE: Record<string, string> = {
	ok: 'bg-ok',
	bad: 'bg-err',
	run: 'bg-brand pulse-dot',
	wait: 'bg-transparent shadow-dot-wait',
}

/** A deploy's state as its icon (drawing d7Icon). */
function StateIcon({ e }: { e: Entry }) {
	if (isGoing(e))
		return (
			<span className="inline-flex animate-spin text-brand">
				<Glyph name="spin" />
			</span>
		)
	if (e.state === 'failed') return <Glyph name="badc" className="text-err-ink" />
	if (e.state === 'partial') return <Glyph name="alert" className="text-warn-ink" />
	return <Glyph name="okc" className={e.live ? 'text-ok-ink' : 'text-ink-3'} />
}

/** What a rollback did to a part (drawing: "back to 3a9d0b1", "already on it"). */
export function rollbackWord(p: PartResult): string {
	if (p.state !== 'live') return partChip(p, '').word
	const v = shortVersion(p.version)
	return p.before && shortVersion(p.before.version) === v ? 'already on it' : `back to ${v}`
}

/** An engine step's place among the drawn steps. */
function stepGroup(key: string): string {
	const k = key.split(':')[0]
	if (k === 'checks' || k === 'clone' || k === 'build' || k === 'pull' || k === 'folders') return 'get'
	if (k === 'snapshot' || k === 'moment') return 'backup'
	if (k === 'before' || k === 'release') return 'release'
	if (k === 'start' || k === 'health') return 'start'
	return 'move'
}

const ENGINE_STATE = (s: string): StepState =>
	s === 'succeeded'
		? 'ok'
		: s === 'skipped'
			? 'skip'
			: s === 'running'
				? 'run'
				: s === 'failed'
					? 'bad'
					: 'wait'

/** The worst of several states: failed, then running, waiting, done; skipped only when all were. */
function worst(list: StepState[]): StepState {
	for (const t of ['bad', 'run', 'wait', 'ok'] as const) if (list.includes(t)) return t
	return 'skip'
}

/**
 * The steps a deploy went through, in the drawing's words (d7Steps): how it got
 * the version, the backup, the release step, each part started, visitors moved.
 * The engine's own steps are folded into these when it kept them; otherwise
 * they follow from how each part did.
 */
export function drawnSteps(
	e: Entry,
	names: (p: PartResult) => string,
): { id: string; text: string; state: StepState }[] {
	const tone = (p: PartResult): StepState => {
		const t = partChip(p, '').tone
		return t === 'ok' ? 'ok' : t
	}
	if (e.rollbackOf) {
		const going = isGoing(e)
		return [
			...e.parts.map((p) => ({ id: p.serviceId, text: `${names(p)} ${rollbackWord(p)}`, state: tone(p) })),
			{ id: 'move', text: 'Visitors moved', state: going ? 'wait' : 'ok' },
		]
	}
	const built = e.source === 'git'
	const steps = e.steps ?? []
	const of = (g: string, svc?: string) =>
		steps
			.filter((s) => stepGroup(s.key) === g && (!svc || (s.serviceId ?? s.key.split(':')[1]) === svc))
			.map((s) => ENGINE_STATE(s.state))
	const fromEngine = (g: string, fallback: StepState, svc?: string): StepState => {
		const l = of(g, svc)
		return l.length > 0 ? worst(l) : fallback
	}
	const allBad = e.parts.length > 0 && e.parts.every((p) => p.state === 'failed')
	const moved: StepState = isGoing(e) ? 'wait' : allBad ? 'skip' : 'ok'
	return [
		{ id: 'get', text: built ? 'Built from Git' : 'Pulled the image', state: fromEngine('get', 'ok') },
		{ id: 'backup', text: 'Backed up the databases', state: fromEngine('backup', 'ok') },
		{ id: 'release', text: 'Release step', state: fromEngine('release', 'ok') },
		...e.parts.map((p) => ({
			id: `start-${p.serviceId}`,
			text: `Started ${names(p)}`,
			state: fromEngine('start', tone(p), p.serviceId),
		})),
		{ id: 'move', text: 'Visitors moved', state: steps.length > 0 ? fromEngine('move', moved) : moved },
	]
}

/** A deploy's version as the drawing writes it: a commit in mono and its message, or the tag · short digest in mono. */
function Version({ e }: { e: Entry }) {
	// An image update changed no code: it says what it did and shows no commit (#1638).
	const update = updateWords(e)
	if (update) return <>{update}</>
	if (e.commit)
		return (
			<>
				<span className="font-mono text-mono">{e.commit.slice(0, 7)}</span>{' '}
				<span data-v7="d7-msg" className="ml-1 ver-msg font-normal text-ink-2">
					{e.commitMessage}
				</span>
			</>
		)
	if (e.label) return <>{e.label}</>
	const v = e.parts.find((x) => x.version)?.version ?? null
	return (
		<span className="font-mono text-mono">
			{versionLabel(e.tag)}
			{v ? ` · ${shortVersion(v)}` : ''}
		</span>
	)
}

/** How long ago a running deploy started, as the drawing says it: "40 s ago", "3 min ago". */
function ago(iso: string): string {
	const s = Math.max(0, Math.round((Date.now() - Date.parse(iso)) / 1000))
	return s < 60 ? `${s} s ago` : `${Math.floor(s / 60)} min ago`
}

/** When a deploy happened: how long ago while it runs, else its clock time. */
function whenOf(e: Entry, started = false): string {
	if (isGoing(e)) return `${started ? 'Started ' : ''}${ago(e.startedAt ?? e.createdAt)}`
	return when(e.createdAt)
}

/** A sentence with its names (an image, a tag) in mono, as the drawing sets them. */
function Mono({ text, words }: { text: string; words: string[] }) {
	const found = words.filter(Boolean).map((w) => w.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'))
	if (found.length === 0) return <>{text}</>
	const parts = text.split(new RegExp(`(${found.join('|')})`))
	return (
		<>
			{parts.map((x, i) =>
				i % 2 === 1 ? (
					// biome-ignore lint/suspicious/noArrayIndexKey: the pieces of one sentence never move.
					<span key={i} className="font-mono text-mono">
						{x}
					</span>
				) : (
					x
				),
			)}
		</>
	)
}

/** The state column's colour, as the drawing gives it (deploys2.js D2_STATE): a running deploy stays in ink. */
const LINE_TONE: Record<string, string> = {
	succeeded: 'text-ok-ink',
	partial: 'text-warn-ink',
	failed: 'text-err-ink',
	cancelled: 'text-ink-3',
}

/** Who started a deploy: "You" for the person looking, else their name or where it came from. */
function byWho(e: Entry, me: string | undefined): string {
	if (e.startedByUserId && e.startedByUserId === me) return 'You'
	if (e.trigger === 'git' && e.branch) return `A push to ${e.branch}`
	return e.startedBy || FROM[e.trigger] || e.trigger
}

/** One deploy as a line: its version, state, a dot per part, who, when and how long. */
function Line({
	e,
	first,
	names,
	on,
	onPick,
	me,
}: {
	e: Entry
	/** The person's own id, so their deploys say "You". */
	me: string | undefined
	/** The first line sits right under the column names, with no rule of its own. */
	first: boolean
	names: (p: PartResult) => string
	on: boolean
	onPick: () => void
}) {
	const word = entryWord(e)
	const t = took(e.startedAt, e.finishedAt)
	return (
		<button
			type="button"
			aria-pressed={on}
			onClick={onPick}
			data-v7="d7-row"
			className={cn(
				'relative grid min-h-13.5 w-full grid-cols-deploy items-center gap-3.5 border-t border-line px-4.5 text-left transition-bg hover:bg-side',
				'@max-fold:grid-cols-deploy-fold @max-fold:gap-x-3 @max-fold:gap-y-1 @max-fold:px-4 @max-fold:py-2.5',
				first && 'border-t-0',
				on && 'bg-brand-soft hover:bg-brand-soft',
			)}
		>
			{on && <span aria-hidden="true" className="absolute inset-y-0 left-0 w-0.75 bg-brand" />}
			<span data-v7="d7-ic" className="inline-flex">
				<StateIcon e={e} />
			</span>
			<span data-v7="d7-ver" className="min-w-0 truncate font-medium">
				{e.rollbackOf ? (
					<>
						<b className="font-semibold">Rolled back</b>{' '}
						<span className="font-mono text-mono">
							to {shortVersion(e.parts.find((x) => x.version)?.version ?? null, versionLabel(e.tag))}
						</span>
					</>
				) : (
					<Version e={e} />
				)}
			</span>
			<span
				data-v7="d7-st"
				className={cn('text-more font-medium whitespace-nowrap @max-fold:col-start-2', LINE_TONE[e.state])}
			>
				{e.live ? (
					<span className="inline-flex h-5 items-center gap-1 rounded-6 bg-ok-soft px-1.75 text-tag font-medium whitespace-nowrap text-ok">
						Live now
					</span>
				) : (
					word.text
				)}
			</span>
			<span
				data-v7="d7-ps"
				className="flex min-w-0 flex-wrap gap-x-3 gap-y-1.5 @max-fold:col-span-2 @max-fold:col-start-2"
			>
				{e.parts.map((p, i) => {
					const c = partChip(p, i > 0 ? names(e.parts[i - 1]) : '')
					return (
						<span
							key={p.serviceId}
							data-v7="d7-p"
							data-tip={`${names(p)}: ${e.rollbackOf ? rollbackWord(p) : c.word}`}
							className={cn(
								'inline-flex items-center gap-1.5 text-note whitespace-nowrap text-ink-2',
								c.tone === 'bad' && 'text-err-ink',
								c.tone === 'wait' && 'text-ink-3',
							)}
						>
							<i aria-hidden="true" className={cn('size-1.75 rounded-full', DOT_TONE[c.tone])} />
							{names(p)}
						</span>
					)
				})}
			</span>
			<span
				data-v7="d7-by"
				data-tip={byWho(e, me)}
				className="truncate text-more text-ink-2 @max-fold:hidden"
			>
				{byWho(e, me)}
				{e.builtOn === 'github' && (
					<>
						{' · '}
						<BuiltOnGitHub builtOn={e.builtOn} ciRun={e.ciRun} plain />
					</>
				)}
			</span>
			<span
				data-v7="d7-at"
				className="text-more whitespace-nowrap text-ink-2 tabular-nums @max-fold:col-start-3 @max-fold:row-start-1"
			>
				{whenOf(e)}
			</span>
			<span
				data-v7="d7-took"
				className="text-right text-more whitespace-nowrap text-ink-2 tabular-nums @max-fold:hidden"
			>
				{t || <span className="text-ink-3">…</span>}
			</span>
		</button>
	)
}

/** The live version as the drawing writes it in Live now: the tag · short digest, or the commit for a built one. */
function LiveVersion({ e }: { e: Entry }) {
	const v = e.parts.find((x) => x.version)?.version ?? null
	const update = updateWords(e)
	if (update) return <>{update}</>
	if (e.label && !e.commit) return <>{e.label}</>
	return (
		<span className="font-mono text-mono">
			{e.commit ? e.commit.slice(0, 7) : `${versionLabel(e.tag)}${v ? ` · ${shortVersion(v)}` : ''}`}
		</span>
	)
}

/** The chosen deploy's title: the commit's message, the tag · short digest, or what a rollback restored. */
function DetailTitle({ e }: { e: Entry }) {
	const rb = rollbackLine(e, whenIn)
	if (rb) return <>{rb}</>
	const update = updateWords(e)
	if (update) return <>{update}</>
	if (e.commit) return <>{e.commitMessage}</>
	if (e.label) return <>{e.label}</>
	return <LiveVersion e={e} />
}

/** The chosen deploy: its steps, its last lines, and what can be done. */
function Detail({
	e,
	beside,
	appName,
	names,
	dbNames,
	me,
	live,
	busy,
	canAct,
	confirming,
	onRollback,
	onConfirm,
	onCancelConfirm,
	onStop,
}: {
	e: Entry
	/** Shown beside the list (with its own heading), not under its row. */
	beside: boolean
	appName: string
	names: (p: PartResult) => string
	/** The app's databases, named in the roll-back confirm. */
	dbNames: string[]
	me: string | undefined
	live: Entry | undefined
	busy: boolean
	/** The person may roll back and cancel (a developer or more). */
	canAct: boolean
	confirming: boolean
	onRollback: () => void
	onConfirm: () => void
	onCancelConfirm: () => void
	onStop: () => void
}) {
	const w = useCurrentWorkspace()
	const assistant = useOptionalAssistant()
	const word = entryWord(e)
	const failed = e.parts.filter((p) => p.state === 'failed')
	const t = took(e.startedAt, e.finishedAt)
	// One line, one separator between pieces (#1160).
	const detail = [
		{ id: 'word', text: word.text, className: cn('font-medium', WORD_TONE[word.tone]) },
		{ id: 'who', text: `${byWho(e, me)}${e.source === 'git' ? ', built here from Git' : ''}` },
		{ id: 'when', text: whenOf(e, true) },
		...(t ? [{ id: 'took', text: `took ${t}` }] : []),
	] as { id: string; text: string; className?: string }[]
	const meta = (
		<p data-testid="deploy-details" data-v7="d7-dm" className="mt-0.75 text-more text-ink-3">
			{detail.map((d, i) => (
				<span key={d.id}>
					{i > 0 && ' · '}
					<span className={d.className}>{d.text}</span>
				</span>
			))}
			{e.builtOn === 'github' && (
				<>
					{' · '}
					<BuiltOnGitHub builtOn={e.builtOn} ciRun={e.ciRun} />
				</>
			)}
		</p>
	)
	const steps = drawnSteps(e, names)
	const lines = (failed.length > 0 ? failed : e.parts).flatMap((p) => p.lastLines ?? [])
	const apps = e.parts.filter((p) => p.kind === 'app')
	const liveVer = live?.parts.find((x) => x.version)?.version ?? null
	const thisVer = e.parts.find((x) => x.version)?.version ?? null
	return (
		<div
			data-v7="d7-detail"
			className={cn(
				'bg-bg',
				beside ? 'rounded-16 px-5.5 pt-5.5 pb-5 shadow-line' : 'rounded-12 p-4.5 shadow-lift',
			)}
		>
			{beside ? (
				<div data-v7="d7-dh" className="grid grid-cols-detail-head gap-3 border-b border-line pb-4">
					<span data-v7="d7-ic" className="inline-flex">
						<StateIcon e={e} />
					</span>
					<div className="min-w-0">
						<p data-v7="d7-dt" className="text-base leading-normal font-semibold tracking-h2 wrap-anywhere">
							<DetailTitle e={e} />
						</p>
						{meta}
					</div>
				</div>
			) : null}
			{failed.map((p) => (
				<p
					key={p.serviceId}
					data-v7="d7-why"
					className="mt-4 flex items-start gap-2.25 rounded-10 bg-err-soft px-3.25 py-2.75 text-ui"
				>
					<Glyph name="alert" size="sm" className="mt-0.5 text-err-ink" />
					<span>
						{e.source === 'git'
							? 'Built here from Git.'
							: p.before
								? `${names(p)} kept the ${whenIn(p.before.at)} version.`
								: `Nothing was live for ${names(p)} before, so it is not running.`}
					</span>
				</p>
			))}
			<ol data-v7="d7-steps" aria-label="Steps" className="mt-4 steps-thread">
				{steps.map((s) => (
					<li
						key={s.id}
						data-state={s.state}
						data-v7={`d7-step-${s.state}`}
						className={cn(
							'relative flex h-8 items-center gap-3 text-ui',
							s.state === 'bad' && 'font-medium text-err-ink',
							s.state === 'run' && 'font-semibold',
							(s.state === 'wait' || s.state === 'skip') && 'text-ink-3',
						)}
					>
						<span
							data-v7={`d7-step-m-${s.state}`}
							className={cn(
								'relative grid size-5.25 place-items-center rounded-half',
								STEP_MARK[s.state].ring,
							)}
						>
							<Glyph
								name={STEP_MARK[s.state].icon}
								size="sm"
								label={STEP_MARK[s.state].label}
								className={cn('size-3', STEP_MARK[s.state].tone)}
							/>
						</span>
						{s.text}
					</li>
				))}
			</ol>
			{lines.length > 0 && (
				<div data-v7="d7-tail" className="mt-4">
					<p className="mb-1.5">{failed.length > 0 ? 'Its last lines' : 'The last lines'}</p>
					<pre
						data-v7="d7-term"
						className="m-0 overflow-auto rounded-13 bg-term px-4 py-3 font-mono text-xs leading-term wrap-anywhere whitespace-pre-wrap text-term-ink"
					>
						{lines.join('\n')}
					</pre>
				</div>
			)}
			<div data-v7="d7-acts" className="mt-4 flex flex-wrap items-center gap-2 border-t border-line pt-4">
				{isGoing(e) && canAct && (
					<Button size="sm" variant="outline" disabled={busy} onClick={onStop} data-v7="btn-cancel">
						<Glyph name="x" size="sm" />
						Cancel
					</Button>
				)}
				{failed.length > 0 && assistant && (
					<button
						type="button"
						data-v7="btn-explain"
						className={cn(buttonVariants({ variant: 'ghost', size: 'sm' }), 'text-brand')}
						onClick={() =>
							assistant.shortcut(
								{ label: 'Explain', context: { kind: 'explain', deploymentId: failedDeploymentId(e) } },
								'Why did this deploy fail?',
							)
						}
					>
						<Glyph name="sparkle" size="sm" />
						Explain
					</button>
				)}
				{canAct && canRollBack(e) ? (
					<Button
						size="sm"
						variant="outline"
						disabled={busy || confirming}
						onClick={onRollback}
						data-v7="btn-roll"
					>
						<Glyph name="undo" size="sm" />
						Roll back to this
					</Button>
				) : !e.live && e.versionLive ? (
					<span className="text-note text-ink-3">This version is live</span>
				) : null}
				<Go
					href={`/${w.id}/deployments/${e.deploymentIds[0]}`}
					data-v7="btn-ghost-sm"
					className={cn(buttonVariants({ variant: 'ghost', size: 'sm' }), 'ml-auto')}
				>
					Every step and log
					<Glyph name="arrow" size="sm" />
				</Go>
			</div>
			{confirming && (
				<div data-v7="d7-confirm" className="mt-3.5 rounded-12 bg-fill px-4 py-3.5 text-ui">
					<p data-v7="d7-confirm-q">
						<b className="font-semibold">
							Roll {appName} back to the {whenIn(e.createdAt)} deploy?
						</b>
					</p>
					<dl data-v7="d7-confirm-dl" className="mt-2 grid gap-1.5">
						<div data-v7="d7-confirm-row" className="flex justify-between gap-3">
							<dt data-v7="d7-confirm-dt" className="text-ink-2">
								{apps.map(names).join(', ')}
							</dt>
							<dd data-v7="d7-confirm-dd" className="m-0 text-right">
								<span className="font-mono text-mono">{shortVersion(liveVer)}</span> →{' '}
								<span className="font-mono text-mono">{shortVersion(thisVer)}</span>
							</dd>
						</div>
						{dbNames.length > 0 && (
							<div data-v7="d7-confirm-row" className="flex justify-between gap-3">
								<dt data-v7="d7-confirm-dt" className="text-ink-2">
									{dbNames.join(', ')}
								</dt>
								<dd data-v7="d7-confirm-dd" className="m-0 text-right text-ink-3">
									Not touched: data is never rolled back
								</dd>
							</div>
						)}
						<div data-v7="d7-confirm-row" className="flex justify-between gap-3">
							<dt data-v7="d7-confirm-dt" className="text-ink-2">
								Variables
							</dt>
							<dd data-v7="d7-confirm-dd" className="m-0 text-right text-ink-3">
								Keep their current values
							</dd>
						</div>
					</dl>
					<div className="mt-3 flex gap-2">
						<Button size="sm" disabled={busy} onClick={onConfirm} data-v7="d7-confirm-go">
							Roll back
						</Button>
						<Button size="sm" variant="ghost" onClick={onCancelConfirm} data-v7="d7-confirm-no">
							Cancel
						</Button>
					</div>
				</div>
			)}
		</div>
	)
}

/** The middle of a list of durations, in words; empty when nothing finished. */
function usualTook(list: Entry[]): string {
	const s = list
		// Every deploy that ran to its end, a partly failed one too.
		.filter((e) => (e.state === 'succeeded' || e.state === 'partial') && e.startedAt && e.finishedAt)
		.map((e) => Math.max(0, (Date.parse(e.finishedAt ?? '') - Date.parse(e.startedAt ?? '')) / 1000))
		.sort((a, b) => a - b)
	if (s.length === 0) return ''
	const mid = s[Math.floor(s.length / 2)]
	return took(new Date(0).toISOString(), new Date(mid * 1000).toISOString())
}

/** Whether a time falls on today's date, where the person is. */
const isToday = (iso: string) => new Date(iso).toDateString() === new Date().toDateString()

/** The app's deployments in the environment shown. */
export function AppDeployments({
	p,
	env,
	canDeploy,
	onDeploy,
}: {
	p: Project
	env?: Environment
	canDeploy: boolean
	onDeploy: () => void
}) {
	const w = useCurrentWorkspace()
	const me = useMe()
	const qc = useQueryClient()
	const refresh = useRefreshService()
	const [part, setPart] = useState(EVERY_PART)
	const [state, setState] = useState('all')
	const [confirmId, setConfirmId] = useState<string | null>(null)
	const [pick, setPick] = useState<string | null>(null)
	const [busy, setBusy] = useState(false)
	const [error, setError] = useState('')
	const q = useQuery(appDeploysQuery(w.id, env?.id ?? '', state, part))
	const trig = useQuery({ ...appTriggersQuery(w.id, env?.id ?? ''), enabled: !!env })
	// Deploys of every part, so a row can name them whatever the filter is.
	const all = useQuery({ ...appDeploysQuery(w.id, env?.id ?? '', 'all', EVERY_PART), enabled: !!env })
	const list = q.data ?? []
	const everything = all.data ?? list
	// ?roll=<deploy> (the assistant's roll back card): that deploy is chosen and
	// its Roll back question opens, once. The person still answers it.
	const rollTo = useRouterState({ select: (s) => (s.location.search as { roll?: string }).roll })
	const asked = useRef('')
	useEffect(() => {
		if (!rollTo || asked.current === rollTo) return
		const e = (q.data ?? []).find((x) => x.id === rollTo)
		if (!e) return
		asked.current = rollTo
		setPick(e.id)
		if (canDeploy && canRollBack(e)) setConfirmId(e.id)
	}, [rollTo, q.data, canDeploy])
	const live = everything.find((e) => e.live)
	const going = everything.some(isGoing)
	const names = new Map((env?.services ?? []).map((s) => [s.id, s.name]))
	const dbNames = (env?.services ?? []).filter((s) => s.kind !== 'app').map((s) => s.name)
	// The parts that run code first, then the databases, as the drawing lists them.
	const partsList: PickPart[] = [...(env?.services ?? [])]
		.sort((a, b) => Number(b.kind === 'app') - Number(a.kind === 'app'))
		.map((s) => ({ id: s.id, name: s.name, runsCode: s.kind === 'app' }))
	const branch = env?.gitBranch
	// Each app part's real source (not what past deploys came by).
	const sources = useQueries({
		queries: (env?.services ?? [])
			.filter((s) => s.kind === 'app')
			.map((s) => ({ ...serviceQuery(w.id, s.id), enabled: !!env })),
	})
	const fromGit = sources.flatMap((r) => (r.data?.source?.active === 'git' ? [r.data] : []))
	const arrival = arrivalsLine(
		{
			git: {
				names: fromGit.filter((x) => !x.sourceAccessLost).map((x) => x.name),
				waitsForChecks: fromGit.every((x) => x.source?.git.waitForChecks !== false),
			},
			lost: fromGit.filter((x) => x.sourceAccessLost).map((x) => x.name),
			registry: (trig.data?.registry ?? []).map((r) => ({
				image: r.image,
				tag: r.pattern,
				everySeconds: r.everySeconds,
			})),
			ci: everything.some((e) => e.trigger === 'ci'),
		},
		branch,
	)
	const appName = p.name
	const nameOf = (x: PartResult) => names.get(x.serviceId) ?? x.name
	const chosen = list.find((e) => e.id === pick) ?? list[0]
	const box = useRef<HTMLDivElement>(null)
	const beside = useWidth(box) >= SPLIT
	const today = everything.filter((e) => isToday(e.createdAt))
	const failedToday = today.filter((e) => e.state === 'failed' || e.state === 'partial').length
	const usual = usualTook(everything)
	const watches = trig.data?.registry ?? []

	const roll = async (e: Entry) => {
		setBusy(true)
		setError('')
		try {
			await api(`${wsPath(w.id)}/deploys/${e.id}/rollback`, { method: 'POST', body: {} })
			toast('Rolling back. A new entry is added to the list.')
			setConfirmId(null)
			await Promise.all([
				qc.invalidateQueries({ queryKey: ['app-deploys'] }),
				qc.invalidateQueries({ queryKey: ['app-triggers'] }),
				env ? refresh(w.id, undefined, env.id) : Promise.resolve(),
			])
		} catch (err) {
			setError(err instanceof Error ? err.message : 'Nothing was rolled back. Try again.')
		} finally {
			setBusy(false)
		}
	}

	const stop = async (e: Entry) => {
		setBusy(true)
		setError('')
		try {
			await api(`${wsPath(w.id)}/deploys/${e.id}/cancel`, { method: 'POST', body: {} })
			toast('Cancelling. What is live now keeps running.')
			await Promise.all([
				qc.invalidateQueries({ queryKey: ['app-deploys'] }),
				qc.invalidateQueries({ queryKey: ['app-triggers'] }),
				env ? refresh(w.id, undefined, env.id) : Promise.resolve(),
			])
		} catch (err) {
			setError(err instanceof Error ? err.message : 'The deploy was not cancelled. Try again.')
		} finally {
			setBusy(false)
		}
	}

	const detailOf = (e: Entry) => (
		<Detail
			e={e}
			beside={beside}
			appName={appName}
			names={nameOf}
			live={live}
			busy={busy}
			canAct={canDeploy}
			dbNames={dbNames}
			me={me.data?.user.id}
			confirming={confirmId === e.id}
			onRollback={() => setConfirmId(e.id)}
			onConfirm={() => roll(e)}
			onCancelConfirm={() => setConfirmId(null)}
			onStop={() => stop(e)}
		/>
	)

	return (
		<div ref={box} data-v7="d7" className="@container mt-6.5 grid min-h-0 gap-7.5">
			<section
				aria-label="Live now"
				data-v7="d7-top"
				className="flex flex-wrap items-end gap-x-12 gap-y-6 border-b border-line pb-6"
			>
				<div data-v7="d7-now" className="min-w-0 flex-1 basis-105">
					<p data-v7="d7-now-k" className="text-note font-medium text-ink-3">
						Live now
					</p>
					<p
						data-v7="d7-now-v"
						className="mt-0.75 flex flex-wrap items-baseline gap-3 text-lead font-semibold tracking-lead"
					>
						{live ? (
							<>
								<LiveVersion e={live} />
								<span
									data-v7="d7-since"
									className="text-sm leading-normal font-medium tracking-normal text-ink-2"
								>
									since {when(live.finishedAt ?? live.createdAt)}
									{live.rollbackOf ? ', rolled back' : ''}
								</span>
							</>
						) : (
							<span className="text-ink-3">Nothing yet</span>
						)}
					</p>
					<p data-v7="d7-src" className="mt-1.5 text-more text-ink-3">
						{arrival.startsWith('New versions come from') ? (
							<Mono text={arrival} words={watches.flatMap((r) => [r.image, r.pattern])} />
						) : (
							arrival
						)}
					</p>
				</div>
				<PageSum
					label="These deploys"
					v7="d7-sum"
					items={[
						{ label: 'Today', value: `${today.length} ${today.length === 1 ? 'deploy' : 'deploys'}` },
						{
							label: 'Failed',
							value: <span className={cn(failedToday > 0 && 'text-err-ink')}>{failedToday}</span>,
						},
						{ label: 'Usually takes', value: usual || '—' },
					]}
				/>
				{canDeploy ? (
					<Button
						disabled={going}
						onClick={onDeploy}
						data-v7="btn-primary"
						data-tip={going ? 'A deploy is running; another waits until it ends' : undefined}
					>
						<Glyph name="rocket" />
						Deploy
					</Button>
				) : (
					<p className="max-w-60 text-right text-note text-ink-3">
						Deploying and rolling back are for developers and above. Ask an admin if you need to.
					</p>
				)}
			</section>

			<FormError>{error}</FormError>
			{q.isError && <p className="text-ink-2">The deployments could not be read. {q.error.message}</p>}

			<div
				data-v7="d7-grid"
				className={cn('grid align-start gap-x-10 gap-y-8', beside ? 'grid-cols-split' : 'grid-cols-1')}
			>
				<section aria-label="Deploys">
					<div data-v7="d7-bar" className="mb-3 flex flex-wrap items-center justify-between gap-2.5">
						<PartPick parts={partsList} value={part} onChange={setPart} />
						<select
							aria-label="State"
							value={state}
							onChange={(e) => setState(e.target.value)}
							data-v7="d7-state"
							className="h-8 rounded-lg bg-bg px-2.75 shadow-edge transition-edge outline-none focus:shadow-focus"
						>
							<option value="all">Every state</option>
							<option value="failed">Failed or partly</option>
							<option value="done">Replaced</option>
						</select>
					</div>
					<div data-v7="d7-table" className="overflow-hidden rounded-14 shadow-line">
						<div
							aria-hidden="true"
							data-v7="d7-head"
							className="grid h-9.5 grid-cols-deploy items-center gap-3.5 border-b border-line bg-side px-4.5 text-xs leading-normal font-medium text-ink-3 @max-fold:hidden"
						>
							<span />
							<span>Version</span>
							<span>State</span>
							<span>Parts</span>
							<span>By</span>
							<span>At</span>
							<span>Took</span>
						</div>
						{q.isSuccess && list.length === 0 && (
							<p data-v7="d7-empty" className="py-9 text-center text-ink-3">
								No deploys of this part yet.
							</p>
						)}
						{list.length > 0 && (
							<ul aria-label="Deploys">
								{list.map((e, i) => (
									<li key={e.id}>
										<Line
											e={e}
											me={me.data?.user.id}
											first={i === 0}
											names={nameOf}
											on={e === chosen}
											onPick={() => setPick(e.id)}
										/>
										{e === chosen && !beside && (
											<div
												data-v7="d7-inline"
												className="bg-brand-soft px-4.5 pt-1 pb-4.5 pl-13.5 @max-fold:pl-4"
											>
												{detailOf(e)}
											</div>
										)}
									</li>
								))}
							</ul>
						)}
					</div>
					<p className="mt-2.5 text-note text-ink-3">Times in your time zone ({zoneName()}).</p>
				</section>
				{beside && chosen && (
					<aside data-v7="d7-side" aria-label="The chosen deploy" className="sticky top-4.5">
						{detailOf(chosen)}
					</aside>
				)}
			</div>

			<section data-v7="d7-trig" className="pt-1.5">
				<div className="mb-2.5 flex flex-wrap items-center justify-between gap-3">
					<h2 data-v7="d7-trig-h" className="flex items-center gap-1.75 text-h2 font-semibold tracking-h2">
						What asked for a deploy
					</h2>
					<span data-v7="d7-trig-note" className="text-note text-ink-3">
						{watches.length > 0 &&
							`Registry last checked ${watches.map((r) => (r.checkedAt ? when(r.checkedAt) : 'not yet')).join(', ')}. `}
						Checks that found nothing new are not listed.
					</span>
				</div>
				<table data-v7="d7-trig-table" className="mt-2 w-full border-collapse text-more">
					<thead>
						<tr>
							{['At', 'Parts', 'From', 'What happened'].map((h) => (
								<th
									key={h}
									data-v7="d7-trig-th"
									className="border-b border-line py-1.5 pr-2.5 text-left font-medium text-ink-3"
								>
									{h}
								</th>
							))}
						</tr>
					</thead>
					<tbody>
						{(trig.data?.triggers ?? []).map((t) => (
							<tr key={t.id}>
								<td data-v7="d7-trig-td" className="border-b border-line py-2 pr-2.5 align-top tabular-nums">
									{when(t.at)}
								</td>
								<td className="border-b border-line py-2 pr-2.5 align-top">
									{t.parts.map((x) => names.get(x.id) ?? x.name).join(', ') || 'Everything'}
								</td>
								<td className="border-b border-line py-2 pr-2.5 align-top">
									{t.startedBy || FROM[t.source] || t.source}
								</td>
								<td className="border-b border-line py-2 pr-2.5 align-top">
									{t.reason || OUTCOME[t.outcome] || t.outcome}
								</td>
							</tr>
						))}
					</tbody>
				</table>
			</section>
		</div>
	)
}
