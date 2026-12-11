// Build on GitHub (#1800): where an app builds. The words and small pieces the
// pages share: the line in Code & build, the set-up (the workflow as a pull
// request, and a look at the file first), and "Built on GitHub, run N" on a deploy.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { api } from '@/api/client'
import { FormError } from '@/auth/layout'
import { Confirm7 } from '@/components/confirm7'
import { Button } from '@/components/ui/button'

export type BuildWhere = 'github' | 'server'

const base = (ws: string, project: string) => `/api/v1/workspaces/${ws}/projects/${project}`

/** The pull request's number, from its address; null when it has none. */
export function pullNumber(url?: string | null): string | null {
	return url?.match(/\/pull\/(\d+)/)?.[1] ?? null
}

/** The run's number, from the run's address; null when it has none. */
export function runNumber(url?: string | null): string | null {
	return url?.match(/\/runs\/(\d+)/)?.[1] ?? null
}

/** "Built on GitHub, run 1234", the run a link when the deploy knows it. Nothing for any other deploy. */
export function BuiltOnGitHub({
	builtOn,
	ciRun,
	plain,
}: {
	builtOn?: string
	ciRun?: string
	/** Words only, for a row that is itself a button, where a link cannot sit. */
	plain?: boolean
}) {
	if (builtOn !== 'github') return null
	const n = runNumber(ciRun)
	const words = n ? `Built on GitHub, run ${n}` : 'Built on GitHub'
	return ciRun && !plain ? (
		<a
			href={ciRun}
			target="_blank"
			rel="noreferrer"
			className="underline decoration-line-strong underline-offset-3 hover:text-ink"
		>
			{words}
		</a>
	) : (
		<span>{words}</span>
	)
}

/** The link to the waiting pull request. */
export function PullRequestLink({ url }: { url: string }) {
	const n = pullNumber(url)
	return (
		<a href={url} target="_blank" rel="noreferrer" className="text-brand underline-offset-3 hover:underline">
			{n ? `Pull request #${n} waiting to be merged` : url}
		</a>
	)
}

type Preview = { path: string; content: string }

/**
 * Setting Build on GitHub up: look at the file, and open the pull request that
 * adds it. Viewers see the pull request's link and nothing to press.
 */
export function BuildSetUp({
	ws,
	projectId,
	pullRequestUrl,
	can,
}: {
	ws: string
	projectId: string
	pullRequestUrl?: string | null
	can: boolean
}) {
	const qc = useQueryClient()
	const [show, setShow] = useState(false)
	const [opened, setOpened] = useState<string | null>(null)
	const file = useQuery({
		queryKey: ['build-workflow', ws, projectId],
		queryFn: () => api<Preview>(`${base(ws, projectId)}/build/workflow`),
		enabled: show && can,
		retry: false,
	})
	const open = useMutation({
		mutationFn: () =>
			api<{ pullRequestUrl: string }>(`${base(ws, projectId)}/build/github`, { method: 'POST', body: {} }),
		onSuccess: (r) => {
			setOpened(r.pullRequestUrl)
			void qc.invalidateQueries({ queryKey: ['projects', ws] })
		},
	})
	const url = opened ?? pullRequestUrl
	return (
		<div className="grid gap-2" data-v7="build-setup">
			{url && <PullRequestLink url={url} />}
			{can && (
				<span className="flex flex-wrap items-center gap-2">
					<Button variant="outline" size="sm" disabled={open.isPending} onClick={() => open.mutate()}>
						{url ? 'Open it again' : 'Open the pull request'}
					</Button>
					<Button variant="ghost" size="sm" onClick={() => setShow((x) => !x)}>
						{show ? 'Hide the file' : 'Show the file'}
					</Button>
				</span>
			)}
			<FormError>{open.error?.message}</FormError>
			{show && can && file.isError && <FormError>{file.error.message}</FormError>}
			{show && can && file.data && (
				<div>
					<p className="text-note text-ink-3">
						Added to the repository as <code className="font-mono text-mono">{file.data.path}</code>
					</p>
					<pre className="mt-1 max-h-80 overflow-auto rounded-9 bg-sunken p-3 font-mono text-mono">
						{file.data.content}
					</pre>
				</div>
			)}
		</div>
	)
}

/** The Code & build line: where it builds, Change, and what each choice asks. */
export function WhereItBuilds({
	ws,
	projectId,
	where,
	pullRequestUrl,
	can,
}: {
	ws: string
	projectId: string
	where: BuildWhere
	pullRequestUrl?: string | null
	can: boolean
}) {
	const qc = useQueryClient()
	const [ask, setAsk] = useState(false)
	const github = where === 'github'
	const change = async () => {
		await api(`${base(ws, projectId)}/build-where`, {
			method: 'PUT',
			body: { where: github ? 'server' : 'github' },
		})
		await qc.invalidateQueries({ queryKey: ['projects', ws] })
	}
	return (
		<span className="grid min-w-0 gap-2">
			<span className="flex min-w-0 items-center gap-3">
				<span className="font-medium">{github ? 'On GitHub' : 'On this server'}</span>
				{can && (
					<button
						type="button"
						aria-label="Change Where it builds"
						className="shrink-0 text-note font-medium text-brand underline-offset-3 hover:underline"
						onClick={() => setAsk(true)}
					>
						Change
					</button>
				)}
			</span>
			{github && <BuildSetUp ws={ws} projectId={projectId} pullRequestUrl={pullRequestUrl} can={can} />}
			<Confirm7
				open={ask}
				onOpenChange={setAsk}
				title={github ? 'Build on this server again?' : 'Build on GitHub?'}
				desc={
					github
						? 'The key GitHub uses to deploy is revoked, so the workflow in the repository can no longer deploy. Its parts get their earlier image back and build on this server again. The workflow file stays in the repository: remove it there so GitHub stops building.'
						: 'Its parts will pull images that GitHub builds, and this server stops building them. Nothing changes until the workflow is added to the repository and merged.'
				}
				action={github ? 'Build on this server' : 'Build on GitHub'}
				onConfirm={change}
			/>
		</span>
	)
}
