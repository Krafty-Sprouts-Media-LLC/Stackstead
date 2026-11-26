// An app's Stackstead way tab, v6 (redesign/v6 apps.js tabWay;
// docs/superpowers/specs/2026-11-22-app-standard-design.md, section 6): how far
// the app is along, its To do (what only the app can change, ticked off as it
// is reshaped), the exceptions it keeps, and beside them what every app does
// itself. Stackstead never changes the app's code. Adding a To do by hand is
// shown greyed as Coming soon: there is no action for it yet.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { SparklesIcon } from 'lucide-react'
import { projectNotesQuery } from '@/api/apps'
import { api } from '@/api/client'
import { useOptionalAssistant } from '@/assistant/useAssistant'
import { Section } from '@/components/section'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Icon } from '@/lib/icons'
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

/** The tab. */
export function ProjectStandard({
	ws,
	projectId,
	appName,
	canTick,
	hasDatabase = false,
}: {
	ws: string
	projectId: string
	appName: string
	canTick: boolean
	/** Whether a part of the app is a database Stackstead runs. */
	hasDatabase?: boolean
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
	if (q.isPending) return <p className="text-ink-2">Looking at the Stackstead way…</p>
	if (q.isError) return <p className="text-ink-2">It could not be read. {q.error.message}</p>
	const todo = q.data.filter((n) => n.kind === 'todo')
	const exceptions = q.data.filter((n) => n.kind === 'exception')
	const done = todo.filter((n) => n.doneAt).length
	const jobs: [string, string][] = [
		['Address, HTTPS, routing', "Stackstead's proxy, certificates by themselves"],
		['Compression, security headers', 'The proxy: zstd and gzip; headers unless the app sends its own'],
		['Upload size', 'Set on each domain, on its Domains'],
		['Health', 'Checked before going live and every minute after'],
		['Copies, deploys, rollback', 'One switch at a time; any of the last 5 versions'],
		['Scheduled jobs', 'Scheduled parts, alerted when one fails or is missed'],
		[
			'Databases and backups',
			hasDatabase ? 'Run by Stackstead, with backups on the Backups page' : 'No database',
		],
		['Logs and usage', 'Kept 14 days, with alerts'],
	]
	const gets = ['PORT', 'PUBLIC_URL', 'STACKSTEAD_APP', 'STACKSTEAD_PART', 'STACKSTEAD_ENVIRONMENT'].concat(
		hasDatabase ? ['DATABASE_URL'] : [],
	)
	return (
		<div className="grid gap-10 xl:flex">
			<div className="grid min-w-0 content-start gap-9 xl:flex-1">
				<div className="flex items-center gap-3.5">
					<Ring done={done} of={todo.length} />
					<div>
						<p className="text-base font-semibold tracking-tight">
							{todo.length === 0 ? 'Nothing to do' : `${done} of ${todo.length} done`}
						</p>
						<p className="max-w-110 text-ink-2">
							What only {appName} can change to run the Stackstead way. Tick each as you reshape it.
						</p>
					</div>
				</div>
				<Section title="To do">
					{todo.length === 0 ? (
						<p className="text-ink-2">Nothing left. {appName} already follows the Stackstead way.</p>
					) : (
						<ul className="grid gap-2.5" aria-label="To do">
							{todo.map((n) => (
								<li key={n.id} className="flex items-start gap-2.5">
									<Checkbox
										id={`note-${n.id}`}
										checked={!!n.doneAt}
										disabled={!canTick || tick.isPending}
										onCheckedChange={(on) => tick.mutate({ id: n.id, done: !!on })}
										className="mt-0.5"
									/>
									<label htmlFor={`note-${n.id}`} className={cn(n.doneAt && 'text-ink-3 line-through')}>
										{n.text}
									</label>
								</li>
							))}
						</ul>
					)}
					<div className="mt-4 flex max-w-155 gap-2">
						<Input disabled aria-label="Add a To do" placeholder="Add a To do" />
						<Button variant="outline" disabled>
							Add
						</Button>
						<span className="self-center rounded-md bg-sunken px-1.5 text-tag font-medium whitespace-nowrap text-ink-3">
							Coming soon
						</span>
					</div>
				</Section>
				<MailOffers ws={ws} projectId={projectId} canChange={canTick} />
				<Section
					title="Exceptions"
					count={exceptions.length}
					hint="What the app keeps that is not the Stackstead way, so nobody is surprised by it."
				>
					{exceptions.length === 0 ? (
						<p className="text-ink-2">None. {appName} does nothing Stackstead already does.</p>
					) : (
						<ul className="grid gap-2 text-ui">
							{exceptions.map((n) => (
								<li key={n.id} className="flex items-start gap-2 text-warn-ink">
									<Icon name="triangle-alert" className="mt-0.5 size-4 shrink-0" />
									<span className="min-w-0 flex-1">{n.text}</span>
									<span className="flex shrink-0 items-center gap-2">
										<Button variant="outline" size="sm" disabled>
											Move to the Stackstead way
										</Button>
										<span className="rounded-md bg-sunken px-1.5 text-tag font-medium whitespace-nowrap text-ink-3">
											Coming soon
										</span>
									</span>
								</li>
							))}
						</ul>
					)}
				</Section>
				<Section title={`What Stackstead does for ${appName}`}>
					<dl className="grid gap-2.5 text-ui">
						{jobs.map(([job, how]) => (
							<div key={job} className="flex flex-wrap gap-x-6 gap-y-1">
								<dt className="w-44 shrink-0 font-medium">{job}</dt>
								<dd className="min-w-0 text-ink-2">{how}</dd>
							</div>
						))}
					</dl>
				</Section>
			</div>
			<aside className="grid content-start gap-5 text-ui xl:w-65 xl:shrink-0">
				<div>
					<p className="text-note text-ink-3">What {appName} gets</p>
					<div className="mt-1 flex flex-wrap gap-1.5">
						{gets.map((v) => (
							<code key={v} className="rounded bg-sunken px-1.5 py-0.5 text-tag">
								{v}
							</code>
						))}
					</div>
				</div>
				<div>
					<p className="text-note text-ink-3">What every app does itself</p>
					<p className="mt-1 leading-7 text-ink-2">{BY_ITSELF}</p>
				</div>
				{assistant && (
					<Button
						size="sm"
						variant="ghost"
						className="w-fit text-brand"
						onClick={() => {
							assistant.setOpen(true)
							void assistant.ask('What is the Stackstead way?')
						}}
					>
						<SparklesIcon data-icon="inline-start" />
						Ask about the standard
					</Button>
				)}
			</aside>
		</div>
	)
}
