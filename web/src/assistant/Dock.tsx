// The assistant dock (redesign/v3/assistant-2.html, approved 2026-11-20):
// beside the page on wide screens, over it from the right on narrower
// ones, and the whole screen on a phone. It says what it is
// about, shows the conversation with a receipt for every tool call, and
// streams the answer; Stop ends it and keeps what came. The states (not set
// up, off, paused at the cap, the provider refused, stopped, one at a time)
// say what happened and what to do. Footer: what it never sends, and this
// month's spending for owners and admins.
import { useQuery } from '@tanstack/react-query'
import { useRouterState } from '@tanstack/react-router'
import { HistoryIcon, PlusIcon, SparklesIcon, XIcon } from 'lucide-react'
import { type FormEvent, useEffect, useRef, useState } from 'react'
import { projectsQuery, serviceQuery } from '@/api/apps'
import {
	type AssistantSettings,
	assistantSettingsQuery,
	conversationsQuery,
	dollars,
	MODEL_NAMES,
	type Receipt,
} from '@/api/assistant'
import { Button } from '@/components/ui/button'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { cn } from '@/lib/utils'
import { serverQuery } from '@/routes/servers/queries'
import { HrefLink } from '@/shell/thing-nav'
import { thingAt } from '@/shell/things'
import { partIdIn } from '@/v6/apps/PartChoice'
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
	const isService = (thing?.kind === 'service' || thing?.kind === 'database') && !!thing.id
	const svc = useQuery({ ...serviceQuery(ws, thing?.id ?? ''), enabled: isService })
	const srv = useQuery({
		...serverQuery(ws, thing?.id ?? ''),
		enabled: thing?.kind === 'server' && !!thing.id,
	})
	if (isService && svc.data)
		return { label: svc.data.name, context: { kind: 'dock', serviceId: svc.data.id } }
	if (thing?.kind === 'server' && srv.data)
		return { label: srv.data.name, context: { kind: 'dock', serverId: srv.data.id } }
	return null
}

/** The first of next month, as "1 December". */
function nextMonth(now = new Date()): string {
	const d = new Date(Date.UTC(now.getUTCFullYear(), now.getUTCMonth() + 1, 1))
	return d.toLocaleDateString('en-GB', { day: 'numeric', month: 'long', timeZone: 'UTC' })
}

function receiptLine(r: Receipt): string {
	const what = r.targetKind ? ` (${r.targetKind})` : ''
	return `${r.tool}${what}: ${r.result || 'looking'}`
}

function Receipts({ list, running }: { list: Receipt[]; running: boolean }) {
	const n = list.length
	return (
		<details open className="rounded-lg border px-2.5 py-2 text-[12.5px]">
			<summary className="cursor-pointer font-semibold">
				{running
					? `Looking at ${n} thing${n === 1 ? '' : 's'}, read only`
					: `Looked at ${n} thing${n === 1 ? '' : 's'}, read only`}
			</summary>
			<ul className="mt-1.5 list-disc pl-[18px] text-ink-2">
				{list.map((r, i) => (
					// biome-ignore lint/suspicious/noArrayIndexKey: receipts only grow, in order
					<li key={i} className="font-mono text-[11.5px]">
						{receiptLine(r)}
					</li>
				))}
			</ul>
		</details>
	)
}

function Answer({ item }: { item: Extract<Item, { kind: 'answer' }> }) {
	return (
		<div className="grid gap-1.5">
			{item.text && <div className="whitespace-pre-wrap">{item.text}</div>}
			{item.stopped && (
				<p className="text-[12.5px] text-ink-3">You stopped this answer. What came before is kept.</p>
			)}
			{item.error && <p className="text-[12.5px] font-medium text-err-ink">{item.error}</p>}
		</div>
	)
}

function ItemView({ it, running }: { it: Item; running: boolean }) {
	if (it.kind === 'me')
		return (
			<div className="max-w-[85%] justify-self-end rounded-lg bg-brand-soft px-3 py-2 whitespace-pre-wrap">
				{it.text}
			</div>
		)
	if (it.kind === 'receipts') return <Receipts list={it.list} running={running} />
	return <Answer item={it} />
}

function Card({ children }: { children: React.ReactNode }) {
	return <div className="grid gap-2 rounded-lg border px-3.5 py-3 text-[13px]">{children}</div>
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
					<HrefLink
						href={`/${ws}/settings/assistant`}
						className="inline-flex h-8 items-center rounded-lg bg-primary px-3 text-[13px] font-medium text-primary-foreground"
					>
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
			<PopoverContent align="end" className="w-[300px] p-0">
				<div className="border-b px-3.5 py-2 text-[13px] font-semibold">Recent conversations</div>
				{list.data?.length === 0 && (
					<p className="px-3.5 py-3 text-[13px] text-ink-3">None yet. They are kept for 90 days.</p>
				)}
				<ul className="max-h-[320px] divide-y overflow-y-auto">
					{list.data?.map((c) => (
						<li key={c.id}>
							<button
								type="button"
								className="w-full truncate px-3.5 py-2 text-left text-[13px] hover:bg-sunken"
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

/** The dock, for workspace ws. */
export function Dock({ ws }: { ws: string }) {
	const a = useAssistant()
	const page = usePageSubject(ws)
	const subject = a.subject ?? page
	const settings = useQuery(assistantSettingsQuery(ws))
	const [question, setQuestion] = useState('')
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
	return (
		<aside
			aria-label="Assistant"
			className="fixed inset-0 z-40 flex flex-col bg-surface sm:top-[52px] sm:left-auto sm:w-[400px] sm:border-l sm:shadow-pop xl:sticky xl:inset-auto xl:top-[52px] xl:z-auto xl:h-[calc(100svh-52px)] xl:shrink-0 xl:shadow-none"
		>
			<div className="flex items-center gap-2 border-b px-3.5 py-2.5">
				<SparklesIcon className="size-4" />
				<b className="text-[14px]">Assistant</b>
				{subject && (
					<span className="truncate rounded-full bg-brand-soft px-2 py-0.5 text-[12px]" title={subject.label}>
						About {subject.label}
					</span>
				)}
				<span className="flex-1" />
				<Recent ws={ws} />
				<Button
					variant="ghost"
					size="icon-sm"
					aria-label="New conversation"
					title="New conversation"
					onClick={a.newConversation}
				>
					<PlusIcon />
				</Button>
				<Button
					variant="ghost"
					size="icon-sm"
					aria-label="Close the assistant"
					title="Close"
					onClick={() => a.setOpen(false)}
				>
					<XIcon />
				</Button>
			</div>
			<div ref={body} className="grid flex-1 content-start gap-3 overflow-y-auto px-3.5 py-3 text-[13.5px]">
				{notReady}
				{ready && a.items.length === 0 && !a.refusal && (
					<p className="text-ink-3">
						Ask why something happened, what changed, or what a chart means. It looks with your access and
						changes nothing.
					</p>
				)}
				{a.items.map((it, i) => (
					// biome-ignore lint/suspicious/noArrayIndexKey: the conversation only grows, in order
					<ItemView key={i} it={it} running={a.running && it === last} />
				))}
				{a.running && last?.kind !== 'answer' && <p className="text-ink-3">Looking…</p>}
				{a.refusal && <RefusalCard r={a.refusal} settings={s} />}
			</div>
			<form onSubmit={submit} className="grid gap-1.5 border-t px-3.5 py-2.5">
				<div className="flex gap-2">
					<input
						aria-label="Your question"
						className="h-8 min-w-0 flex-1 rounded-lg border bg-surface px-2.5 text-[13.5px] outline-none focus-visible:border-ring"
						placeholder={
							subject
								? `Ask about ${subject.label}, or anything you can see`
								: 'Ask about anything you can see'
						}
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
				<span className="text-[11.5px] text-ink-3">
					Looks only. Secret values are never sent; log text is cleaned of known secrets, which cannot catch
					everything. Answers can be wrong.
				</span>
				{s?.canChange && s.keySet && (
					<span className={cn('text-[11.5px] text-ink-3')}>
						{MODEL_NAMES[s.model] ?? s.model} · this month {s.allKnown ? '' : 'at least '}
						{dollars(s.spentMicros)} of {dollars(s.capCents * 10_000)}
					</span>
				)}
			</form>
		</aside>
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
