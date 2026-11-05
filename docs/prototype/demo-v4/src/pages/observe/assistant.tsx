// Approvals & AI (demo v2's assistant.js): actions waiting for a person (with
// what changes, what runs, effect, undo), conversations with their tool calls,
// what the assistant may do on its own (playbooks), and MCP clients.
// #/assistant?approval=apr-2 opens that approval.
import { LockIcon, MessageCircleIcon, PlugZapIcon, SparklesIcon } from 'lucide-react'
import { type ReactNode, useCallback, useEffect, useRef, useState, useSyncExternalStore } from 'react'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { Sheet, SheetContent, SheetDescription, SheetFooter, SheetHeader, SheetTitle } from '@/components/ui/sheet'
import { cn } from '@/lib/utils'
import { A, EmptyState, Hint, PageHeader, Panel, SimpleTable, Status, Tag } from '../../components/kit'
import { StepRunner } from '../../components/steps'
import type { Approval, McpCall, WorkspaceData } from '../../data/types'
import { useApp } from '../../state'
import { Confirm, RISK_TONE, RouteTabs } from './ui'

/* ---------- Autonomy mode, kept for the session (shared with Settings) ---------- */

export type Mode = 'ask' | 'balanced' | 'bold'
let mode: Mode = 'balanced'
const subs = new Set<() => void>()
export function useAutonomy(): [Mode, (m: Mode) => void] {
	const m = useSyncExternalStore(
		(cb) => {
			subs.add(cb)
			return () => subs.delete(cb)
		},
		() => mode,
	)
	return [
		m,
		(x) => {
			mode = x
			subs.forEach((f) => f())
		},
	]
}
export const MODES: [Mode, string, string][] = [
	['ask', 'Always ask first', 'Explains and proposes, never acts alone.'],
	['balanced', 'Fix safe things, ask for the rest', 'Recommended. Safe fixes are reported in Activity.'],
	['bold', 'Fix what it can, report after', 'For experienced teams. Still never deletes or spends.'],
]

/* ---------- Approve / decline ---------- */

const RUN_STEPS: Record<string, string[]> = {
	'apr-1': ['Clearing build cache older than 7 days (11.2 GB)', 'Removing 9 unused images (3.4 GB)', 'Trimming system logs older than 30 days (1.1 GB)', 'edge-01 disk now 61%'],
	'apr-2': ['Saving a settings snapshot (undo point)', 'Applying 2 CPU, 1536 MB, 2 replicas', 'Rolling restart, one replica at a time', 'p95 back to 380 ms within 2 minutes'],
	'apr-3': ['Snapshot of orders-db (212 MB)', 'Running 2 migrations', 'Migrations finished in 3.1 s', 'Health check passed'],
}

/** The service an approval acts on (typed to confirm a high-risk one). */
function targetOf(a: Approval, ws: WorkspaceData): string {
	if (a.id === 'apr-1') return 'edge-01'
	const s = ws.services.find((x) => a.title.includes(x.title) || a.title.includes(x.name))
	return s?.name ?? ws.servers.find((x) => a.title.includes(x.name))?.name ?? 'approve'
}

function applyApproval(w: WorkspaceData, a: Approval, target: string) {
	w.approvals = w.approvals.filter((x) => x.id !== a.id)
	w.issues = w.issues.filter((i) => i.approval !== a.id)
	if (a.id === 'apr-1') {
		w.issues = w.issues.filter((i) => i.id !== 'iss-2')
		const s = w.servers.find((x) => x.id === 'edge-01')
		if (s) Object.assign(s, { disk: 61, status: 'ok' })
	}
	if (a.id === 'apr-2') {
		w.issues = w.issues.filter((i) => i.id !== 'iss-3')
		const s = w.services.find((x) => x.id === 'booking-api')
		if (s) Object.assign(s, { status: 'healthy', p95: 380, errRate: 0.2, cpu: 34, memMb: 980, memLimitMb: 1536, cpuLimit: 2, replicas: 2 })
	}
	if (a.by.includes('MCP')) {
		const c = w.mcpCalls.find((x) => x.result.startsWith('Waiting'))
		if (c) c.result = 'Answered (approved by Kingsley)'
	}
	w.activity.unshift({ t: 'now', day: 'Today', actor: 'user', who: 'Kingsley', what: `approved "${a.title}" proposed by ${a.by}`, target, tag: 'Approved' })
}

function useDecline() {
	const { update } = useApp()
	return (a: Approval) => {
		update((w) => {
			w.approvals = w.approvals.filter((x) => x.id !== a.id)
			if (a.by.includes('MCP')) {
				const c = w.mcpCalls.find((x) => x.result.startsWith('Waiting'))
				if (c) c.result = 'Refused (declined by Kingsley)'
			}
			w.activity.unshift({ t: 'now', day: 'Today', actor: 'user', who: 'Kingsley', what: `declined "${a.title}"`, target: 'assistant' })
		})
		toast('Declined. Nothing was changed.')
	}
}

function Who({ a }: { a: Approval }) {
	return a.by.includes('MCP') ? (
		<Tag className="gap-1">
			<PlugZapIcon className="size-3" />
			MCP client
		</Tag>
	) : (
		<Tag className="gap-1">
			<SparklesIcon className="size-3" />
			Assistant
		</Tag>
	)
}

function Section({ title, children }: { title: string; children: ReactNode }) {
	return (
		<div>
			<p className="mb-1 font-medium">{title}</p>
			{children}
		</div>
	)
}

function ApprovalSheet({ id, onClose }: { id: string; onClose: () => void }) {
	const { ws, update, ask } = useApp()
	const [a] = useState(() => ws.approvals.find((x) => x.id === id))
	const [phase, setPhase] = useState<'review' | 'running' | 'done'>('review')
	const [typing, setTyping] = useState(false)
	const target = a ? targetOf(a, ws) : ''
	const decline = useDecline()
	const finished = useRef(false)

	useEffect(() => {
		if (!a) {
			toast('That approval was already handled.')
			onClose()
		}
	}, [a, onClose])

	const onDone = useCallback(() => {
		if (finished.current || !a) return
		finished.current = true
		update((w) => applyApproval(w, a, target))
		setPhase('done')
		toast.success(`Done: ${a.title}. Recorded in Activity with an undo point.`)
	}, [a, target, update])

	if (!a) return null
	const high = a.risk === 'high'

	return (
		<Sheet open onOpenChange={(o) => !o && phase !== 'running' && onClose()}>
			<SheetContent className="flex w-full flex-col sm:max-w-[560px]">
				<SheetHeader>
					<SheetTitle className="pr-8">{a.title}</SheetTitle>
					<SheetDescription>
						Proposed by {a.by}, {a.when}
					</SheetDescription>
				</SheetHeader>
				<div className="flex-1 space-y-4 overflow-y-auto px-4 pb-4 text-[13px]">
					<div className="flex flex-wrap items-center gap-2">
						<Status tone={RISK_TONE[a.risk]}>Risk: {a.risk}</Status>
						<Who a={a} />
					</div>
					<Section title="Why">
						<p className="text-muted-foreground">{a.reason}</p>
					</Section>
					{a.diff && (
						<Section title="What changes">
							<div className="overflow-hidden rounded-md border">
								<SimpleTable
									rows={a.diff}
									cols={[
										{ h: 'Setting', cell: (d) => d[0] },
										{ h: 'Now', cell: (d) => <span className="font-mono text-rose-700 line-through dark:text-rose-400">{d[1]}</span> },
										{ h: 'After', cell: (d) => <span className="font-mono text-emerald-700 dark:text-emerald-400">{d[2]}</span> },
									]}
								/>
							</div>
						</Section>
					)}
					{a.steps && (
						<Section title="Exactly what will run">
							<ol className="space-y-1">
								{a.steps.map((s, i) => (
									<li key={s} className="flex gap-2">
										<span className="text-muted-foreground">{i + 1}.</span>
										<span className="font-mono text-[12px]">{s}</span>
									</li>
								))}
							</ol>
						</Section>
					)}
					<Section title="Effect">
						<p className="text-muted-foreground">{a.effect}</p>
					</Section>
					<Section title="How to undo">
						<p className="text-muted-foreground">{a.undo}</p>
					</Section>
					{a.secret && (
						<p className="flex items-center gap-2 rounded-md border bg-muted/50 p-2.5 text-[12px]">
							<LockIcon className="size-3.5 shrink-0" />
							{a.secret}
						</p>
					)}
					{phase !== 'review' && (
						<div className="rounded-md border p-3">
							<p className="mb-2 font-medium">{phase === 'done' ? 'Done' : 'Running'}</p>
							<StepRunner steps={RUN_STEPS[a.id] ?? [...(a.steps ?? []), 'Checking the result']} onDone={onDone} />
						</div>
					)}
				</div>
				<SheetFooter className="flex-row flex-wrap justify-end border-t">
					{phase === 'review' ? (
						<>
							<Button variant="ghost" onClick={() => ask(`Question about the proposal: ${a.title}`)}>
								<MessageCircleIcon data-icon="inline-start" />
								Ask about it
							</Button>
							<Button
								variant="outline"
								onClick={() => {
									decline(a)
									onClose()
								}}
							>
								Decline
							</Button>
							<Button variant={high ? 'destructive' : 'default'} onClick={() => (high ? setTyping(true) : setPhase('running'))}>
								Approve and run
							</Button>
						</>
					) : (
						<Button disabled={phase === 'running'} onClick={onClose}>
							Done
						</Button>
					)}
				</SheetFooter>
			</SheetContent>
			<Confirm
				open={typing}
				onOpenChange={setTyping}
				title="Approve a high-risk action?"
				desc={`${a.effect} ${a.undo}`}
				action="Approve and run"
				typed={target}
				onConfirm={() => setPhase('running')}
			/>
		</Sheet>
	)
}

/* ---------- Tabs ---------- */

function Approvals() {
	const { ws, go } = useApp()
	const decline = useDecline()
	if (!ws.approvals.length)
		return (
			<Panel>
				<EmptyState icon="ph-check-circle" title="Nothing is waiting for you" text="When the assistant or an MCP client wants to do something risky, it appears here first." />
			</Panel>
		)
	return (
		<div className="grid gap-4 lg:grid-cols-2">
			{ws.approvals.map((a) => (
				<Panel key={a.id} className="h-full" pad>
					<div className="flex h-full flex-col">
						<div className="flex flex-wrap items-center gap-2">
							<Status tone={RISK_TONE[a.risk]}>Risk: {a.risk}</Status>
							<span className="text-[12px] text-muted-foreground">
								{a.by}, {a.when}
							</span>
						</div>
						<p className="mt-2 font-semibold">{a.title}</p>
						<p className="mt-1 flex-1 text-[13px] text-muted-foreground">{a.reason}</p>
						<p className="mt-2 text-[13px]">
							<span className="font-medium">Effect:</span> {a.effect}
						</p>
						<div className="mt-3 flex gap-1.5">
							<Button size="sm" onClick={() => go(`#/assistant?approval=${a.id}`)}>
								Review
							</Button>
							<Button size="sm" variant="ghost" onClick={() => decline(a)}>
								Decline
							</Button>
						</div>
					</div>
				</Panel>
			))}
		</div>
	)
}

interface Conversation {
	title: string
	summary: string
	by: string
	tools: string[]
	actions: string
	when: string
}
const CONVERSATIONS: Record<string, Conversation[]> = {
	hp: [
		{ title: 'Why is booking-api slow?', summary: 'Found CPU throttling, proposed more resources', by: 'Kingsley', tools: ['get_metrics booking-api, last 6 h', 'get_logs booking-api, last 1 h (secrets hidden)', 'get_deployments booking-api', 'get_server edge-01'], actions: '1 proposal', when: 'Today 10:20' },
		{ title: 'Prepare SMS reminders release', summary: 'Checked migrations, requested migrate (pending)', by: 'Adaeze via Claude Code', tools: ['list_services', 'get_deployment d-1050', 'list_migrations booking-api', 'get_logs booking-api, deploy window', 'get_env_names booking-api (values hidden)', 'get_backups orders-db'], actions: '1 request', when: 'Today 10:30' },
		{ title: 'Automations keeps stopping', summary: 'Auto-heal restart, found memory leak in a workflow', by: 'Assistant (on its own)', tools: ['get_health automations', 'get_logs automations, last 30 min', 'get_metrics automations memory, last 24 h'], actions: '1 restart', when: 'Today 09:42' },
		{ title: 'Write a weekly bookings query', summary: 'SQL written and run read-only', by: 'Funmi', tools: ['describe_table orders-db.bookings'], actions: 'None', when: 'Monday' },
	],
}

function Conversations() {
	const { wsId, ask } = useApp()
	const rows = CONVERSATIONS[wsId] ?? []
	const [open, setOpen] = useState<Conversation | null>(null)
	return (
		<>
			<Panel title="Conversations" hint="Every conversation keeps its tool calls, so you can see exactly what the assistant looked at and did." pad={false}>
				{rows.length ? (
					<SimpleTable
						rows={rows}
						onRow={setOpen}
						cols={[
							{
								h: 'Conversation',
								cell: (c) => (
									<>
										<b>{c.title}</b>
										<div className="text-[12px] text-muted-foreground">{c.summary}</div>
									</>
								),
							},
							{ h: 'Started by', cell: (c) => c.by },
							{ h: 'Tools used', cell: (c) => `${c.tools.length} read${c.tools.length === 1 ? '' : 's'}` },
							{ h: 'Actions taken', cell: (c) => c.actions },
							{ h: 'When', cell: (c) => <span className="whitespace-nowrap">{c.when}</span> },
						]}
					/>
				) : (
					<EmptyState
						icon="ph-chats"
						title="No conversations yet"
						text="Ask the assistant about anything on screen. Each conversation is kept here with the tools it used."
						action={
							<Button size="sm" onClick={() => ask()}>
								Open assistant
							</Button>
						}
					/>
				)}
			</Panel>
			<Sheet open={!!open} onOpenChange={(o) => !o && setOpen(null)}>
				<SheetContent className="flex w-full flex-col sm:max-w-[480px]">
					{open && (
						<>
							<SheetHeader>
								<SheetTitle className="pr-8">{open.title}</SheetTitle>
								<SheetDescription>
									Started by {open.by}, {open.when}
								</SheetDescription>
							</SheetHeader>
							<div className="flex-1 space-y-4 overflow-y-auto px-4 text-[13px]">
								<Section title="Outcome">
									<p className="text-muted-foreground">{open.summary}.</p>
								</Section>
								<Section title={`Looked at ${open.tools.length} thing${open.tools.length === 1 ? '' : 's'} (read only)`}>
									<ul className="space-y-1 rounded-md border p-2.5 font-mono text-[12px]">
										{open.tools.map((t) => (
											<li key={t}>{t}</li>
										))}
									</ul>
								</Section>
								<Section title="Actions taken">
									<p className="text-muted-foreground">{open.actions}</p>
								</Section>
							</div>
							<SheetFooter className="border-t">
								<Button
									onClick={() => {
										setOpen(null)
										ask(open.title)
									}}
								>
									<SparklesIcon data-icon="inline-start" />
									Continue in the assistant
								</Button>
							</SheetFooter>
						</>
					)}
				</SheetContent>
			</Sheet>
		</>
	)
}

const RULES: [string, 'safe' | 'low' | 'medium' | 'high', 'auto' | 'ask' | 'never'][] = [
	['Restart a service that stopped answering', 'safe', 'auto'],
	['Retry a failed backup', 'safe', 'auto'],
	['Renew certificates, clean old logs', 'safe', 'auto'],
	['Prune expired backups (past retention)', 'safe', 'auto'],
	['Clear build cache and unused images', 'low', 'ask'],
	['Change resource limits or replicas', 'medium', 'ask'],
	['Deploy, roll back, run release commands', 'medium', 'ask'],
	['Run database migrations or write queries', 'high', 'ask'],
	['Restore a backup over a live service', 'high', 'ask'],
	['Delete anything, change domains, spend money', 'high', 'never'],
]

export function Autonomy() {
	const [m, setM] = useAutonomy()
	return (
		<>
			<div className="mb-4 grid gap-3 md:grid-cols-3" role="radiogroup" aria-label="What the assistant may do alone">
				{MODES.map(([k, l, d]) => (
					<button
						key={k}
						type="button"
						role="radio"
						aria-checked={m === k}
						onClick={() => {
							setM(k)
							toast('Saved. The assistant follows the new rules from now on.')
						}}
						className={cn('rounded-lg border bg-card p-4 text-left transition-colors', m === k ? 'border-foreground ring-1 ring-foreground' : 'hover:border-muted-foreground/50')}
					>
						<p className="text-[13px] font-semibold">{l}</p>
						<p className="mt-1 text-[12px] text-muted-foreground">{d}</p>
					</button>
				))}
			</div>
			<Panel title="Rules per action" pad={false}>
				<SimpleTable
					rows={RULES}
					cols={[
						{ h: 'Action', cell: (x) => x[0] },
						{ h: 'Risk', cell: (x) => <Status tone={RISK_TONE[x[1]]}>{x[1]}</Status> },
						{
							h: 'Assistant',
							cell: (x) => {
								const eff = x[2] === 'never' ? 'never' : m === 'ask' ? 'ask' : m === 'bold' && x[1] !== 'high' ? 'auto' : x[2]
								return eff === 'auto' ? <Status tone="ok">Does it, tells you</Status> : eff === 'ask' ? <Status tone="warn">Asks first</Status> : <Status tone="err">Never, only people</Status>
							},
						},
						{ h: 'MCP clients', cell: (x) => (x[2] === 'never' ? <Status tone="err">Never</Status> : x[1] === 'safe' ? <Status tone="ok">If key allows</Status> : <Status tone="warn">Asks first</Status>) },
					]}
				/>
			</Panel>
			<Hint className="mt-2">Secrets are never shown to the assistant or MCP clients: values are replaced with •••• before any AI sees them.</Hint>
		</>
	)
}

export function McpResult({ c }: { c: McpCall }) {
	return c.result.startsWith('Answered') ? <Status tone="ok">{c.result}</Status> : c.result.startsWith('Waiting') ? <Status tone="warn">{c.result}</Status> : <Status tone="err">{c.result}</Status>
}

function Mcp() {
	const { ws, go } = useApp()
	const clients = ws.tokens.filter((t) => t.scope.startsWith('MCP'))
	return (
		<div className="grid gap-5 xl:grid-cols-3">
			<div className="min-w-0 xl:col-span-2">
				<Panel title="Recent MCP calls" pad={false}>
					{ws.mcpCalls.length ? (
						<SimpleTable
							rows={ws.mcpCalls}
							cols={[
								{ h: 'Time', cell: (c) => <span className="font-mono text-[12px]">{c.t}</span> },
								{
									h: 'Client',
									cell: (c) => (
										<>
											{c.client}
											<div className="text-[12px] text-muted-foreground">{c.user}</div>
										</>
									),
								},
								{ h: 'Tool', cell: (c) => <span className="font-mono text-[12px]">{c.tool}</span> },
								{ h: 'Target', cell: (c) => c.target },
								{ h: 'Result', cell: (c) => <McpResult c={c} /> },
							]}
						/>
					) : (
						<EmptyState icon="ph-plugs-connected" title="No MCP calls yet" text="When Claude Code, Cursor or another MCP client works with this workspace, every call shows here." />
					)}
				</Panel>
			</div>
			<Panel title="Connected clients" pad={false}>
				<SimpleTable
					rows={clients}
					empty="No MCP clients connected."
					cols={[
						{
							h: 'Key',
							cell: (t) => (
								<>
									<b>{t.name}</b>
									<div className="text-[12px] text-muted-foreground">{t.scope}</div>
								</>
							),
						},
						{ h: 'Last used', cell: (t) => t.last },
					]}
				/>
				<div className="border-t p-3">
					<Button size="sm" variant="outline" onClick={() => go('#/settings?tab=integrations&s=mcp')}>
						Connect a client
					</Button>
				</div>
			</Panel>
		</div>
	)
}

export function AssistantPage() {
	const { ws, route, go, ask } = useApp()
	const tab = ['approvals', 'conversations', 'autonomy', 'mcp'].includes(route.q.tab) ? route.q.tab : 'approvals'
	const close = useCallback(() => go(`#/assistant${tab === 'approvals' ? '' : `?tab=${tab}`}`), [go, tab])
	const n = ws.approvals.length
	return (
		<>
			<PageHeader
				title="Approvals & AI"
				desc="The assistant watches your services, explains problems and proposes fixes. Anything risky, from the assistant or from MCP tools like Claude Code, waits here for a person."
				status={
					n
						? { tone: ws.approvals.some((a) => a.risk === 'high') ? 'err' : 'warn', word: `${n} waiting`, sentence: `${n} proposed action${n === 1 ? ' waits' : 's wait'} for your approval. Nothing runs until a person says yes.` }
						: { tone: 'ok', word: 'Nothing waiting', sentence: 'No actions are waiting for approval.' }
				}
				actions={
					<Button size="sm" onClick={() => ask()}>
						<SparklesIcon data-icon="inline-start" />
						Open assistant
					</Button>
				}
			/>
			<RouteTabs
				value={tab}
				href={(k) => `#/assistant?tab=${k}`}
				items={[
					['approvals', 'Waiting for approval', 'ph-hand', n],
					['conversations', 'Conversations', 'ph-chats'],
					['autonomy', 'What it may do alone', 'ph-sliders'],
					['mcp', 'MCP clients', 'ph-plugs-connected'],
				]}
			/>
			{tab === 'approvals' && <Approvals />}
			{tab === 'conversations' && <Conversations />}
			{tab === 'autonomy' && <Autonomy />}
			{tab === 'mcp' && <Mcp />}
			{tab === 'mcp' && ws.tokens.some((t) => t.scope.startsWith('MCP')) && (
				<Hint className="mt-2">
					Each client uses its own key, so you can see who did what and revoke one without touching the others. Keys live in <A to="#/settings?tab=tokens">Settings, API tokens</A>.
				</Hint>
			)}
			{route.q.approval && <ApprovalSheet key={route.q.approval} id={route.q.approval} onClose={close} />}
		</>
	)
}
