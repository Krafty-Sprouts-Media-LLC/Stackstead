// Home for a workspace with no app yet (#414, #1801): the first-run guide, built
// to redesign/v7's #/home-empty (views/home-empty7.js, .h7e-* in app.css). Three
// step cards that tick themselves from real data: a server has joined, an app
// was added, its first deploy is live. The first step still to do is the one
// with a button; the rest say what they wait for.
import type { ReactNode } from 'react'
import type { Role } from '@/api/types'
import { Glyph } from '@/components/glyph'
import { Go } from '@/components/link'
import { buttonVariants } from '@/components/ui/button'
import { cn } from '@/lib/utils'
import { atLeast } from '@/workspace'

type StepState = 'done' | 'now' | 'wait'

/** The guide, for workspace ws. */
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

	return (
		<div className="@container mt-1.5 grid gap-8.5" data-v7="h7e">
			<header className="grid gap-1" data-v7="h7-head">
				<h1 className="text-say font-semibold tracking-say" data-v7="h7-say">
					Welcome to Stackstead.{' '}
					<span data-v7="h7-say-sub" className="font-medium text-ink-2">
						Three steps to your first app.
					</span>
				</h1>
				<p data-v7="h7e-lead" className="mt-1.5 text-ink-2">
					Each step ticks itself when it is done.
				</p>
			</header>
			<section aria-label="Getting started">
				<ol data-v7="h7e-steps" className="m-0 grid list-none grid-cols-1 gap-3.5 p-0 @steps:grid-cols-3">
					{steps.map((s, i) => {
						const state = stateOf(i)
						let foot: ReactNode
						if (!read && i === 0)
							foot = (
								<span data-v7="h7e-note" className="text-note text-ink-3">
									{servers === 'error' ? 'The servers could not be read.' : 'Looking at the servers…'}
								</span>
							)
						else if (state === 'done')
							foot = (
								<span data-v7="h7e-ok" className="text-note font-medium text-ok-ink">
									Done
								</span>
							)
						else if (state === 'now' && s.action)
							foot = (
								<Go data-v7="h7e-btn" href={s.action.href} className={buttonVariants({ size: 'sm' })}>
									{s.action.plus && <Glyph name="plus" size="sm" aria-hidden="true" />}
									{s.action.label}
								</Go>
							)
						else
							foot = (
								<span data-v7="h7e-note" className="text-note text-ink-3">
									{s.note}
								</span>
							)
						return (
							<li
								key={s.title}
								data-state={state}
								data-v7="h7e-step"
								className="flex min-w-0 flex-col rounded-card bg-surface px-5 pt-5 pb-4.5 shadow-line transition-card hover:shadow-edge"
							>
								<span
									data-v7="h7e-n"
									className={cn(
										'grid size-7 place-items-center rounded-half font-semibold text-note tabular-nums',
										state === 'done' && 'bg-ok-soft text-ok-ink shadow-step-done',
										state === 'now' && 'bg-brand-soft text-brand shadow-step-now',
										state === 'wait' && 'text-ink-3 shadow-step-wait',
									)}
								>
									{state === 'done' ? <Glyph name="check" size="sm" aria-hidden="true" /> : i + 1}
								</span>
								<h2
									data-v7="h7e-t"
									className={cn(
										'mt-3.5 font-semibold text-sec tracking-h2',
										state === 'done' && 'text-ink-3 line-through decoration-line-strong',
									)}
								>
									{s.title}
								</h2>
								<p data-v7="h7e-c" className="mt-1 text-ink-2">
									{s.text}
								</p>
								<div data-v7="h7e-a" className="mt-auto flex min-h-11.5 items-center pt-4">
									{foot}
								</div>
							</li>
						)
					})}
				</ol>
			</section>
		</div>
	)
}
