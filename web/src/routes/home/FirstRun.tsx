// The first-run guide on Home (first drawn in redesign/v3/home-first.html, now in
// v6's look): the steps that tick themselves from real data, shown while the
// workspace has no app yet.
import { CheckIcon } from 'lucide-react'
import type { Role } from '@/api/types'
import { Go } from '@/components/link'
import { Section } from '@/components/section'
import { buttonVariants } from '@/components/ui/button'
import { cn } from '@/lib/utils'
import { atLeast } from '@/workspace'

/** The guide, for workspace ws. */
export function FirstRun({
	ws,
	role,
	hasServer,
	hasProject,
	hasDeploy,
}: {
	ws: string
	role: Role
	hasServer: boolean
	hasProject: boolean
	hasDeploy: boolean
}) {
	const admin = atLeast(role, 'admin')
	const steps = [
		{
			done: hasServer,
			title: 'Join your first server',
			text: 'One command on any Ubuntu or Debian machine. It joins in about a minute.',
			href: `/${ws}/new/server`,
			action: 'Add a server',
			may: admin,
			who: 'An owner or admin of this workspace adds servers.',
		},
		{
			done: hasProject && hasDeploy,
			title: 'Add your first app',
			text: 'Pick its GitHub repository. Stackstead reads it, proposes its parts, server and variables, and deploys it.',
			href: `/${ws}/new/app`,
			action: 'Add an app',
			may: admin && hasServer,
			who: hasServer ? 'An owner or admin of this workspace adds apps.' : 'Once a server has joined.',
		},
	]
	return (
		<Section title="Getting started" hint="Each step ticks itself when it is done.">
			<ol>
				{steps.map((s, i) => (
					<li key={s.title} className="flex items-start gap-4 border-line py-4 not-first:border-t">
						<span
							className={cn(
								'grid size-7 shrink-0 place-items-center rounded-full text-xs font-semibold ring-1 ring-inset',
								s.done ? 'bg-ok-soft text-ok-ink ring-ok' : 'text-ink-3 ring-line-strong',
							)}
						>
							{s.done ? <CheckIcon className="size-4" aria-hidden="true" /> : i + 1}
						</span>
						<div className="min-w-0 flex-1">
							<h3 className={cn('font-semibold', s.done && 'text-ink-3 line-through')}>{s.title}</h3>
							<p className="text-ink-2">{s.text}</p>
						</div>
						{!s.done && !s.may && <span className="max-w-64 text-right text-note text-ink-3">{s.who}</span>}
						{!s.done && s.may && (
							<Go
								href={s.href}
								className={cn(buttonVariants({ variant: 'outline', size: 'sm' }), 'border-line-strong')}
							>
								{s.action}
							</Go>
						)}
					</li>
				))}
			</ol>
		</Section>
	)
}
