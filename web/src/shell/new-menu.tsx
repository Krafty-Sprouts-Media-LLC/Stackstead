// The New menu (redesign/v6 app.js chrome(), ruling 2026-11-26), V7's + beside Find
// (redesign/v7 views/side7.js): a flat list of what a
// person can make from anywhere: App, Server, and Database for an app (any engine
// offered). An item the person may not use stays, greyed, with who can; one that needs a
// server first says so. Each item opens its dialog or its page. Services, Compose files,
// projects, people and Dokploy imports live on their own pages, not in this menu.
import { useQuery } from '@tanstack/react-query'
import { useNavigate, useRouterState } from '@tanstack/react-router'
import { useState } from 'react'
import { projectsQuery } from '@/api/apps'
import type { Role } from '@/api/types'
import { Glyph } from '@/components/glyph'
import {
	DropdownMenu,
	DropdownMenuContent,
	DropdownMenuItem,
	DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { Icon } from '@/lib/icons'
import { cn } from '@/lib/utils'
import { NewDatabaseDialog } from '@/routes/apps/part/database/NewDatabaseDialog'
import { serversQuery } from '@/routes/servers/queries'
import { useWorkspace } from '@/workspace'
import { thingAt } from './things'

/** Something the New menu can make. */
export type NewKind = 'app' | 'server' | 'database'

/** One item of the menu: what it makes, a line on it, and why it is greyed (if it is). */
export interface NewItem {
	id: NewKind
	label: string
	icon: string
	line: string
	disabled?: string
}

const RANK: Record<Role, number> = { viewer: 0, developer: 1, admin: 2, owner: 3 }

/** The menu's items for this person and page: App, Server, Database (v6's three). */
export function newItems(ctx: {
	role?: Role
	serverCount: number
	inProject?: { name: string; envId: string }
}): NewItem[] {
	const rank = ctx.role ? RANK[ctx.role] : -1
	const noServer = ctx.serverCount === 0 ? 'Join a server first.' : undefined
	const dev = rank >= RANK.developer ? undefined : 'Developers and above make services.'
	const admin = (what: string) => (rank >= RANK.admin ? undefined : `Owners and admins ${what}.`)
	const where = ctx.inProject ? `In ${ctx.inProject.name}.` : 'Asks which app.'
	return [
		{
			id: 'app',
			label: 'App',
			icon: 'git-branch',
			line: 'From a GitHub repository, or a ready-made image. Stackstead reads it and fills in the rest.',
			disabled: admin('add apps') ?? noServer,
		},
		{
			id: 'server',
			label: 'Server',
			icon: 'server',
			line: 'Join one with a single command.',
			disabled: admin('add servers'),
		},
		{
			id: 'database',
			label: 'Database for an app',
			icon: 'database',
			line: `A database, as a part of the app. ${where}`,
			disabled: dev ?? noServer,
		},
	]
}

/**
 * The New button and its menu. In the v10 workspace menu (variant rail) it is a full row, "Create",
 * above the links (redesign/v10 global82 .add82); folded, its plus alone.
 */
export function NewMenu({ variant, folded = false }: { variant?: 'rail' | 'page'; folded?: boolean } = {}) {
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
		// A database is a part of an app: with no app open, the apps list asks which one.
		if (!env) return navigate({ href: `/${id}/apps` })
		setOpen(kind)
	}
	// A menu where nothing can be made (a viewer's) is not offered at all.
	if (items.every((it) => it.disabled)) return null
	return (
		<>
			<DropdownMenu>
				{variant === 'rail' ? (
					<DropdownMenuTrigger
						render={
							<button
								type="button"
								aria-label="Create"
								title={folded ? undefined : 'Create an app, a server or a database'}
								data-tip={folded ? 'Create' : undefined}
								data-tip-side="right"
								data-v7="add"
								className={cn(
									'relative mt-1.25 mb-3 flex min-h-9.5 shrink-0 items-center gap-4.25 whitespace-nowrap rounded-9 border border-rail-edge bg-rail-hover px-2.5 text-ui font-nav-on text-rail-bright transition-colors hover:bg-rail-hover-2 short:min-h-8.5 short:mb-2.5',
									folded ? 'w-10 overflow-hidden' : 'w-full',
								)}
							/>
						}
					>
						<Glyph name="plus" className="size-4.5 shrink-0 text-rail-add" />
						{!folded && <span>Create</span>}
					</DropdownMenuTrigger>
				) : variant === 'page' ? (
					// The Overview's own New (redesign/v10 new8 .create8): a primary button with its words.
					<DropdownMenuTrigger
						render={
							<button
								type="button"
								data-v7="create"
								title="Create an app, a server or a database"
								className="inline-flex h-9 shrink-0 items-center justify-center gap-1.5 rounded-8 bg-brand px-3 text-ui font-nav-on whitespace-nowrap text-brand-ink shadow-primary transition-colors hover:bg-brand-2"
							/>
						}
					>
						<Glyph name="plus" />
						Create
						<Glyph name="down" size="sm" />
					</DropdownMenuTrigger>
				) : (
					<DropdownMenuTrigger
						render={
							<button
								type="button"
								aria-label="Create"
								title="Create an app, a server or a database"
								className="grid size-8.5 shrink-0 place-items-center rounded-lg bg-brand text-brand-ink shadow-primary transition-colors hover:bg-brand-2"
							/>
						}
					>
						<Glyph name="plus" className="size-4.5" />
					</DropdownMenuTrigger>
				)}
				<DropdownMenuContent
					align={variant === 'rail' ? 'start' : 'end'}
					className="w-80"
					aria-label="Create"
				>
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
				<NewDatabaseDialog
					envId={env.id}
					open={open === 'database'}
					onOpenChange={(o) => !o && setOpen(null)}
				/>
			)}
		</>
	)
}
