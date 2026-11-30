// The changes bar on every page (v6 changes2.js, #951): the app open now, or
// the first app with changes waiting for a deploy, names itself in the bar. It
// reads each environment's staged changes through the same endpoint the app
// pages use, so the bar, its Review and the tab dots agree. Only the person's
// changes count; an app never deployed shows its own line on its own pages,
// not everywhere. A deploy the bar follows keeps it shown until it has said
// how that deploy ended.
import { useQueries, useQuery } from '@tanstack/react-query'
import { projectsQuery, stagedQuery } from '@/api/apps'
import { mine, neverDeployed, useFollowing } from '@/routes/apps/changes'
import { StagedBar } from '@/routes/apps/part/StagedBar'
import { atLeast, useWorkspace } from '@/workspace'

/** The floating changes bar for the workspace, over whichever page is open. */
export function ChangesBar({ ws, path }: { ws: string; path: string }) {
	const w = useWorkspace()
	const can = !!w && atLeast(w.role, 'developer')
	const projects = useQuery({ ...projectsQuery(ws), enabled: can })
	const envs = (projects.data ?? []).flatMap((p) => p.environments.map((env) => ({ env, project: p })))
	const staged = useQueries({
		queries: envs.map(({ env }) => ({ ...stagedQuery(ws, env.id), enabled: can })),
	})
	const following = useFollowing()
	if (!can) return null
	// The app open now wins; otherwise the first app with changes waiting.
	const open = path.split('/')[3]
	const isOpen = (project: { slug?: string; id: string }) => (project.slug ?? project.id) === open
	const waiting = envs.filter(({ env, project }, i) => {
		const rows = staged[i]?.data ?? []
		// A deploy the bar started stays shown to its end, changes or none (#1092).
		if (following(env.id)) return true
		// A never-deployed app's staged rows are Add an app's own set-up, not the
		// person's changes: it shows only on its own pages (#1018).
		if (neverDeployed(rows, env)) return isOpen(project)
		return mine(rows).length > 0
	})
	if (waiting.length === 0) return null
	const pick = waiting.find(({ project }) => isOpen(project)) ?? waiting[0]
	return <StagedBar envId={pick.env.id} elsewhere={!isOpen(pick.project)} />
}
