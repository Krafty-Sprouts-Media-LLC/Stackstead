// A part choice inside an app's tab (the v6 drawing apps.js, the Logs tab's
// "Every part / web / worker"): the tabs that show one part at a time choose
// it here, kept in the address as ?part=<id>. With one part there is no choice.
import { useQuery } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import type { ReactNode } from 'react'
import { type Environment, type Project, projectsQuery, type Service, serviceQuery } from '@/api/apps'
import { FormError } from '@/auth/layout'
import { Empty } from '@/components/empty'
import { Seg } from '@/components/seg'
import { useCurrentWorkspace } from '@/workspace'

/** The parts a tab can show: all of them, or (databases: false) all but databases. */
export function partsOf(env: Environment | undefined, databases = true) {
	return (env?.services ?? []).filter((s) => databases || s.kind !== 'database')
}

/** Chooses a part, then draws the tab for it. With every, "Every part" is the first choice (Logs). */
export function PartChoice({
	env,
	part,
	href,
	databases = true,
	every = false,
	onEvery,
	children,
}: {
	env: Environment | undefined
	part?: string
	/** The tab's address, without ?part=. */
	href: string
	databases?: boolean
	/** Offer "Every part" (value all); used on the Logs tab. */
	every?: boolean
	/** Drawn when Every part is chosen. */
	onEvery?: () => ReactNode
	children: (s: Service) => ReactNode
}) {
	const w = useCurrentWorkspace()
	const navigate = useNavigate()
	const parts = partsOf(env, databases)
	const go = (name: string) => {
		const u = new URL(href, 'http://x')
		u.searchParams.set('part', name)
		navigate({ href: `${u.pathname}${u.search}` })
	}
	const isEvery = every && (part === 'all' || (!part && parts.length > 1))
	const chosen = isEvery ? undefined : (parts.find((p) => p.name === part || p.id === part) ?? parts[0])
	const q = useQuery({ ...serviceQuery(w.id, chosen?.id ?? ''), enabled: !!chosen })
	if (!parts.length) return <Empty title="No parts yet" text="Add a part on the app's Overview first." />
	return (
		<div>
			{(every || parts.length > 1) && (
				<div className="mb-5">
					<Seg
						label="Part"
						small
						value={isEvery ? 'all' : (chosen?.name ?? parts[0].name)}
						options={[
							...(every ? ([['all', 'Every part']] as [string, string][]) : []),
							...parts.map((p) => [p.name, p.name] as [string, string]),
						]}
						onChange={go}
					/>
				</div>
			)}
			{isEvery ? (
				(onEvery?.() ?? null)
			) : q.isError ? (
				<FormError>{q.error.message}</FormError>
			) : !q.data ? (
				<p role="status" className="text-ink-2">
					Looking at {chosen?.name}…
				</p>
			) : (
				children(q.data)
			)}
		</div>
	)
}

/** The address of one of a part's app's tabs, with the part chosen; undefined until the apps are read. */
export function partHref(projects: Project[] | undefined, ws: string, partId: string, tab = 'settings') {
	for (const p of projects ?? []) {
		for (const e of p.environments) {
			const part = e.services.find((x) => x.id === partId)
			if (part) {
				const env =
					p.environments.length > 1 && p.environments[0].id !== e.id
						? `&env=${encodeURIComponent(e.name)}`
						: ''
				return `/${ws}/apps/${p.slug ?? p.id}/${tab}?part=${encodeURIComponent(part.name)}${env}`
			}
		}
	}
	return undefined
}

/** partHref, reading the apps itself. */
export function usePartHref(partId: string | null | undefined, tab = 'settings') {
	const w = useCurrentWorkspace()
	const projects = useQuery(projectsQuery(w.id))
	return partId ? partHref(projects.data, w.id, partId, tab) : undefined
}

/** An app's key in addresses: its short name, or its id until the apps are read (issue 453). */
export function useAppKey() {
	const w = useCurrentWorkspace()
	const projects = useQuery(projectsQuery(w.id))
	return (id: string) => projects.data?.find((p) => p.id === id)?.slug ?? id
}

/** A part's id from an app's address: the app by short name or id, its environment by name (else the first), the part by name or id. */
export function partIdIn(
	projects: Project[] | undefined,
	app: string,
	env: string | undefined,
	part: string,
) {
	const p = projects?.find((x) => x.slug === app || x.id === app)
	const e = p?.environments.find((x) => x.name === env) ?? p?.environments[0]
	return e?.services.find((x) => x.name === part || x.id === part)?.id
}
