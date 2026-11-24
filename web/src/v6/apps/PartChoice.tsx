// A part choice inside an app's tab (redesign/v6 apps.js, the Logs tab's
// "Every part / web / worker"): the tabs that show one part at a time choose
// it here, kept in the address as ?part=<id>. With one part there is no choice.
import { useQuery } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import type { ReactNode } from 'react'
import { type Environment, type Project, projectsQuery, type Service, serviceQuery } from '@/api/apps'
import { FormError } from '@/auth/layout'
import { useCurrentWorkspace } from '@/workspace'
import { Empty } from '../empty'
import { Seg } from '../seg'

/** The parts a tab can show: all of them, or (databases: false) all but databases. */
export function partsOf(env: Environment | undefined, databases = true) {
	return (env?.services ?? []).filter((s) => databases || s.kind !== 'database')
}

/** Chooses a part, then draws the tab for it. */
export function PartChoice({
	env,
	part,
	href,
	databases = true,
	children,
}: {
	env: Environment | undefined
	part?: string
	/** The tab's address, without ?part=. */
	href: string
	databases?: boolean
	children: (s: Service) => ReactNode
}) {
	const w = useCurrentWorkspace()
	const navigate = useNavigate()
	const parts = partsOf(env, databases)
	const chosen = parts.find((p) => p.id === part) ?? parts[0]
	const q = useQuery({ ...serviceQuery(w.id, chosen?.id ?? ''), enabled: !!chosen })
	if (!chosen) return <Empty title="No parts yet" text="Add a part on the app's Overview first." />
	return (
		<div>
			{parts.length > 1 && (
				<div className="mb-5">
					<Seg
						label="Part"
						small
						value={chosen.id}
						options={parts.map((p) => [p.id, p.name] as [string, string])}
						onChange={(id) => navigate({ href: `${href}${href.includes('?') ? '&' : '?'}part=${id}` })}
					/>
				</div>
			)}
			{q.isError ? (
				<FormError>{q.error.message}</FormError>
			) : !q.data ? (
				<p role="status" className="text-ink-2">
					Looking at {chosen.name}…
				</p>
			) : (
				children(q.data)
			)}
		</div>
	)
}

/** The address of one of a part's app's tabs, with the part chosen; undefined until the apps are read. */
export function partHref(projects: Project[] | undefined, ws: string, partId: string, tab = 'settings') {
	for (const p of projects ?? [])
		for (const e of p.environments)
			if (e.services.some((x) => x.id === partId)) {
				const env =
					p.environments.length > 1 && p.environments[0].id !== e.id
						? `&env=${encodeURIComponent(e.name)}`
						: ''
				return `/w/${ws}/projects/${p.id}/${tab}?part=${partId}${env}`
			}
	return undefined
}

/** partHref, reading the apps itself. */
export function usePartHref(partId: string | null | undefined, tab = 'settings') {
	const w = useCurrentWorkspace()
	const projects = useQuery(projectsQuery(w.id))
	return partId ? partHref(projects.data, w.id, partId, tab) : undefined
}
