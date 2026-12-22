// The first run (#414, #1801), v10 (redesign/v10 core/views/home-empty7.js, welcome.css .hello11
// and .todo11, opened with ?now=1 at #/home-empty): a welcome with how far along the person is,
// then three steps in one list that tick themselves from real data: a server has joined, an app
// was added, its first deploy is live. The first step still to do stands out, with its button
// for those who may take it; the others say what they wait for.
import type { ReactNode } from 'react'
import type { Role } from '@/api/types'
import { Glyph } from '@/components/glyph'
import { Go } from '@/components/link'
import { StateBadge } from '@/components/panel'
import { buttonVariants } from '@/components/ui/button'
import { cn } from '@/lib/utils'
import { atLeast } from '@/workspace'

type StepState = 'done' | 'now' | 'wait'

/** The product mark's three layers, large (redesign/v10 signin.js layers11). Decoration only. */
function Layers({ className }: { className?: string }) {
	return (
		<svg viewBox="0 0 320 300" aria-hidden className={cn('text-logo-1', className)}>
			<g fill="none" stroke="currentColor" opacity="0.22">
				<path d="M160 14 306 92l-146 78L14 92z" />
				<path d="M14 208l146 78 146-78" />
			</g>
			<path fill="var(--logo-3)" d="M46 176l114 61 114-61v26l-114 61-114-61z" opacity="0.75" />
			<path fill="var(--logo-2)" d="M46 134l114 61 114-61v26l-114 61-114-61z" opacity="0.88" />
			<path fill="var(--layers-top)" d="m46 104 114-61 114 61-114 61z" />
		</svg>
	)
}

/** The first run, for workspace ws. */
export function FirstRun({
	ws,
	role,
	servers,
	hasServer,
	hasProject,
	hasDeploy,
	appHref,
}: {
	ws: string
	role: Role
	/** Whether the servers have been read: until they have, nothing is ticked. */
	servers: 'loading' | 'error' | 'ready'
	hasServer: boolean
	hasProject: boolean
	hasDeploy: boolean
	/** The added app's page, where its first deploy is followed. */
	appHref?: string
}) {
	const admin = atLeast(role, 'admin')
	const steps: {
		done: boolean
		title: string
		text: string
		/** The button, when this step is the one to do and the person may do it. */
		action?: { href: string; label: string; plus?: boolean }
		/** What a step that is not the one to do says instead (who may, or what it waits for). */
		note: string
	}[] = [
		{
			done: hasServer,
			title: 'Join your first server',
			text: 'One command on any Ubuntu or Debian machine. It joins in about a minute.',
			action: admin ? { href: `/${ws}/new/server`, label: 'Add a server', plus: true } : undefined,
			note: 'An owner or admin of this workspace adds servers.',
		},
		{
			done: hasProject,
			title: 'Add your first app',
			text: 'Pick its GitHub repository. Stackstead reads it and proposes its parts, server and variables.',
			action: admin && hasServer ? { href: `/${ws}/new/app`, label: 'Add an app', plus: true } : undefined,
			note: hasServer ? 'An owner or admin of this workspace adds apps.' : 'Once a server has joined.',
		},
		{
			done: hasDeploy,
			title: 'Deploy it',
			text: 'Adding an app ends with its first deploy. Stackstead starts it and checks it is answering.',
			action: appHref ? { href: appHref, label: 'Open the app' } : undefined,
			note: 'Ticks when the app is live.',
		},
	]
	// The first step not done is the one to do; the others wait.
	// While the servers are unread nothing is ticked and nothing is the one to do.
	const read = servers === 'ready'
	const at = read ? steps.findIndex((s) => !s.done) : -1
	const stateOf = (i: number): StepState =>
		!read ? 'wait' : steps[i].done ? 'done' : i === at ? 'now' : 'wait'
	const done = read ? steps.filter((s) => s.done).length : 0

	return (
		<div className="@container/page">
			<div data-v7="first" className="mx-auto my-1 max-w-305 leading-normal tracking-body wrap-anywhere">
				<section
					aria-label="Welcome"
					data-v7="hello"
					className="flex items-center justify-between gap-7.5 overflow-hidden rounded-card border border-line-strong wash-hello max-page:rounded-13 px-hello shadow-panel"
				>
					<div className="min-w-0 flex-1 py-9.5 @max-first-s/page:py-6.5">
						<h1 data-v7="hello-h" className="text-page font-hello tracking-title8">
							Welcome to Stackstead.
						</h1>
						<p data-v7="hello-p" className="mt-1.5 leading-start text-ink-2">
							Three steps to your first app. Each step ticks itself when it is done.
						</p>
						<div data-v7="prog" className="mt-5.5 flex items-center gap-3.5">
							<div
								role="progressbar"
								aria-label="Steps done"
								aria-valuemin={0}
								aria-valuemax={steps.length}
								aria-valuenow={done}
								className="h-1.75 w-full max-w-62.5 overflow-hidden rounded-9 bg-fill-2"
							>
								<span
									className="block h-full rounded-9 bg-brand transition-all motion-reduce:transition-none"
									style={{ width: `${(done / steps.length) * 100}%` }}
								/>
							</div>
							<small className="text-note whitespace-nowrap text-ink-3">
								{read
									? `${done} of ${steps.length} done`
									: servers === 'error'
										? 'The servers could not be read.'
										: 'Looking at the servers…'}
							</small>
						</div>
					</div>
					<Layers className="-my-3 w-50 shrink-0 @max-first-s/page:hidden" />
				</section>
				<ol
					aria-label="Getting started"
					data-v7="todo"
					className="m-0 mt-5 list-none overflow-hidden rounded-card border border-line-strong bg-surface p-0 max-page:rounded-13 shadow-panel"
				>
					{steps.map((s, i) => {
						const state = stateOf(i)
						let end: ReactNode
						if (state === 'done')
							end = (
								<StateBadge tone="ok" className="font-badge-s @max-first-s/page:ml-12.5">
									Done
								</StateBadge>
							)
						else if (state === 'now' && s.action)
							end = (
								<Go
									data-v7="step-btn"
									href={s.action.href}
									className={cn(buttonVariants(), 'shrink-0 @max-first-s/page:ml-12.5')}
								>
									{s.action.plus && <Glyph name="plus" />}
									{s.action.label}
								</Go>
							)
						else
							end = (
								<small
									data-v7="step-note"
									className="block max-w-47.5 text-right text-note text-ink-3 @max-first-s/page:ml-12.5 @max-first-s/page:max-w-none @max-first-s/page:text-left"
								>
									{!read && i === 0
										? servers === 'error'
											? 'The servers could not be read.'
											: 'Looking at the servers…'
										: s.note}
								</small>
							)
						return (
							<li
								key={s.title}
								data-state={state}
								data-v7="step"
								aria-current={state === 'now' ? 'step' : undefined}
								className={cn(
									'flex items-center gap-5 px-pad10 py-6 max-page:px-4 not-first:border-t not-first:border-line @max-first-s/page:flex-wrap @max-first-s/page:items-start @max-first-s/page:gap-x-3.5 @max-first-s/page:gap-y-3 @max-first-s/page:py-4.75',
									state === 'now' && 'bg-brand-soft',
								)}
							>
								<span
									data-v7="step-n"
									className={cn(
										'grid size-9 shrink-0 place-items-center rounded-half border font-semibold text-sline tabular-nums',
										state === 'done' && 'border-transparent bg-ok-soft text-ok-ink',
										state === 'now' && 'border-brand bg-brand text-brand-ink',
										state === 'wait' && 'border-line-strong text-ink-3',
									)}
								>
									{state === 'done' ? <Glyph name="check" size="sm" label="Done" /> : i + 1}
								</span>
								<div className="min-w-0 flex-1 @max-first-s/page:basis-step">
									<h2 data-v7="step-t" className="text-h2 leading-snug font-panel tracking-step">
										{s.title}
									</h2>
									<p data-v7="step-c" className="mt-0.75 leading-start text-ink-2">
										{s.text}
									</p>
								</div>
								{end}
							</li>
						)
					})}
				</ol>
			</div>
		</div>
	)
}
