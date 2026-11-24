// The New menu (redesign/v3/new-menu.html): one menu for everything a person
// can make, from anywhere. What fits the page comes first (inside a project:
// Service, Database and a Compose file, in that project). An item the person
// may not use stays, greyed, with who can; one that needs a server first says
// so. Each item opens the dialog that exists, or the page that holds it.
// Owners also see Import from Dokploy (Phase 6).
import { useQuery } from '@tanstack/react-query'
import { useNavigate, useRouterState } from '@tanstack/react-router'
import { PlusIcon } from 'lucide-react'
import { useState } from 'react'
import { projectsQuery } from '@/api/apps'
import type { Role } from '@/api/types'
import {
	DropdownMenu,
	DropdownMenuContent,
	DropdownMenuGroup,
	DropdownMenuItem,
	DropdownMenuLabel,
	DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { Icon } from '@/lib/icons'
import { cn } from '@/lib/utils'
import { ComposeImportDialog } from '@/routes/apps/ComposeImport'
import { NewProjectDialog } from '@/routes/apps/NewProjectDialog'
import { NewServiceDialog } from '@/routes/apps/NewServiceDialog'
import { NewDatabaseDialog } from '@/routes/apps/part/database/NewDatabaseDialog'
import { serversQuery } from '@/routes/servers/queries'
import { useWorkspace } from '@/workspace'
import { thingAt } from './things'

/** Something the New menu can make. */
export type NewKind = 'app' | 'service' | 'database' | 'compose' | 'project' | 'server' | 'person' | 'dokploy'

/** One item of the menu: what it makes, a line on it, and why it is greyed (if it is). */
export interface NewItem {
	id: NewKind
	label: string
	icon: string
	line: string
	disabled?: string
}

const RANK: Record<Role, number> = { viewer: 0, developer: 1, admin: 2, owner: 3 }

/** The menu's items for this person and page, what fits the page first. */
export function newItems(ctx: {
	role?: Role
	serverCount: number
	inProject?: { name: string; envId: string }
}): NewItem[] {
	const rank = ctx.role ? RANK[ctx.role] : -1
	const noServer = ctx.serverCount === 0 ? 'Join a server first.' : undefined
	const dev = rank >= RANK.developer ? undefined : 'Developers and above make services.'
	const admin = (what: string) => (rank >= RANK.admin ? undefined : `Owners and admins ${what}.`)
	const where = ctx.inProject ? `In ${ctx.inProject.name}.` : 'Asks which project.'
	const app: NewItem = {
		id: 'app',
		label: 'App',
		icon: 'git-branch',
		line: 'From its GitHub repository. Stackstead reads it and fills in the rest.',
		disabled: admin('add apps') ?? noServer,
	}
	const run: NewItem[] = [
		{
			id: 'service',
			label: 'Service',
			icon: 'rocket',
			line: `From an image, a Compose file or GitHub. ${where}`,
			disabled: dev ?? noServer,
		},
		{
			id: 'database',
			label: 'Database',
			icon: 'database',
			line: `PostgreSQL or Redis, as a part of an app. ${where}`,
			disabled: dev ?? noServer,
		},
	]
	if (ctx.inProject)
		run.push({
			id: 'compose',
			label: 'Compose file',
			icon: 'import',
			line: `Each service in it becomes one of ${ctx.inProject.name}'s.`,
			disabled: dev,
		})
	const owner: NewItem[] =
		rank >= RANK.owner
			? [
					{
						id: 'dokploy',
						label: 'Import from Dokploy',
						icon: 'import',
						line: 'Move a Dokploy project here, one service at a time.',
					},
				]
			: []
	// Inside a project what fits it comes first; elsewhere, a whole app.
	return [
		...(ctx.inProject ? [...run, app] : [app, ...run]),
		...owner,
		{
			id: 'project',
			label: 'Project',
			icon: 'folders',
			line: 'A place for services that belong together.',
			disabled: admin('make projects'),
		},
		{
			id: 'server',
			label: 'Server',
			icon: 'server',
			line: 'Join one with a single command.',
			disabled: admin('add servers'),
		},
		{
			id: 'person',
			label: 'Person',
			icon: 'users',
			line: 'Invite someone, with a role.',
			disabled: admin('invite people'),
		},
	]
}

/** The New button and its menu. */
export function NewMenu({ folded }: { folded: boolean }) {
	const ws = useWorkspace()
	const id = ws?.id ?? ''
	const navigate = useNavigate()
	const loc = useRouterState({ select: (s) => s.location })
	const servers = useQuery({ ...serversQuery(id), enabled: !!id })
	const projects = useQuery({ ...projectsQuery(id), enabled: !!id })
	const [open, setOpen] = useState<NewKind | null>(null)
	const at = thingAt(loc.pathname)
	const project =
		at?.kind === 'project' ? projects.data?.find((p) => p.slug === at.id || p.id === at.id) : undefined
	const envName = (loc.search as { env?: string }).env
	const env = project?.environments.find((e) => e.name === envName) ?? project?.environments[0]
	const items = newItems({
		role: ws?.role,
		serverCount: servers.data?.length ?? 0,
		inProject: project && env ? { name: project.name, envId: env.id } : undefined,
	})
	const choose = (kind: NewKind) => {
		if (kind === 'app') return navigate({ href: `/${id}/new/app` })
		if (kind === 'server') return navigate({ href: `/${id}/new/server` })
		if (kind === 'person') return navigate({ href: `/${id}/settings/people` })
		if (kind === 'dokploy') return navigate({ href: `/${id}/imports` })
		if ((kind === 'service' || kind === 'database') && !env) return navigate({ href: `/${id}/apps` })
		setOpen(kind)
	}
	// A menu where nothing can be made (a viewer's) is not offered at all.
	if (items.every((it) => it.disabled)) return null
	return (
		<>
			<DropdownMenu>
				<DropdownMenuTrigger
					render={
						<button
							type="button"
							title={folded ? 'New' : undefined}
							className="mt-2 flex h-8.5 w-full items-center gap-2 rounded-lg bg-ink px-2.5 text-ui font-medium text-bg transition-colors hover:bg-ink-2"
						/>
					}
				>
					<PlusIcon className="size-4.5 shrink-0" />
					<span className={cn(folded && 'sr-only')}>New</span>
				</DropdownMenuTrigger>
				<DropdownMenuContent align="start" className="w-80" aria-label="New">
					{project && (
						<DropdownMenuGroup>
							<DropdownMenuLabel>{`In ${project.name}`}</DropdownMenuLabel>
						</DropdownMenuGroup>
					)}
					{items.map((it) => (
						<DropdownMenuItem
							key={it.id}
							disabled={!!it.disabled}
							onClick={() => choose(it.id)}
							className="items-start py-2"
						>
							<Icon name={it.icon} className="mt-0.5 size-4" />
							<span className="grid gap-0.5">
								<b className="font-medium">{it.label}</b>
								<span className="text-note text-ink-3">{it.disabled ?? it.line}</span>
							</span>
						</DropdownMenuItem>
					))}
				</DropdownMenuContent>
			</DropdownMenu>
			{env && (
				<>
					<NewServiceDialog
						envId={env.id}
						open={open === 'service'}
						onOpenChange={(o) => !o && setOpen(null)}
					/>
					<NewDatabaseDialog
						envId={env.id}
						open={open === 'database'}
						onOpenChange={(o) => !o && setOpen(null)}
					/>
					<ComposeImportDialog
						envId={env.id}
						open={open === 'compose'}
						onOpenChange={(o) => !o && setOpen(null)}
						again={env.services.length > 0}
					/>
				</>
			)}
			{id && <NewProjectDialog ws={id} open={open === 'project'} onOpenChange={(o) => !o && setOpen(null)} />}
		</>
	)
}
