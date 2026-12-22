// An app's Stackstead way tab, v6 (redesign/v6 apps.js tabWay;
// docs/superpowers/specs/2026-11-22-app-standard-design.md, section 6): how far
// the app is along, its To do (what only the app can change, ticked off as it
// is reshaped), the exceptions it keeps, and beside them what every app does
// itself. Stackstead never changes the app's code. Adding a To do by hand is
// shown greyed as Coming soon: there is no action for it yet.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ArrowLeftIcon, FlagIcon, SparklesIcon } from 'lucide-react'
import { type FormEvent, useState } from 'react'
import { projectNotesQuery } from '@/api/apps'
import { api } from '@/api/client'
import { useOptionalAssistant } from '@/assistant/useAssistant'
import { FormError } from '@/auth/layout'
import { Go } from '@/components/link'
import { Section } from '@/components/section'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { cn } from '@/lib/utils'
import { MailOffers } from '@/routes/apps/MailOffers'

/** What every app does itself, in the drawing's words. */
const BY_ITSELF =
	'Listens on PORT. Answers /healthz quickly. Logs to its output. Stops cleanly on SIGTERM. Reads settings from variables. Keeps state only in its volumes. One process per part. Database changes as the release command. Sets its own cache headers.'

function Ring({ done, of }: { done: number; of: number }) {
	const r = 15
	const c = 2 * Math.PI * r
	return (
		<svg viewBox="0 0 36 36" className="size-11 shrink-0 -rotate-90" aria-hidden="true">
			<circle cx="18" cy="18" r={r} fill="none" strokeWidth="4" className="stroke-line" />
			<circle
				cx="18"
				cy="18"
				r={r}
				fill="none"
				strokeWidth="4"
				strokeLinecap="round"
				className="stroke-ok"
				strokeDasharray={`${of ? (done / of) * c : 0} ${c}`}
			/>
		</svg>
	)
}

/** The page the Overview card opens: what the Stackstead way is for, with a way back to Overview. */
export function ProjectStandard({
	ws,
	projectId,
	appName,
	canTick,
	hasDatabase = false,
	variablesHref,
	overviewHref,
	hasCache = false,
}: {
	ws: string
	projectId: string
	appName: string
	canTick: boolean
	/** Whether a part of the app is a database Stackstead runs. */
	hasDatabase?: boolean
	/** The app's Variables tab, for All its variables. */
	variablesHref?: string
	/** The app's Overview, the way back from this page. */
	overviewHref?: string
	/** Whether a part of the app is Redis (or Valkey), so it gets REDIS_URL. */
	hasCache?: boolean
}) {
	const qc = useQueryClient()
	const assistant = useOptionalAssistant()
	const notes = projectNotesQuery(ws, projectId)
	const q = useQuery(notes)
	const tick = useMutation({
		mutationFn: ({ id, done }: { id: string; done: boolean }) =>
			api(`/api/v1/workspaces/${ws}/notes/${id}`, { method: 'PUT', body: { done } }),
		onSuccess: () => qc.invalidateQueries({ queryKey: notes.queryKey }),
	})
	// #738: a To do or an exception added after the app was, and an exception moved to the Stackstead way.
	const [newTodo, setNewTodo] = useState('')
	const [newException, setNewException] = useState('')
	const add = useMutation({
		mutationFn: ({ kind, text }: { kind: 'todo' | 'exception'; text: string }) =>
			api(`/api/v1/workspaces/${ws}/projects/${projectId}/notes`, { method: 'POST', body: { kind, text } }),
		onSuccess: (_, v) => {
			if (v.kind === 'todo') setNewTodo('')
			else setNewException('')
			return qc.invalidateQueries({ queryKey: notes.queryKey })
		},
	})
	const move = useMutation({
		mutationFn: (id: string) => api(`/api/v1/workspaces/${ws}/notes/${id}/move`, { method: 'POST' }),
		onSuccess: () => qc.invalidateQueries({ queryKey: notes.queryKey }),
	})
	const adding = (kind: 'todo' | 'exception', text: string) => (e: FormEvent) => {
		e.preventDefault()
		if (text.trim() && !add.isPending) add.mutate({ kind, text })
	}
	if (q.isPending) return <p className="text-ink-2">Looking at the Stackstead way…</p>
	if (q.isError) return <p className="text-ink-2">It could not be read. {q.error.message}</p>
	const todo = q.data.filter((n) => n.kind === 'todo')
	const exceptions = q.data.filter((n) => n.kind === 'exception')
	const done = todo.filter((n) => n.doneAt).length
	const jobs: [string, string][] = [
		['Address, HTTPS, routing', "Stackstead's proxy, certificates by themselves"],
		['Compression, security headers', 'The proxy: zstd and gzip; headers unless the app sends its own'],
		['Upload size', 'Set for every address, on its Addresses'],
		['Health', 'Checked before going live and every minute after'],
		['Copies, deploys, rollback', 'One switch at a time; any of the last 5 versions'],
		['Scheduled jobs', 'Scheduled parts, alerted when one fails or is missed'],
		[
			'Databases and backups',
			hasDatabase ? 'Run by Stackstead, with backups on the Backups page' : 'No database',
		],
		['Logs and usage', 'Kept 14 days, with alerts'],
	]
	const gets = [
		'PORT',
		'PUBLIC_URL',
		'STACKSTEAD_APP',
		'STACKSTEAD_PART',
		'STACKSTEAD_ENVIRONMENT',
		'STACKSTEAD_PANEL_URL',
	].concat(hasDatabase ? ['DATABASE_URL'] : [], hasCache ? ['REDIS_URL'] : [])
	const ask = (q: string) => {
		if (!assistant) return
		assistant.setOpen(true)
		void assistant.ask(q)
	}
	return (
		<div className="grid gap-10">
			<header className="grid gap-2">
				{overviewHref && (
					<Go
						href={overviewHref}
						className="inline-flex w-fit items-center gap-1.5 text-note font-medium text-brand hover:underline hover:underline-offset-3"
					>
						<ArrowLeftIcon className="size-3.5" aria-hidden="true" />
						Overview
					</Go>
				)}
				<h2 className="text-title-s font-semibold tracking-tight">The Stackstead way</h2>
				<p className="max-w-160 text-ink-3">
					How {appName} fits what Stackstead expects of an app. Each To do done is one less thing that can
					break on a deploy.
				</p>
			</header>
			<div className="grid gap-10 xl:flex xl:gap-14">
				<div className="grid min-w-0 content-start gap-11 xl:flex-1">
					<div className="-mb-5.5 flex items-center gap-4">
						<Ring done={done} of={todo.length} />
						<div>
							<p className="text-base font-semibold tracking-h2">
								{todo.length === 0 ? 'Nothing to do' : `${done} of ${todo.length} done`}
							</p>
							<p className="max-w-130 text-ink-3">
								What only {appName} can change to run the Stackstead way. Tick each as you reshape it.
							</p>
						</div>
					</div>
					<Section title="To do">
						{todo.length === 0 ? (
							<p className="text-ink-3">Nothing left. {appName} already follows the Stackstead way.</p>
						) : (
							<ul className="mt-1 divide-y divide-line" aria-label="To do">
								{todo.map((n) => (
									<li key={n.id} className="flex items-start gap-3 py-3">
										<Checkbox
											id={`note-${n.id}`}
											checked={!!n.doneAt}
											disabled={!canTick || tick.isPending}
											onCheckedChange={(on) => tick.mutate({ id: n.id, done: !!on })}
											className="mt-px size-5 rounded-md border-line-strong data-checked:border-ok data-checked:bg-ok data-checked:text-knob dark:data-checked:bg-ok"
										/>
										<label
											htmlFor={`note-${n.id}`}
											className={cn(
												'min-w-0 flex-1',
												n.doneAt && 'text-ink-3 line-through decoration-line-strong',
											)}
										>
											{n.text}
										</label>
										{!n.doneAt && assistant && (
											<Button
												size="xs"
												variant="ghost"
												className="text-brand"
												onClick={() => ask(`How do I finish ${appName}'s To do: ${n.text}?`)}
											>
												<SparklesIcon data-icon="inline-start" />
												How
											</Button>
										)}
									</li>
								))}
							</ul>
						)}
						{canTick && (
							<form className="mt-2.5 flex items-center gap-2" onSubmit={adding('todo', newTodo)}>
								<Input
									aria-label="Add a To do"
									placeholder="Add a To do"
									className="h-9 flex-1"
									maxLength={300}
									value={newTodo}
									onChange={(e) => setNewTodo(e.target.value)}
								/>
								<Button type="submit" variant="outline" disabled={!newTodo.trim() || add.isPending}>
									Add
								</Button>
							</form>
						)}
						{add.isError && add.variables?.kind === 'todo' && <FormError>{add.error.message}</FormError>}
					</Section>
					<MailOffers ws={ws} projectId={projectId} canChange={canTick} />
					<Section
						title="Exceptions"
						count={exceptions.length}
						hint="Something non-standard kept on purpose. It is marked here and counted on Home, so it is never the quiet default."
					>
						{exceptions.length === 0 ? (
							<p className="mt-2 text-ink-3">None. {appName} does nothing Stackstead already does.</p>
						) : (
							<ul className="divide-y divide-line">
								{exceptions.map((n) => (
									<li key={n.id} className="flex items-start gap-3 py-3">
										<FlagIcon aria-hidden className="mt-0.5 size-4 shrink-0 text-warn-ink" />
										<span className="min-w-0 flex-1 font-medium">{n.text}</span>
										{canTick && (
											<Button
												variant="outline"
												size="sm"
												className="shrink-0"
												disabled={move.isPending}
												onClick={() => move.mutate(n.id)}
											>
												Move to the Stackstead way
											</Button>
										)}
									</li>
								))}
							</ul>
						)}
						{move.isError && <FormError>{move.error.message}</FormError>}
						{canTick && (
							<form className="mt-2.5 flex items-center gap-2" onSubmit={adding('exception', newException)}>
								<Input
									aria-label="Keep an exception"
									placeholder="Keep an exception, like its own backups"
									className="h-9 flex-1"
									maxLength={300}
									value={newException}
									onChange={(e) => setNewException(e.target.value)}
								/>
								<Button type="submit" variant="outline" disabled={!newException.trim() || add.isPending}>
									Keep
								</Button>
							</form>
						)}
						{add.isError && add.variables?.kind === 'exception' && <FormError>{add.error.message}</FormError>}
					</Section>
					<Section title={`What Stackstead does for ${appName}`}>
						<dl className="mt-2 grid grid-cols-5 text-ui">
							{jobs.map(([job, how], i) => (
								<div key={job} className="contents">
									<dt className={cn('col-span-3 py-2', i > 0 && 'border-t border-line')}>{job}</dt>
									<dd className={cn('col-span-2 py-2 pl-4 text-ink-3', i > 0 && 'border-t border-line')}>
										{how}
									</dd>
								</div>
							))}
						</dl>
					</Section>
				</div>
				<aside className="grid content-start divide-y divide-line xl:w-75 xl:shrink-0">
					<div className="pb-3.5">
						<p className="mb-0.75 text-note text-ink-3">What {appName} gets</p>
						<div className="mt-1 flex flex-wrap gap-1.5">
							{gets.map((v) => (
								<code key={v} className="rounded-md bg-fill px-1.25 py-px font-mono text-note">
									{v}
								</code>
							))}
						</div>
						{variablesHref && (
							<Go
								href={variablesHref}
								className="mt-2 inline-block text-note font-medium text-brand hover:underline"
							>
								All its variables
							</Go>
						)}
					</div>
					<div className="py-3.5">
						<p className="mb-0.75 text-note text-ink-3">What every app does itself</p>
						<p className="text-note leading-relaxed text-ink-2">{BY_ITSELF}</p>
					</div>
					{assistant && (
						<div className="pt-3.5">
							<Button
								size="sm"
								variant="ghost"
								className="w-fit text-brand"
								onClick={() => ask('What is the Stackstead way?')}
							>
								<SparklesIcon data-icon="inline-start" />
								Ask about the standard
							</Button>
						</div>
					)}
				</aside>
			</div>
		</div>
	)
}
