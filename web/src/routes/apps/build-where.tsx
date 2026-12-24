// Build on GitHub (#1800): where an app builds. The words and small pieces the
// pages share: the line in Code & build, the set-up (the workflow as a pull
// request, and a look at the file first), and "Built on GitHub, run N" on a deploy.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { type ReactNode, useState } from 'react'
import { api } from '@/api/client'
import { FormError } from '@/auth/layout'
import { Confirm } from '@/components/confirm'
import { Button } from '@/components/ui/button'

export type BuildWhere = 'github' | 'server'

const base = (ws: string, project: string) => `/api/v1/workspaces/${ws}/projects/${project}`

/** A link is only made of an address on GitHub; anything else is shown as plain text. */
const onGitHubAddress = (url?: string | null): url is string => !!url && /^https:\/\/github\.com\//.test(url)

/** The pull request's number, from its address; null when it has none. */
export function pullNumber(url?: string | null): string | null {
	return url?.match(/\/pull\/(\d+)/)?.[1] ?? null
}

/** The run's number, from the run's address; null when it has none. */
export function runNumber(url?: string | null): string | null {
	return url?.match(/\/runs\/(\d+)/)?.[1] ?? null
}

/** "Built on GitHub, run 1234", the run a link when the deploy knows it. Nothing for any other deploy. */
export function BuiltOnGitHub({ builtOn, ciRun }: { builtOn?: string; ciRun?: string }) {
	if (builtOn !== 'github') return null
	const n = runNumber(ciRun)
	const words = n ? `Built on GitHub, run ${n}` : 'Built on GitHub'
	return onGitHubAddress(ciRun) ? (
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

/** The link to the pull request that adds the workflow. */
export function PullRequestLink({ url }: { url: string }) {
	const n = pullNumber(url)
	const words = n ? `Pull request #${n}` : 'Pull request'
	if (!onGitHubAddress(url)) return <span>{words}</span>
	return (
		<a href={url} target="_blank" rel="noreferrer" className="text-brand underline-offset-3 hover:underline">
			{words}
		</a>
	)
}

type Preview = { path: string; content: string }

/** What the set-up answer says when the workflow is on the branch already (#1907). */
export function workflowThere(r: {
	baseBranch?: string
	branch?: string
	repo?: string
	workflowPath?: string
}) {
	const branch = r.baseBranch ?? r.branch ?? 'the branch'
	const file = r.workflowPath?.split('/').pop()
	return {
		branch,
		url: r.repo && file ? `https://github.com/${r.repo}/actions/workflows/${file}` : undefined,
	}
}

/**
 * No pull request is opened when the workflow is on the branch already: the
 * first build starts from GitHub, with a push or by running the workflow.
 */
export function WorkflowThere({ branch, url }: { branch: string; url?: string }) {
	return (
		<>
			The workflow is already on {branch}. Push to {branch}, or run the Stackstead workflow on GitHub, and the
			first deploy starts.
			{url && (
				<>
					{' '}
					<a href={url} target="_blank" rel="noreferrer" className="text-brand underline">
						Open the workflow on GitHub
					</a>
				</>
			)}
		</>
	)
}

/**
 * Setting Build on GitHub up: look at the file, and open the pull request that
 * adds it. Viewers see the pull request's link and nothing to press.
 */
export function BuildSetUp({
	ws,
	projectId,
	pullRequestUrl,
	setUp,
	can,
	onChanged,
}: {
	ws: string
	projectId: string
	pullRequestUrl?: string | null
	/** The repository is linked for the workflow (the project's buildWorkflowSetUp). */
	setUp?: boolean
	can: boolean
	/** The page's own refresh, after any call that changes the app, whether it worked or not. */
	onChanged?: () => unknown
}) {
	const qc = useQueryClient()
	const [note, setNote] = useState<ReactNode>(null)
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
			api<{
				pullRequestUrl?: string
				unchanged?: boolean
				baseBranch?: string
				branch?: string
				repo?: string
				workflowPath?: string
			}>(`${base(ws, projectId)}/build/github`, { method: 'POST', body: {} }),
		onSuccess: (r) => {
			setOpened(r.pullRequestUrl ?? null)
			setNote(r.unchanged ? <WorkflowThere {...workflowThere(r)} /> : null)
		},
		onError: () => setNote(null),
		onSettled: () => {
			void qc.invalidateQueries({ queryKey: ['projects', ws] })
			void onChanged?.()
		},
	})
	const url = opened ?? pullRequestUrl
	return (
		<div className="grid gap-2" data-match="build-setup">
			{setUp && <p className="font-medium">The workflow is set up</p>}
			{url && <PullRequestLink url={url} />}
			{can && (
				<span className="flex flex-wrap items-center gap-2">
					{/* Set up, the file is what to look at; the pull request is the second thing. */}
					<Button variant={setUp ? 'outline' : 'ghost'} size="sm" onClick={() => setShow((x) => !x)}>
						{show ? 'Hide the file' : 'Show the file'}
					</Button>
					<Button
						variant={setUp ? 'ghost' : 'outline'}
						size="sm"
						disabled={open.isPending}
						onClick={() => open.mutate()}
					>
						{setUp ? 'Open the pull request again' : url ? 'Open it again' : 'Open the pull request'}
					</Button>
				</span>
			)}
			{note && <p className="text-note text-ink-3">{note}</p>}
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
	setUp,
	can,
	onChanged,
}: {
	ws: string
	projectId: string
	where: BuildWhere
	pullRequestUrl?: string | null
	setUp?: boolean
	can: boolean
	onChanged?: () => unknown
}) {
	const qc = useQueryClient()
	const [ask, setAsk] = useState(false)
	const github = where === 'github'
	const change = async () => {
		try {
			await api(`${base(ws, projectId)}/build-where`, {
				method: 'PUT',
				body: { where: github ? 'server' : 'github' },
			})
		} finally {
			await qc.invalidateQueries({ queryKey: ['projects', ws] })
			await onChanged?.()
		}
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
			{github && (
				<BuildSetUp
					ws={ws}
					projectId={projectId}
					pullRequestUrl={pullRequestUrl}
					setUp={setUp}
					can={can}
					onChanged={onChanged}
				/>
			)}
			<Confirm
				destructive={false}
				open={ask}
				onOpenChange={setAsk}
				title={github ? 'Build on this server again?' : 'Build on GitHub?'}
				desc={
					github ? (
						<>
							<p>
								Its parts get their earlier image back, and a push builds on this server again. The workflow
								file stays in the repository: remove it there so GitHub stops building.
							</p>
							{pullRequestUrl && <p className="mt-2">Close the pull request on GitHub too.</p>}
						</>
					) : (
						<p>
							From now, a push no longer builds here. Nothing new deploys until the workflow is merged and has
							run once.
						</p>
					)
				}
				action={github ? 'Build on this server' : 'Build on GitHub'}
				onConfirm={change}
			/>
		</span>
	)
}
