// Service settings, Source (design 8): an image from a registry or a build
// from Git, side by side, one of them active. Switching changes nothing
// until the next deploy and then offers one; the Git source names the
// repository, the Dockerfile and folder, the paths whose changes deploy,
// build arguments (and secret ones, by variable name) and whether going
// live waits for GitHub checks.

import { useQuery } from '@tanstack/react-query'
import { type ReactNode, useState } from 'react'
import { toast } from 'sonner'
import { type GitSource, repositoriesQuery, type Service } from '@/api/apps'
import { api } from '@/api/client'
import { FormError } from '@/auth/layout'
import { RepoPicker } from '@/components/RepoPicker'
import { Section } from '@/components/section'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'
import { cn } from '@/lib/utils'
import { Field, Rows } from '@/routes/apps/part/settings/words'
import { useRefreshService, wsPath } from '@/routes/services/queries'
import { useCurrentWorkspace } from '@/workspace'

type Kind = 'registry' | 'git'

const LABEL: Record<Kind, string> = { registry: 'Image from a registry', git: 'Build from Git' }

/** The Source section: which source is active, and the Git source. registry is the registry image's own panel. */
export function SourceSection({ s, badge, registry }: { s: Service; badge: ReactNode; registry: ReactNode }) {
	const w = useCurrentWorkspace()
	const refresh = useRefreshService()
	const active: Kind = s.source?.active ?? 'registry'
	const [view, setView] = useState<Kind>(active)
	const [switched, setSwitched] = useState<Kind | null>(null)
	const [error, setError] = useState('')
	const [busy, setBusy] = useState(false)
	const git = s.source?.git ?? {}

	const pick = async (k: Kind) => {
		setView(k)
		setError('')
		if (k === active || (k === 'git' && !git.repoId)) return
		setBusy(true)
		try {
			await api(`${wsPath(w.id)}/services/${s.id}/source/active`, { method: 'PUT', body: { to: k } })
			await refresh(w.id, s.id, s.environmentId)
			setSwitched(k)
		} catch (e) {
			setError((e as Error).message)
			setView(active)
		} finally {
			setBusy(false)
		}
	}
	// The Dockerfile is not on the branch: build without one, with Railpack.
	const noDockerfile = /Dockerfile/.test(error) && /not found|no file/i.test(error)
	const switchToRailpack = async () => {
		setBusy(true)
		setError('')
		try {
			await api(`${wsPath(w.id)}/services/${s.id}/source`, {
				method: 'PUT',
				body: { git: { ...git, builder: 'railpack' } },
			})
			await api(`${wsPath(w.id)}/services/${s.id}/source/active`, { method: 'PUT', body: { to: 'git' } })
			await refresh(w.id, s.id, s.environmentId)
			setView('git')
			setSwitched('git')
		} catch (e) {
			setError((e as Error).message)
		} finally {
			setBusy(false)
		}
	}
	const deployNow = async () => {
		try {
			await api(`${wsPath(w.id)}/services/${s.id}/deploy`, { method: 'POST', body: {} })
			setSwitched(null)
			toast.success(`Deploying ${s.name}.`)
		} catch (e) {
			setError((e as Error).message)
		}
	}

	return (
		<>
			<Section
				id="set-source"
				title="Source"
				badge={badge}
				hint="Where the next deploy's image comes from. Each source keeps its own settings, so switching back loses nothing."
			>
				<fieldset className="flex flex-wrap gap-2" disabled={busy}>
					<legend className="sr-only">Source</legend>
					{(['registry', 'git'] as Kind[]).map((k) => (
						<label
							key={k}
							className={cn(
								'flex cursor-pointer items-center gap-2 rounded-md border px-3 py-1.5 text-ui',
								view === k && 'border-foreground/40 bg-fill-2 font-medium',
							)}
						>
							<input
								type="radio"
								name="source"
								className="accent-foreground"
								checked={view === k}
								onChange={() => pick(k)}
							/>
							{LABEL[k]}
							{active === k && <span className="text-tag text-ink-3">(in use)</span>}
						</label>
					))}
				</fieldset>
				{s.sourceAccessLost && (
					<Alert variant="destructive" className="mt-3">
						<AlertTitle>GitHub access was removed</AlertTitle>
						<AlertDescription>
							Stackstead can no longer read {git.fullName ?? 'the repository'}, so pushes do not deploy. Add
							the repository back to the app on GitHub, or switch to an image from a registry.
						</AlertDescription>
					</Alert>
				)}
				{switched && (
					<div
						role="status"
						aria-label="Source switched"
						className="mt-3 flex flex-wrap items-center justify-between gap-3 rounded-md border bg-sunken px-3 py-2 text-ui"
					>
						<span>
							{s.name} now uses {LABEL[switched].toLowerCase()}. Nothing changes until the next deploy; the
							version running keeps running.
						</span>
						<Button size="sm" onClick={deployNow}>
							Deploy now
						</Button>
					</div>
				)}
				{view === 'git' && !git.repoId && (
					<p className="mt-3 text-note text-ink-3">
						Choose the repository and save it below, then switch to building from Git.
					</p>
				)}
				<FormError>{error}</FormError>
				{noDockerfile && (
					<div className="mt-2 flex flex-wrap items-center gap-2 text-ui">
						<span className="text-ink-3">Railpack can work out how to build it from its files instead.</span>
						<Button size="sm" variant="outline" disabled={busy} onClick={switchToRailpack}>
							Build without a Dockerfile (Railpack)
						</Button>
					</div>
				)}
			</Section>
			{view === 'registry' ? (
				registry
			) : (
				<GitPanel
					key={git.builder ?? ''}
					s={s}
					git={git}
					inUse={active === 'git'}
					onUsed={() => setSwitched('git')}
				/>
			)}
		</>
	)
}

const lines = (t: string) =>
	t
		.split('\n')
		.map((l) => l.trim())
		.filter(Boolean)

function GitPanel({
	s,
	git,
	inUse,
	onUsed,
}: {
	s: Service
	git: GitSource
	inUse: boolean
	onUsed: () => void
}) {
	const w = useCurrentWorkspace()
	const refresh = useRefreshService()
	const repos = useQuery(repositoriesQuery(w.id))
	const [repoId, setRepoId] = useState(git.repoId ? String(git.repoId) : '')
	const [dockerfile, setDockerfile] = useState(git.dockerfile ?? 'Dockerfile')
	const [target, setTarget] = useState(git.target ?? '')
	const [context, setContext] = useState(git.context ?? '.')
	const [watch, setWatch] = useState((git.watchPaths ?? []).join('\n'))
	const [args, setArgs] = useState(
		Object.entries(git.buildArgs ?? {})
			.map(([k, v]) => `${k}=${v}`)
			.join('\n'),
	)
	const [secretArgs, setSecretArgs] = useState((git.secretBuildArgs ?? []).join(', '))
	const [wait, setWait] = useState(git.waitForChecks !== false)
	const [railpack, setRailpack] = useState(git.builder === 'railpack')
	const [error, setError] = useState('')
	const [busy, setBusy] = useState(false)

	const save = async () => {
		const repo = repos.data?.find((r) => String(r.repoId) === repoId)
		setBusy(true)
		setError('')
		try {
			await api(`${wsPath(w.id)}/services/${s.id}/source`, {
				method: 'PUT',
				body: {
					git: {
						installationId: repo?.installationId ?? git.installationId,
						repoId: Number(repoId),
						fullName: repo?.fullName ?? git.fullName,
						dockerfile: dockerfile.trim(),
						target: target.trim(),
						context: context.trim(),
						watchPaths: lines(watch),
						builder: railpack ? 'railpack' : '',
						buildArgs: Object.fromEntries(
							lines(args).map((l) => {
								const i = l.indexOf('=')
								return i < 0 ? [l, ''] : [l.slice(0, i).trim(), l.slice(i + 1)]
							}),
						),
						secretBuildArgs: secretArgs
							.split(',')
							.map((n) => n.trim())
							.filter(Boolean),
						waitForChecks: wait,
					},
				},
			})
			// Saving the Git source while Build from Git is chosen means using it (#422).
			if (!inUse) {
				await api(`${wsPath(w.id)}/services/${s.id}/source/active`, { method: 'PUT', body: { to: 'git' } })
				onUsed()
			}
			await refresh(w.id, s.id, s.environmentId)
			toast.success(
				inUse
					? 'Saved the Git source. It is used from the next deploy.'
					: `Saved. ${s.name} now builds from Git; nothing changes until the next deploy.`,
			)
		} catch (e) {
			setError((e as Error).message)
		} finally {
			setBusy(false)
		}
	}

	return (
		<Section
			title="Build from Git"
			hint="Pushes to the branch this environment follows build the image on the server, then deploy it."
			action={
				<Button size="sm" disabled={busy || !repoId} onClick={save}>
					Save the Git source
				</Button>
			}
		>
			<Rows>
				<Field label="Repository" help="From the GitHub accounts added in Settings, GitHub.">
					<RepoPicker
						label="Search"
						repos={repos.data ?? []}
						value={`${repos.data?.find((r) => String(r.repoId) === repoId)?.installationId ?? git.installationId}:${repoId}`}
						onChange={(r) => setRepoId(String(r.repoId))}
					/>
				</Field>
				<Field
					label="How to build"
					help="Railpack works out how to build an app from its files: Node, Python, Go, PHP, Ruby, Java and more."
				>
					<fieldset className="flex flex-wrap gap-3 text-ui">
						<legend className="sr-only">How to build</legend>
						<label className="inline-flex items-center gap-1.5">
							<input
								type="radio"
								name="git-builder"
								checked={!railpack}
								onChange={() => setRailpack(false)}
							/>
							With the Dockerfile
						</label>
						<label className="inline-flex items-center gap-1.5">
							<input type="radio" name="git-builder" checked={railpack} onChange={() => setRailpack(true)} />
							Without a Dockerfile (Railpack)
						</label>
					</fieldset>
				</Field>
				{!railpack && (
					<Field label="Dockerfile" htmlFor="git-dockerfile" help="Its path in the repository.">
						<Input
							id="git-dockerfile"
							className="h-8 font-mono text-note"
							value={dockerfile}
							onChange={(e) => setDockerfile(e.target.value)}
						/>
					</Field>
				)}
				{!railpack && (
					<Field
						label="Stage"
						htmlFor="git-target"
						help="The stage this part builds (FROM … AS worker). Empty builds the last one."
					>
						<Input
							id="git-target"
							className="h-8 font-mono text-note"
							value={target}
							placeholder="the last stage"
							onChange={(e) => setTarget(e.target.value)}
						/>
					</Field>
				)}
				<Field
					label="Build folder"
					htmlFor="git-context"
					help="What the build sees; . is the whole repository."
				>
					<Input
						id="git-context"
						className="h-8 w-60 font-mono text-note"
						value={context}
						onChange={(e) => setContext(e.target.value)}
					/>
				</Field>
				<Field
					label="Watch paths"
					htmlFor="git-watch"
					help="One per line. A push deploys only when it changes a matching file, for example api/** or !api/docs/**. Empty: every push."
				>
					<Textarea
						id="git-watch"
						className="min-h-16 font-mono text-note"
						placeholder={'api/**\n!api/docs/**'}
						value={watch}
						onChange={(e) => setWatch(e.target.value)}
					/>
				</Field>
				<Field
					label="Build arguments"
					htmlFor="git-args"
					help="One per line, NAME=value. They stay in the image's history: never put secrets here."
				>
					<Textarea
						id="git-args"
						className="min-h-16 font-mono text-note"
						placeholder="NODE_ENV=production"
						value={args}
						onChange={(e) => setArgs(e.target.value)}
					/>
				</Field>
				<Field
					label="Secret build arguments"
					htmlFor="git-secrets"
					help="Names of this service's secret variables, separated by commas. The build reads them as secrets; they never reach the image."
				>
					<Input
						id="git-secrets"
						className="h-8 font-mono text-note"
						placeholder="NPM_TOKEN"
						value={secretArgs}
						onChange={(e) => setSecretArgs(e.target.value)}
					/>
				</Field>
				<Field
					label="GitHub checks"
					help="When the repository has checks, the image builds at once and goes live once they pass."
				>
					<span className="inline-flex items-center gap-2 text-ui">
						<Switch
							checked={wait}
							onCheckedChange={setWait}
							id="git-wait"
							aria-label="Wait for GitHub checks before going live"
						/>
						<label htmlFor="git-wait">Wait for GitHub checks before going live</label>
					</span>
				</Field>
			</Rows>
			<FormError>{error}</FormError>
		</Section>
	)
}
