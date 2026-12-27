// AI (redesign/3-2-0-ai): what AIs ask to change and wait for, how one connects, what it may ask
// for, and what it did. The AI never acts by itself: every change waits here for a person.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useEffect, useRef, useState } from 'react'
import { toast } from 'sonner'
import {
	aiChangesQuery,
	aiHistoryQuery,
	aiRequestsQuery,
	allowChange,
	type Change,
	undoRequest,
} from '@/api/ai'
import { lookedAt, mcpCallsQuery } from '@/api/mcp'
import { useOptionalAssistant } from '@/assistant/useAssistant'
import { useMe } from '@/auth/session'
import { Glyph, type GlyphName } from '@/components/glyph'
import { Go } from '@/components/link'
import { PageHead, PanelBar, PanelNote } from '@/components/page-head'
import { Amount, Jump, Panel, StateBadge, SymbolTile } from '@/components/panel'
import { Seg } from '@/components/seg'
import { Button, buttonVariants } from '@/components/ui/button'
import { Switch } from '@/components/ui/switch'
import { agoTiny, when } from '@/lib/format'
import { cn } from '@/lib/utils'
import { Connect } from '@/routes/ai/Connect'
import { RequestCard, useSettled, whoAsks } from '@/routes/ai/request'
import { AppTile } from '@/routes/apps/app-header'
import { atLeast, useCurrentWorkspace } from '@/workspace'

export type AITab = 'connect' | 'may' | 'did'

const TABS: [AITab | '', string][] = [
	['', 'Waiting for you'],
	['connect', 'Connect'],
	['may', 'What it may do'],
	['did', 'What it did'],
]

/** The AI page. */
export function AIPage({ tab }: { tab?: AITab }) {
	const w = useCurrentWorkspace()
	const requests = useQuery(aiRequestsQuery(w.id))
	const waiting = (requests.data ?? []).filter((r) => r.state === 'waiting').length
	const tabs = useRef<HTMLElement>(null)
	// On a phone the row scrolls: the tab that is open is always in sight.
	// biome-ignore lint/correctness/useExhaustiveDependencies: when the tab changes
	useEffect(() => {
		tabs.current?.querySelector('[aria-current]')?.scrollIntoView?.({ block: 'nearest', inline: 'nearest' })
	}, [tab])
	return (
		<div className="@container/page tracking-body">
			<PageHead title="AI" />
			<nav
				ref={tabs}
				aria-label="AI"
				className="-mt-1 mb-5 flex gap-1 overflow-x-auto overflow-y-hidden border-b border-line [scrollbar-width:none]"
			>
				{TABS.map(([k, label]) => (
					<Go
						key={k}
						href={`/${w.id}/ai${k ? `/${k}` : ''}`}
						aria-current={k === (tab ?? '') ? 'page' : undefined}
						className={cn(
							'-mb-px flex items-center gap-2 border-b-2 px-3 py-2.5 font-name whitespace-nowrap max-sm:px-1.25 max-sm:text-more',
							k === (tab ?? '') ? 'border-brand text-brand' : 'border-transparent text-ink-2 hover:text-ink',
						)}
					>
						{label}
						{!k && waiting > 0 && <Amount>{waiting}</Amount>}
					</Go>
				))}
			</nav>
			{!tab && <WaitingTab />}
			{tab === 'connect' && <Connect />}
			{tab === 'may' && <MayTab />}
			{tab === 'did' && <DidTab />}
		</div>
	)
}

function WaitingTab() {
	const w = useCurrentWorkspace()
	const ai = useOptionalAssistant()
	const q = useQuery(aiRequestsQuery(w.id))
	const list = q.data ?? []
	// What waits first; then what ran or was decided in the last day.
	const open = list.filter((r) => r.state === 'waiting' || r.state === 'running')
	const ended = list.filter((r) => !open.includes(r))
	return (
		<>
			<p className="mb-4 max-w-180 leading-edit text-ink-2">
				The AI asks before every change. Nothing happens until you approve it.
			</p>
			<div className="grid max-w-215 gap-4">
				{q.isPending ? (
					<Panel>
						<PanelNote status>Looking for what waits…</PanelNote>
					</Panel>
				) : q.isError ? (
					<Panel>
						<PanelNote>
							<p className="mb-3">The requests could not be read. {q.error.message}</p>
							<Button size="sm" variant="outline" onClick={() => q.refetch()}>
								Try again
							</Button>
						</PanelNote>
					</Panel>
				) : (
					open.length === 0 && (
						<Panel>
							<div className="grid justify-items-center gap-2 px-5 py-11 text-center text-ink-2">
								<Glyph name="okc" className="text-ok-ink" />
								<b className="font-name text-ink">Nothing is waiting for you</b>
								<p className="mb-1.5">
									{atLeast(w.role, 'developer')
										? 'When an AI wants to change something, it shows up here.'
										: 'Requests are for developers, admins and owners.'}
								</p>
								<Go href={`/${w.id}/ai/connect`} className={buttonVariants()}>
									Connect an AI
								</Go>
							</div>
						</Panel>
					)
				)}
				{open.map((r) => (
					<RequestCard
						key={r.id}
						ws={w.id}
						r={r}
						onAsk={
							ai
								? () =>
										ai.shortcut(
											{ label: r.title, context: { kind: 'dock' } },
											`${whoAsks(r)} asks: “${r.title}”. What happens if I approve it?`,
										)
								: undefined
						}
					/>
				))}
				{ended.length > 0 && <h2 className="mt-2 text-sec font-panel">Decided in the last day</h2>}
				{ended.map((r) => (
					<RequestCard key={r.id} ws={w.id} r={r} />
				))}
			</div>
		</>
	)
}

const GROUP_ICON: Record<string, GlyphName> = {
	Apps: 'box',
	Variables: 'braces',
	Addresses: 'globe',
	Databases: 'database',
	Backups: 'download',
	'Environments and previews': 'layers',
	'Servers and alerts': 'server',
	'Moving in and files': 'files',
}

/** What no AI may ask for: it is not in the catalogue (internal/airequests), and nothing turns it on. */
const NEVER = [
	'Delete an app, a database, a server or a backup',
	'See a secret value',
	'Invite people or change what they may do',
	'Make keys or connect another AI',
	'Connect a new server',
	'Update Stackstead or change its settings',
	'Approve its own request or change this page',
]

function MayTab() {
	const w = useCurrentWorkspace()
	const qc = useQueryClient()
	const q = useQuery(aiChangesQuery(w.id))
	const set = useMutation({
		mutationFn: ({ name, on }: { name: string; on: boolean }) => allowChange(w.id, name, on),
		onError: (e) => toast.error(e.message),
		onSettled: () => qc.invalidateQueries({ queryKey: ['ai', w.id, 'changes'] }),
	})
	if (q.isPending) return <PanelNote status>Looking…</PanelNote>
	if (q.isError) return <PanelNote>{q.error.message}</PanelNote>
	const { changes, canChange } = q.data
	const groups = new Map<string, Change[]>()
	for (const c of changes) groups.set(c.group, [...(groups.get(c.group) ?? []), c])
	const row = 'flex items-center gap-3 border-t border-line px-5.5 py-2.5 text-more max-sm:px-4'
	return (
		<>
			<p className="mb-4 max-w-180 leading-edit text-ink-2">
				<b className="font-name text-ink">
					{changes.filter((c) => c.allowed).length} of {changes.length}
				</b>{' '}
				are on, and each one asks you first. An AI never gets more than the person who connected it.
				{!canChange && ' An owner or admin changes this list.'}
			</p>
			<div className="gap-5 lg:columns-2">
				{[...groups].map(([g, list]) => (
					<Panel
						key={g}
						label={g}
						className="mb-5 break-inside-avoid"
						title={
							<>
								<Glyph name={GROUP_ICON[g] ?? 'box'} className="text-brand" />
								{g}
							</>
						}
					>
						{list.map((c) => {
							const going = set.isPending && set.variables.name === c.name
							const on = going ? set.variables.on : c.allowed
							return (
								<div key={c.name} className={row}>
									<span className="min-w-0 flex-1">
										{c.label}
										{c.hint && <small className="block text-note text-ink-3">{c.hint}</small>}
									</span>
									<small className={cn('text-note', on ? 'text-brand' : 'text-ink-3')}>
										{on ? 'Asks first' : 'Off'}
									</small>
									<Switch
										aria-label={c.label}
										checked={on}
										disabled={!canChange || going}
										onCheckedChange={(v) => set.mutate({ name: c.name, on: v })}
									/>
								</div>
							)
						})}
					</Panel>
				))}
				<Panel
					label="Never"
					className="mb-5 break-inside-avoid"
					title={
						<>
							<Glyph name="ban" className="text-ink-3" />
							Never
						</>
					}
				>
					{NEVER.map((x) => (
						<div key={x} className={row}>
							<span className="min-w-0 flex-1">{x}</span>
							<Glyph name="lock" size="sm" className="text-ink-3" />
						</div>
					))}
				</Panel>
			</div>
		</>
	)
}

/** What it did: the changes it asked for and how each ended; and, if asked, everything it looked at. */
function DidTab() {
	const w = useCurrentWorkspace()
	const settled = useSettled(w.id)
	const me = useMe().data?.user.email
	const [show, setShow] = useState<'changes' | 'all'>('changes')
	const requests = useQuery(aiHistoryQuery(w.id))
	const calls = useQuery({ ...mcpCallsQuery(w.id), enabled: show === 'all' })
	const q = show === 'all' && !requests.isPending ? calls : requests
	const asks = (requests.data ?? [])
		.filter((r) => r.state !== 'waiting' && r.state !== 'running')
		.map((r) => ({ at: r.finishedAt ?? r.createdAt, key: r.id, r, c: undefined }))
	const looks = (show === 'all' ? (calls.data ?? []) : [])
		// Asking is a line of its own, by its request.
		.filter((c) => !['request_changes', 'get_request', 'withdraw_request', 'list_changes'].includes(c.tool))
		.map((c) => ({ at: c.at, key: c.id, r: undefined, c }))
	const list = [...asks, ...looks].sort((a, b) => Date.parse(b.at) - Date.parse(a.at))
	return (
		<Panel label="What it did">
			<PanelBar>
				<Seg
					label="Show"
					small
					value={show}
					onChange={setShow}
					options={[
						['changes', 'Changes'],
						['all', 'Everything it looked at too'],
					]}
				/>
				<Jump href={`/${w.id}/activity`}>Activity</Jump>
			</PanelBar>
			{q.isPending ? (
				<PanelNote status>Looking…</PanelNote>
			) : q.isError ? (
				<PanelNote>{q.error.message}</PanelNote>
			) : list.length === 0 ? (
				<PanelNote>
					{show === 'changes' ? 'No AI has asked for a change yet.' : 'No AI has looked at anything yet.'}
				</PanelNote>
			) : (
				<ul className="m-0 list-none p-0">
					{list.map(({ at, key, r, c }) => (
						<li
							key={key}
							className="grid grid-cols-ai-did items-center gap-3.5 border-t border-line px-5.5 py-3.25 max-sm:px-4"
						>
							{r?.project ? (
								<AppTile name={r.project} mark />
							) : (
								<SymbolTile name={r ? 'sparkle' : 'eye'} className="size-7.75 rounded-9" />
							)}
							<div className="min-w-0">
								<b className="block font-name wrap-anywhere">{r ? r.title : lookedAt(c)}</b>
								<small className="text-note text-ink-3 wrap-anywhere" title={when(at)}>
									{r
										? `${whoAsks(r)} · ${agoTiny(at)}${
												r.decidedBy
													? ` · ${r.state === 'declined' ? 'declined' : 'approved'} by ${r.decidedBy === me ? 'you' : r.decidedBy}`
													: ''
											}`
										: `${c.client || c.key} · ${agoTiny(at)}`}
								</small>
								{r?.reason && <small className="block text-note text-ink-2 wrap-anywhere">{r.reason}</small>}
							</div>
							<span className="flex flex-wrap items-center justify-end gap-2">
								{r ? (
									<StateBadge
										tone={r.state === 'done' && !r.undoneAt ? 'ok' : r.state === 'failed' ? 'err' : 'off'}
									>
										{r.undoneAt
											? 'Undone'
											: {
													done: 'Done',
													failed: 'Did not work',
													declined: 'Declined',
													withdrawn: 'Taken back',
													expired: 'Not decided',
													waiting: '',
													running: '',
												}[r.state]}
									</StateBadge>
								) : (
									<StateBadge tone={c.result === 'answered' ? 'off' : 'warn'}>
										{c.result === 'answered' ? 'Looked' : c.result === 'refused' ? 'Refused' : 'Failed'}
									</StateBadge>
								)}
								{r && r.state === 'done' && r.canUndo && !r.undoneAt && r.mayDecide && (
									<UndoButton ws={w.id} id={r.id} title={r.title} onDone={settled} />
								)}
							</span>
						</li>
					))}
				</ul>
			)}
		</Panel>
	)
}

function UndoButton({
	ws,
	id,
	title,
	onDone,
}: {
	ws: string
	id: string
	title: string
	onDone: () => void
}) {
	const undo = useMutation({
		mutationFn: () => undoRequest(ws, id),
		onSuccess: () => toast.success('Undone.'),
		onError: (e) => toast.error(e.message),
		onSettled: onDone,
	})
	return (
		<Button
			size="sm"
			variant="outline"
			aria-label={`Undo: ${title}`}
			disabled={undo.isPending}
			onClick={() => undo.mutate()}
		>
			{undo.isPending ? 'Undoing…' : 'Undo'}
		</Button>
	)
}
