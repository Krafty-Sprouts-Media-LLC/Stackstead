// The changes bar on every page (v6 app.js drawPending(), ruling 2026-11-26):
// the first app with changes waiting for a deploy, or the app open now, names
// itself in the bar. It reads each environment's staged changes through the
// same endpoint the app pages use, so the bar and its Review sheet agree.
import { useQueries, useQuery } from '@tanstack/react-query'
import { projectsQuery, stagedQuery } from '@/api/apps'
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
	if (!can) return null
	const waiting = envs.filter((_, i) => (staged[i]?.data?.length ?? 0) > 0)
	if (waiting.length === 0) return null
	// The app open now wins; otherwise the first app with changes waiting.
	const open = path.split('/')[3]
	const pick = waiting.find(({ project }) => (project.slug ?? project.id) === open) ?? waiting[0]
	return <StagedBar envId={pick.env.id} />
}
