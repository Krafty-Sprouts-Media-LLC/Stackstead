// The changes bar (v6 changes2.js, #951), on the pages of the app whose
// changes wait: its own tabs and its deployments. On any other page there is
// no bar, so its Deploy never offers to deploy an app the page is not about
// (#1190; Home lists changes waiting everywhere). It reads each environment's
// staged changes through the same endpoint the app pages use, so the bar, its
// Review and the tab dots agree. Only the person's changes count; an app never
// deployed shows its own line. A deploy the bar follows keeps it shown, on
// that app's pages, until it has said how that deploy ended.
import { useQueries, useQuery } from '@tanstack/react-query'
import { useRouterState } from '@tanstack/react-router'
import { projectsQuery, stagedQuery } from '@/api/apps'
import { mine, neverDeployed, useFollowing } from '@/routes/apps/changes'
import { StagedBar } from '@/routes/apps/part/StagedBar'
import { pipelineQuery } from '@/routes/deployments/model'
import { atLeast, useWorkspace } from '@/workspace'

/** The floating changes bar for the app the open page is about, if any. */
export function ChangesBar({ ws, path }: { ws: string; path: string }) {
	const w = useWorkspace()
	const can = !!w && atLeast(w.role, 'developer')
	const [, , area, id, section] = path.split('/')
	// The environment the page shows (?env=), so Deploy never takes another copy's changes.
	// Read as the pages read it: the router's parsed search, as text.
	const envName = useRouterState({
		select: (s) => {
			const v = (s.location.search as Record<string, unknown>).env
			return v == null ? undefined : String(v)
		},
	})
	// A deployment's own page belongs to the app whose parts it deployed.
	const deploymentId = area === 'deployments' && id ? id : ''
	// The same read the deployment's page makes, so it costs nothing more.
	const deployment = useQuery({ ...pipelineQuery(ws, deploymentId), enabled: can && !!deploymentId })
	const projects = useQuery({ ...projectsQuery(ws), enabled: can })
	const deployedIn = deploymentId ? deployment.data?.environmentId : undefined
	const open = (projects.data ?? []).find((p) =>
		area === 'apps'
			? (p.slug ?? p.id) === id
			: !!deployedIn && p.environments.some((e) => e.id === deployedIn),
	)
	const envs = (open?.environments ?? []).map((env) => ({ env, project: open }))
	const staged = useQueries({
		queries: envs.map(({ env }) => ({ ...stagedQuery(ws, env.id), enabled: can })),
	})
	const following = useFollowing()
	if (!can || !open) return null
	const waiting = envs.filter(({ env }, i) => {
		const rows = staged[i]?.data ?? []
		// A deploy the bar started stays shown to its end, changes or none (#1092).
		if (following(env.id)) return true
		// A never-deployed app's staged rows are Add an app's own set-up (#1018).
		if (neverDeployed(rows, env)) return true
		return mine(rows).length > 0
	})
	if (waiting.length === 0) return null
	// The copy the page shows wins: a deployment's own, or the app tab's,
	// found as the tabs find it (?env=, else the first copy). The overview
	// with no ?env= shows every copy, so there the first with changes shows.
	const onTab = area === 'apps' && (!!envName || !!section)
	const shownId =
		deployedIn ??
		(onTab ? (open.environments.find((e) => e.name === envName) ?? open.environments[0])?.id : undefined)
	if (shownId && open.environments.length > 1) {
		const shown = waiting.find(({ env }) => env.id === shownId)
		return shown ? <StagedBar envId={shown.env.id} /> : null
	}
	return <StagedBar envId={waiting[0].env.id} />
}
