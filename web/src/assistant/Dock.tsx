// The assistant dock (redesign/v10-refresh drawers.js drawAI, drawers.css):
// beside the page on wide screens, over it from the right on narrower
// ones, and the whole screen on a phone. It says what it is
// about, shows the conversation with a receipt for every tool call, and
// streams the answer; Stop ends it and keeps what came. The states (not set
// up, off, paused at the cap, the provider refused, stopped, one at a time)
// say what happened and what to do. Footer: what it never sends, and this
// month's spending for owners and admins.
import { useQuery } from '@tanstack/react-query'
import { useRouterState } from '@tanstack/react-router'
import { HistoryIcon, SparklesIcon } from 'lucide-react'
import { type FormEvent, useEffect, useRef, useState } from 'react'
import { aiRequestsQuery } from '@/api/ai'
import { copyNamed, projectsQuery, serviceQuery } from '@/api/apps'
import {
	type AssistantSettings,
	assistantSettingsQuery,
	conversationsQuery,
	dollars,
	MODEL_NAMES,
	type Receipt,
} from '@/api/assistant'
import { lookedAt } from '@/api/mcp'
import { Glyph } from '@/components/glyph'
import { Markdown } from '@/components/markdown'
import { Amount } from '@/components/panel'
import { PanelHeading } from '@/components/side-panel'
import { Button, buttonVariants } from '@/components/ui/button'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { cn } from '@/lib/utils'
import { RequestCard } from '@/routes/ai/request'
import { partIdIn } from '@/routes/apps/PartChoice'
import { serversQuery } from '@/routes/servers/queries'
import { pageLabel } from '@/shell/nav'
import { HrefLink } from '@/shell/thing-nav'
import { thingAt } from '@/shell/things'
import { useWorkspace } from '@/workspace'
import { type Item, type Refusal, type Subject, useAssistant, useOptionalAssistant } from './useAssistant'

/** What the page on screen is about, when it is a service or a server. */
function usePageSubject(ws: string): Subject | null {
	const path = useRouterState({ select: (s) => s.location.pathname })
	// An app's tab with a part chosen (?part=) is about that part, as its own page was.
	const loc = useRouterState({ select: (s) => s.location })
	const projects = useQuery({ ...projectsQuery(ws), enabled: !!ws })
	const onTab = loc.pathname.match(/\/apps\/([^/]+)\/[^/]+$/)
	const search = loc.search as { part?: string; env?: string }
	const part =
		onTab && search.part
			? partIdIn(projects.data, decodeURIComponent(onTab[1]), search.env, search.part)
			: undefined
	const thing = part ? { kind: 'service', id: part } : thingAt(path)
	const isService = thing?.kind === 'service' && !!thing.id
	const svc = useQuery({ ...serviceQuery(ws, thing?.id ?? ''), enabled: isService })
	// A server's address holds its name, so it is found in the list, as its own page does (#2220).
	const servers = useQuery({
		...serversQuery(ws),
		enabled: !!ws && thing?.kind === 'server' && !!thing.id,
	})
	const asked = thing?.kind === 'server' && thing.id ? decodeURIComponent(thing.id) : undefined
	const srv = asked ? servers.data?.find((x) => x.name === asked || x.id === asked) : undefined
	// An app's own pages (Overview, Deployments, ...) are about the app and its environment.
	const app =
		thing?.kind === 'project' && thing.id
			? projects.data?.find((x) => x.slug === thing.id || x.id === thing.id)
			: undefined
	if (app && !isService) {
		const env = copyNamed(app, search.env)
		return {
			label: env ? `${app.name} (${env.name})` : app.name,
			app: true,
			context: { kind: 'dock', projectId: app.id, environmentId: env?.id },
		}
	}
	if (isService && svc.data)
		return { label: svc.data.name, context: { kind: 'dock', serviceId: svc.data.id } }
	if (srv) return { label: srv.name, context: { kind: 'dock', serverId: srv.id } }
	return null
}

/** The first of next month, as "1 December". */
function nextMonth(now = new Date()): string {
	const d = new Date(Date.UTC(now.getUTCFullYear(), now.getUTCMonth() + 1, 1))
	return d.toLocaleDateString('en-GB', { day: 'numeric', month: 'long', timeZone: 'UTC' })
}

/** A look in words ("Booking-api's logs: answered"), never the tool's own name (#402). */
function receiptLine(r: Receipt): string {
	if (r.requestId) return 'Asked for a change: nothing changes until you approve it'
	return `${lookedAt({ tool: r.tool, target: r.target ?? '' })}: ${r.result || 'looking'}`
}

function Receipts({ list, running }: { list: Receipt[]; running: boolean }) {
	const n = list.length
	return (
		<details open className="text-note text-ink-2">
			<summary className="cursor-pointer font-semibold">
				{running
					? `Looking at ${n} thing${n === 1 ? '' : 's'}, read only`
					: `Looked at ${n} thing${n === 1 ? '' : 's'}, read only`}
			</summary>
			<ul className="mt-1.5 list-disc pl-4.5 text-ink-2">
				{list.map((r, i) => (
					// biome-ignore lint/suspicious/noArrayIndexKey: receipts only grow, in order
					<li key={i}>{receiptLine(r)}</li>
				))}
			</ul>
		</details>
	)
}

function Answer({ item }: { item: Extract<Item, { kind: 'answer' }> }) {
	return (
		<div className="grid gap-1.5 rounded-2xl rounded-bl-sm border border-line bg-surface p-3.75 leading-edit">
			{item.text && <Markdown text={item.text} />}
			{item.stopped && (
				<p className="text-note text-ink-3">You stopped this answer. What came before is kept.</p>
			)}
			{item.error && <p className="text-note font-medium text-err-ink">{item.error}</p>}
		</div>
	)
}

/** The change the assistant asked for, under its look at it: the same card as on the AI page. */
function AskedCard({ ws, id }: { ws: string; id: string }) {
	const q = useQuery(aiRequestsQuery(ws))
	const r = q.data?.find((x) => x.id === id)
	if (r) return <RequestCard ws={ws} r={r} narrow />
	if (q.isPending) return null
	// Decided more than a day ago: What it did has it.
	return (
		<HrefLink href={`/${ws}/ai/did`} className="text-note text-brand hover:underline">
			It asked for a change. See how it ended.
		</HrefLink>
	)
}

function ItemView({ it, running, ws }: { it: Item; running: boolean; ws: string }) {
	if (it.kind === 'me')
		return (
			<div className="max-w-11/12 justify-self-end rounded-2xl rounded-br-sm bg-brand px-3 py-2 whitespace-pre-wrap text-brand-ink">
				{it.text}
			</div>
		)
	if (it.kind === 'receipts')
		return (
			<>
				<Receipts list={it.list} running={running} />
				{it.list.map((r) => r.requestId && <AskedCard key={r.requestId} ws={ws} id={r.requestId} />)}
			</>
		)
	return <Answer item={it} />
}

function Card({ children }: { children: React.ReactNode }) {
	return (
		<div className="grid gap-2 rounded-13 border border-line bg-surface p-3.75 text-ui shadow-panel">
			{children}
		</div>
	)
}

/** A refusal before an answer started, as the drawing's state cards say it. */
function RefusalCard({ r, settings }: { r: Refusal; settings?: AssistantSettings }) {
	if (r.code === 'assistant_paused' && settings)
		return (
			<Card>
				<span>
					<span className="font-medium text-warn-ink">Paused.</span> This month's{' '}
					{dollars(settings.capCents * 10_000)} is used. It starts again on {nextMonth()}, or when an admin
					raises the cap.
				</span>
			</Card>
		)
	return (
		<Card>
			<span>{r.message}</span>
		</Card>
	)
}

/** Why nobody can ask yet, or "" when the assistant is ready. */
function NotReady({ ws, settings }: { ws: string; settings: AssistantSettings }) {
	if (!settings.keySet)
		return settings.canChange ? (
			<Card>
				<span>Choose your AI provider and paste a key to start. Nothing is sent anywhere until you do.</span>
				<div>
					<HrefLink href={`/${ws}/settings/assistant`} className={cn(buttonVariants(), 'w-fit')}>
						Set up the assistant
					</HrefLink>
				</div>
			</Card>
		) : (
			<Card>
				<span>The assistant is not set up in this workspace. Ask an owner or admin to set it up.</span>
			</Card>
		)
	if (!settings.installationOn)
		return (
			<Card>
				<span>The assistant is turned off for this installation. An instance admin can turn it on.</span>
			</Card>
		)
	if (!settings.on)
		return (
			<Card>
				<span>
					The assistant is turned off in this workspace.{' '}
					{settings.canChange
						? 'Turn it on in Settings, AI assistant.'
						: 'Ask an owner or admin to turn it on.'}
				</span>
			</Card>
		)
	return null
}

function Recent({ ws }: { ws: string }) {
	const a = useAssistant()
	const [open, setOpen] = useState(false)
	const list = useQuery({ ...conversationsQuery(ws), enabled: open })
	return (
		<Popover open={open} onOpenChange={setOpen}>
			<PopoverTrigger
				render={
					<Button
						variant="ghost"
						size="icon-sm"
						aria-label="Recent conversations"
						title="Recent conversations"
					/>
				}
			>
				<HistoryIcon />
			</PopoverTrigger>
			<PopoverContent align="end" className="w-75 p-0">
				<div className="border-b px-3.5 py-2 text-ui font-semibold">Recent conversations</div>
				{list.data?.length === 0 && (
					<p className="px-3.5 py-3 text-ui text-ink-3">None yet. They are kept for 90 days.</p>
				)}
				<ul className="max-h-80 divide-y overflow-y-auto">
					{list.data?.map((c) => (
						<li key={c.id}>
							<button
								type="button"
								className="w-full truncate px-3.5 py-2 text-left text-ui hover:bg-sunken"
								onClick={() => {
									setOpen(false)
									void a.reopen(c.id)
								}}
							>
								{c.title || 'A conversation'}
							</button>
						</li>
					))}
				</ul>
			</PopoverContent>
		</Popover>
	)
}

/** The first questions offered above the box: about the page on screen, or the workspace. */
function chipsFor(subject: Subject | null): string[] {
	if (subject?.chips) return subject.chips
	if (subject?.app) return [`How is ${subject.label} doing?`, 'What changed lately?', 'Is anything wrong?']
	if (subject) return [`How is ${subject.label} doing?`, `What changed on ${subject.label} lately?`]
	return ['What needs me today?', 'Which server should my next app go on?', 'What is the Stackstead way?']
}

/** What AIs ask for and wait: the assistant's own and those of other clients. */
function WaitingList({ ws }: { ws: string }) {
	const q = useQuery(aiRequestsQuery(ws))
	const open = (q.data ?? []).filter((r) => r.state === 'waiting' || r.state === 'running')
	return (
		<div className="grid gap-3">
			<p className="text-ink-2">Nothing happens until you approve it.</p>
			{q.isError ? (
				<Card>
					<p>The requests could not be read. {q.error.message}</p>
				</Card>
			) : (
				open.length === 0 && (
					<Card>
						<p className="text-ink-3">{q.isPending ? 'Looking…' : 'Nothing is waiting for you.'}</p>
					</Card>
				)
			)}
			{open.map((r) => (
				<RequestCard key={r.id} ws={ws} r={r} narrow />
			))}
			<HrefLink href={`/${ws}/ai`} className="text-note text-brand hover:underline">
				Open the AI page
			</HrefLink>
		</div>
	)
}

/** The dock, for workspace ws. It is the full height of the screen beside the page (v6 .aipanel). */
export function Dock({ ws }: { ws: string }) {
	const a = useAssistant()
	const page = usePageSubject(ws)
	const path = useRouterState({ select: (r) => r.location.pathname })
	const subject = a.subject ?? page
	const settings = useQuery(assistantSettingsQuery(ws))
	const [question, setQuestion] = useState('')
	const [tab, setTab] = useState<'ask' | 'waiting'>('ask')
	const requests = useQuery({ ...aiRequestsQuery(ws), enabled: !!ws && a.open })
	const waiting = (requests.data ?? []).filter((r) => r.state === 'waiting').length
	const body = useRef<HTMLDivElement>(null)
	// Follow the answer as it grows.
	// biome-ignore lint/correctness/useExhaustiveDependencies: scroll when the conversation changes
	useEffect(() => {
		body.current?.scrollTo?.({ top: body.current.scrollHeight })
	}, [a.items])
	if (!a.open) return null
	const s = settings.data
	const notReady = s ? <NotReady ws={ws} settings={s} /> : null
	const ready = !!s && s.keySet && s.on && s.installationOn
	const submit = (e: FormEvent) => {
		e.preventDefault()
		if (a.running || !question.trim()) return
		void a.ask(question, subject)
		setQuestion('')
	}
	const last = a.items[a.items.length - 1]
	const tabs: ['ask' | 'waiting', string][] = [
		['ask', 'Conversation'],
		['waiting', 'Waiting for you'],
	]
	const where = subject?.app
		? subject.label
		: [pageLabel(path), subject?.label].filter(Boolean).join(' / ') || 'This workspace'
	const chips = (
		<div className="grid gap-2.5">
			{chipsFor(subject).map((c) => (
				<button
					key={c}
					type="button"
					disabled={!ready || a.running}
					onClick={() => void a.ask(c, subject)}
					className="flex items-start gap-2.5 rounded-13 border border-line bg-surface p-3.75 text-left text-ui leading-normal font-back shadow-panel hover:border-brand hover:bg-brand-soft hover:text-brand disabled:opacity-50"
				>
					<Glyph name="arrow" size="sm" className="mt-0.5 shrink-0 text-brand" />
					{c}
				</button>
			))}
		</div>
	)
	return (
		<>
			{/* Below 1280 px it lies over the page: pressing beside it closes it. */}
			<button
				type="button"
				aria-label="Close the assistant, beside it"
				tabIndex={-1}
				onClick={() => a.setOpen(false)}
				className="fixed inset-0 z-39 bg-slide-veil max-sm:hidden xl:hidden"
			/>
			<aside
				aria-label="Assistant"
				className="fixed inset-0 z-40 flex flex-col border-line bg-surface wrap-anywhere tracking-body sm:left-auto sm:w-105 sm:border-l sm:shadow-pop xl:static xl:z-auto xl:shrink-0 xl:shadow-none"
			>
				<PanelHeading
					icon="sparkle"
					context={where}
					title={<h2>Ask Stackstead</h2>}
					close={
						<>
							{tab === 'ask' && (
								<>
									<Recent ws={ws} />
									<Button
										variant="ghost"
										size="icon-sm"
										aria-label="New conversation"
										title="New conversation"
										onClick={a.newConversation}
									>
										<Glyph name="plus" size="sm" />
									</Button>
								</>
							)}
							<Button
								variant="outline"
								size="icon"
								aria-label="Close the assistant"
								title="Close"
								onClick={() => a.setOpen(false)}
							>
								<Glyph name="x" size="sm" />
							</Button>
						</>
					}
				/>
				<div
					role="tablist"
					aria-label="Assistant views"
					className="flex flex-none gap-5.5 border-b border-line px-slide"
				>
					{tabs.map(([v, label]) => (
						<button
							key={v}
							type="button"
							role="tab"
							aria-selected={tab === v}
							onClick={() => setTab(v)}
							className="flex items-center gap-1.75 border-b-2 border-transparent py-3.25 text-ui font-person text-ink-2 aria-selected:border-brand aria-selected:text-brand"
						>
							{label}
							{v === 'waiting' && <Amount>{waiting}</Amount>}
						</button>
					))}
				</div>
				{tab === 'waiting' ? (
					<div className="scroll-thin grid flex-1 content-start gap-4 overflow-y-auto bg-bg p-slide text-ui">
						<WaitingList ws={ws} />
					</div>
				) : (
					<>
						<div
							ref={body}
							className="scroll-thin grid flex-1 content-start gap-4 overflow-y-auto overscroll-contain bg-bg p-slide text-ui"
						>
							{notReady}
							{ready && a.items.length === 0 && !a.refusal && (
								<div>
									<h3 className="mt-1.25 mb-2 text-h2 font-panel tracking-panel">
										What would you like to check?
									</h3>
									<p className="mb-4.75 leading-edit text-ink-2">
										Ask why something happened, what changed, or what a chart means. It looks with your access
										and changes nothing itself; it may suggest one change, and only your Apply makes it.
									</p>
									{chips}
								</div>
							)}
							{a.items.map((it, i) => (
								<ItemView
									// biome-ignore lint/suspicious/noArrayIndexKey: the conversation only grows, in order
									key={i}
									it={it}
									running={a.running && it === last}
									ws={ws}
								/>
							))}
							{a.running && last?.kind !== 'answer' && <p className="text-ink-3">Looking…</p>}
							{a.refusal && <RefusalCard r={a.refusal} settings={s} />}
						</div>
						<form onSubmit={submit} className="grid gap-2.5 border-t border-line px-slide py-3.75">
							{a.items.length > 0 && !a.running && (
								<details>
									<summary className="cursor-pointer text-more text-ink-2">Suggested questions</summary>
									<div className="mt-3 max-h-60 overflow-y-auto">{chips}</div>
								</details>
							)}
							<div className="flex items-center gap-2 rounded-12 border border-line-strong py-1.75 pr-1.75 pl-3.5 transition-edge focus-within:border-brand focus-within:shadow-focus">
								<input
									aria-label="Your question"
									className="min-w-0 flex-1 bg-transparent text-sm outline-none placeholder:text-ink-3"
									placeholder="Ask about your apps and servers"
									value={question}
									disabled={!ready}
									onChange={(e) => setQuestion(e.target.value)}
								/>
								{a.running ? (
									<Button type="button" variant="outline" size="sm" className="h-8" onClick={a.stop}>
										Stop
									</Button>
								) : (
									<Button type="submit" size="sm" className="h-8" disabled={!ready || !question.trim()}>
										Ask
									</Button>
								)}
							</div>
							<span className="text-tag text-ink-3">
								Looks only. Secret values are never sent; log text is cleaned of known secrets, which cannot
								catch everything. Answers can be wrong.
							</span>
							{s?.canChange && s.keySet && (
								<span className={'text-tag text-ink-3'}>
									{MODEL_NAMES[s.model] ?? s.model} · this month {s.allKnown ? '' : 'at least '}
									{dollars(s.spentMicros)} of {dollars(s.capCents * 10_000)}
								</span>
							)}
						</form>
					</>
				)}
			</aside>
		</>
	)
}

/** A shortcut: Explain, Investigate with AI or Debug with AI. */
export function AskButton({
	label,
	question,
	subject,
	className,
}: {
	label: string
	question: string
	subject: Subject
	className?: string
}) {
	const a = useOptionalAssistant()
	const ws = useWorkspace()?.id ?? ''
	const settings = useQuery({ ...assistantSettingsQuery(ws), enabled: !!a && !!ws })
	const s = settings.data
	// Shown only once the assistant can answer; the top bar's button is
	// how people find it before that.
	if (!a || !s?.keySet || !s.on || !s.installationOn) return null
	return (
		<Button
			type="button"
			variant="outline"
			size="sm"
			className={className}
			onClick={() => a.shortcut(subject, question)}
		>
			<SparklesIcon />
			{label}
		</Button>
	)
}
