// The sidebar inside a thing (a service, a database, a project, a server or
// Settings), from the redesign (redesign/v3/shell.js "pnav"): a way back, the
// thing's name and state, its sections (each its own address, kept to what
// the person may open), and its siblings.
import { useQuery } from '@tanstack/react-query'
import { useNavigate, useRouterState } from '@tanstack/react-router'
import type { MouseEvent, ReactNode } from 'react'
import { locate, projectsQuery, serviceQuery } from '@/api/apps'
import { useMe } from '@/auth/session'
import { Dot, type Tone } from '@/components/kit'
import { Icon } from '@/lib/icons'
import { cn } from '@/lib/utils'
import { serviceTone } from '@/routes/projects/queries'
import { serverQuery, serversQuery } from '@/routes/servers/queries'
import { isScheduled } from '@/routes/services/queries'
import { useWorkspace } from '@/workspace'
import { sectionPath, type ThingKind, visibleSections } from './things'

/** A link to an address the router knows, as a plain anchor that navigates in place. */
export function HrefLink({
	href,
	className,
	children,
	title,
	current,
}: {
	href: string
	className?: string
	children: ReactNode
	title?: string
	current?: boolean
}) {
	const navigate = useNavigate()
	const go = (e: MouseEvent) => {
		if (e.metaKey || e.ctrlKey || e.shiftKey || e.button !== 0) return
		e.preventDefault()
		navigate({ href })
	}
	return (
		<a
			href={href}
			onClick={go}
			className={className}
			title={title}
			aria-current={current ? 'page' : undefined}
		>
			{children}
		</a>
	)
}

const SEC =
	'flex h-8 items-center gap-2 rounded-lg px-2.5 text-[13.5px] font-medium text-ink-2 hover:bg-sunken hover:text-ink aria-[current=page]:bg-brand-soft aria-[current=page]:text-brand'

interface Head {
	name: string
	tone?: Tone
	back?: { href: string; label: string }
	siblings?: { label: string; items: { href: string; name: string; tone: Tone; note: string }[] }
	scheduled?: boolean
}

/** What the sidebar shows about the thing at this address. */
function useHead(kind: ThingKind, id: string | undefined): Head | undefined {
	const ws = useWorkspace()?.id ?? ''
	const isService = kind === 'service' || kind === 'database'
	const svc = useQuery({ ...serviceQuery(ws, id ?? ''), enabled: isService && !!id })
	const projects = useQuery({
		...projectsQuery(ws),
		enabled: kind !== 'server' && kind !== 'settings' && kind !== 'backups',
	})
	const server = useQuery({ ...serverQuery(ws, id ?? ''), enabled: kind === 'server' && !!id })
	const servers = useQuery({ ...serversQuery(ws), enabled: kind === 'server' })
	if (kind === 'settings') return { name: 'Settings' }
	if (kind === 'backups') return { name: 'Backups' }
	if (kind === 'server') {
		if (!server.data) return undefined
		const s = server.data
		return {
			name: s.name,
			tone: s.status === 'online' ? 'ok' : s.status === 'offline' ? 'err' : 'idle',
			back: { href: `/w/${ws}/servers`, label: 'Servers' },
			siblings: {
				label: 'Other servers',
				items: (servers.data ?? [])
					.filter((o) => o.id !== s.id)
					.map((o) => ({
						href: `/w/${ws}/servers/${o.id}`,
						name: o.name,
						tone: (o.status === 'online' ? 'ok' : o.status === 'offline' ? 'err' : 'idle') as Tone,
						note: o.hostname ?? '',
					})),
			},
		}
	}
	if (kind === 'project') {
		const p = projects.data?.find((x) => x.id === id)
		if (!p) return undefined
		return { name: p.name, back: { href: `/w/${ws}/projects`, label: 'Projects' } }
	}
	if (!svc.data) return undefined
	const s = svc.data
	const at = locate(projects.data, s.id)
	const env = at?.environment
	return {
		name: s.name,
		tone: serviceTone(s.status)[0],
		scheduled: isScheduled(s),
		back: at ? { href: `/w/${ws}/projects/${at.project.id}`, label: at.project.name } : undefined,
		siblings: env
			? {
					label: `Also in ${env.name}`,
					items: env.services
						.filter((o) => o.id !== s.id)
						.map((o) => ({
							href: `/w/${ws}/${o.kind === 'database' ? 'databases' : 'services'}/${o.id}`,
							name: o.name,
							tone: serviceTone(o.status)[0],
							note: o.kind === 'database' ? 'database' : (o.image.split('/').pop()?.split(':')[0] ?? ''),
						})),
				}
			: undefined,
	}
}

/** The sections sidebar for the thing at this address. */
export function ThingNav({ kind, id }: { kind: ThingKind; id?: string }) {
	const ws = useWorkspace()
	const me = useMe()
	const path = useRouterState({ select: (s) => s.location.pathname })
	const head = useHead(kind, id)
	const groups = visibleSections(
		kind,
		{ role: ws?.role, instanceAdmin: me.data?.user.instanceAdmin },
		{ scheduled: head?.scheduled },
	)
	const first = groups[0]?.items[0]?.id
	const name = head?.name ?? ''
	return (
		<nav aria-label={name || 'Sections'} className="flex h-full flex-col gap-px overflow-y-auto px-2.5 py-3">
			{head?.back && (
				<HrefLink
					href={head.back.href}
					className="mb-1 flex h-7 items-center gap-1.5 px-2 text-[12.5px] text-ink-3 hover:text-ink"
				>
					<Icon name="arrow-left" className="size-3.5" />
					<span className="truncate">{head.back.label}</span>
				</HrefLink>
			)}
			<div className="mb-2 flex min-w-0 items-center gap-2 px-2 py-1">
				{head?.tone && <Dot tone={head.tone} />}
				<span className="truncate text-[15px] font-semibold" title={name}>
					{name}
				</span>
			</div>
			{ws &&
				groups.map((g) => (
					<div key={g.label ?? 'main'} className="flex flex-col gap-px">
						{g.label && <div className="mx-2.5 mt-3 mb-1 text-[12px] font-medium text-ink-3">{g.label}</div>}
						{g.items.map((s) => {
							const href = sectionPath(ws.id, kind, id, s.id)
							const here =
								path === href ||
								(s.id === first && path === sectionPath(ws.id, kind, id, '').replace(/\/$/, ''))
							return (
								<HrefLink
									key={s.id}
									href={href}
									className={cn(SEC, s.id === 'danger' && 'text-err-ink')}
									current={here}
								>
									{s.label}
								</HrefLink>
							)
						})}
					</div>
				))}
			{head?.siblings && head.siblings.items.length > 0 && (
				<div className="mt-4 flex flex-col gap-px border-t pt-3">
					<div className="mx-2.5 mb-1 text-[12px] font-medium text-ink-3">{head.siblings.label}</div>
					{head.siblings.items.map((o) => (
						<HrefLink key={o.href} href={o.href} className={SEC} title={o.name}>
							<Dot tone={o.tone} />
							<span className="min-w-0 flex-1 truncate">{o.name}</span>
							<span className="text-[12px] font-normal text-ink-3">{o.note}</span>
						</HrefLink>
					))}
				</div>
			)}
		</nav>
	)
}
