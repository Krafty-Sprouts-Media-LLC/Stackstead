// The first-run guide on Home (redesign/v3/home-first.html): three steps that
// tick themselves from real data, in place of everything after the numbers
// while the workspace has no server and no project.

import type { Role } from '@/api/types'
import { Panel } from '@/components/kit'
import { Icon } from '@/lib/icons'
import { cn } from '@/lib/utils'
import { HrefLink } from '@/shell/thing-nav'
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
	const dev = atLeast(role, 'developer')
	const steps = [
		{
			done: hasServer,
			title: 'Join your first server',
			text: 'One command on any Ubuntu or Debian machine. It joins in about a minute.',
			href: `/w/${ws}/servers?add=1`,
			action: 'Add a server',
			may: admin,
			who: 'An owner or admin of this workspace adds servers.',
		},
		{
			done: hasProject,
			title: 'Make a project',
			text: 'A place for the services that belong together, with an environment on your server.',
			href: `/w/${ws}/projects`,
			action: 'New project',
			may: admin,
			who: 'An owner or admin of this workspace makes projects.',
		},
		{
			done: hasDeploy,
			title: 'Deploy a service',
			text: 'From an image, a Compose file or a GitHub repository. Each step shows as it runs.',
			href: `/w/${ws}/projects`,
			action: 'Open projects',
			may: dev,
			who: 'A developer, admin or owner of this workspace deploys services.',
		},
	]
	return (
		<Panel title="Getting started" note="Each step ticks itself when it is done" pad={false}>
			<ol className="divide-y">
				{steps.map((s, i) => (
					<li key={s.title} className="flex items-start gap-4 px-5 py-4">
						<span
							className={cn(
								'grid size-7 shrink-0 place-items-center rounded-full border text-[12px] font-semibold',
								s.done ? 'border-ok bg-ok-soft text-ok-ink' : 'text-ink-3',
							)}
						>
							{s.done ? <Icon name="check" className="size-4" /> : i + 1}
						</span>
						<div className="min-w-0 flex-1">
							<h3 className={cn('font-semibold', s.done && 'text-ink-3 line-through')}>{s.title}</h3>
							<p className="text-ink-2">{s.text}</p>
						</div>
						{!s.done && !s.may && (
							<span className="max-w-[16rem] text-right text-[12.5px] text-ink-3">{s.who}</span>
						)}
						{!s.done && s.may && (
							<HrefLink
								href={s.href}
								className="rounded-lg border bg-surface px-3 py-1.5 text-[13px] font-medium"
							>
								{s.action}
							</HrefLink>
						)}
					</li>
				))}
			</ol>
		</Panel>
	)
}
