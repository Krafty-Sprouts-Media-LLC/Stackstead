// Where app comes from (#885): the panel opened from Settings, Code & build,
// rebuilt to the v6 settings layout. One column: the source (its GitHub
// repository, or a ready-made image with its image, tag and registry login),
// then how a repository is built, then Save at the bottom. Nothing changes
// until Save; the next deploy uses the source Save leaves in place.

import { useQuery } from '@tanstack/react-query'
import { type ReactNode, useState } from 'react'
import { toast } from 'sonner'
import {
	type GitSource,
	type PushedImage,
	pushedImagesQuery,
	repositoriesQuery,
	type Service,
} from '@/api/apps'
import { api } from '@/api/client'
import { FormError } from '@/auth/layout'
import { matchRepos } from '@/components/RepoPicker'
import { Section } from '@/components/section'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'
import { cn } from '@/lib/utils'
import { versionLabel } from '@/lib/version'
import { useRefreshService, wsPath } from '@/routes/services/queries'
import { useCurrentWorkspace } from '@/workspace'

type Kind = 'registry' | 'git'

/** The two sources, in the words the drawing uses. */
const LABEL: Record<Kind, string> = { git: 'Its GitHub repository', registry: 'A ready-made image' }

const lines = (t: string) =>
	t
		.split('\n')
		.map((l) => l.trim())
		.filter(Boolean)

/** "tags v3 and latest", "tag latest and others": what a workflow pushes. */
function pushedTags(p: PushedImage): string {
	const tags = p.tags ?? []
	if (tags.length === 0) return p.otherTags ? 'tags it works out when it runs' : 'no tag named'
	const named = tags.length === 1 ? tags[0] : `${tags.slice(0, -1).join(', ')} and ${tags[tags.length - 1]}`
	return `${tags.length === 1 ? 'tag' : 'tags'} ${named}${p.otherTags ? ' and others' : ''}`
}

/** An image typed with its tag, name:tag or name@sha256:…, split in two (#887). A registry port is not a tag. */
function splitTag(ref: string): [string, string] {
	const at = ref.indexOf('@')
	const name = at < 0 ? ref : ref.slice(0, at)
	const colon = name.lastIndexOf(':')
	const [image, tag] =
		colon > name.lastIndexOf('/') ? [name.slice(0, colon), name.slice(colon + 1)] : [name, '']
	return at < 0 ? [image, tag] : [image, `${tag || 'latest'}${ref.slice(at)}`]
}

/** A setting in one column: its label and help above the control. */
function Labelled({
	label,
	help,
	htmlFor,
	children,
}: {
	label: string
	help?: ReactNode
	htmlFor?: string
	children: ReactNode
}) {
	return (
		<div className="grid gap-1.5">
			<label htmlFor={htmlFor} className="text-ui font-medium">
				{label}
			</label>
			{help && <p className="text-note text-ink-3">{help}</p>}
			{children}
		</div>
	)
}

/** Where the app comes from, and how its repository is built. */
export function SourceSection({ s }: { s: Service }) {
	const w = useCurrentWorkspace()
	const refresh = useRefreshService()
	const repos = useQuery(repositoriesQuery(w.id))
	const active: Kind = s.source?.active ?? 'registry'
	const git: GitSource = s.source?.git ?? {}

	const [kind, setKind] = useState<Kind>(active)
	// Asked only while an image is chosen: it reads GitHub (#887).
	const pushed = useQuery({ ...pushedImagesQuery(w.id, s.id), enabled: kind === 'registry' })
	const [image, setImage] = useState(s.image ?? '')
	const [tag, setTag] = useState(s.tag ?? '')
	const [repoId, setRepoId] = useState(git.repoId ? String(git.repoId) : '')
	const [find, setFind] = useState('')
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
	// The source Save just switched to, so Deploy now can follow it (null after a deploy).
	const [saved, setSaved] = useState<Kind | null>(null)
	const [error, setError] = useState('')
	const [busy, setBusy] = useState(false)

	const ready = kind === 'registry' ? image.trim() !== '' : repoId !== ''
	// Deploy now waits for an image: a registry source with none set has nothing to deploy.
	const deployable = saved === 'git' || (saved === 'registry' && image.trim() !== '')

	const save = async (useRailpack = railpack) => {
		const repo = repos.data?.find((r) => String(r.repoId) === repoId)
		setBusy(true)
		setError('')
		setSaved(null)
		try {
			if (kind === 'registry') {
				await api(`${wsPath(w.id)}/services/${s.id}/settings`, {
					method: 'PATCH',
					body: { image: image.trim(), tag: tag.trim() },
				})
			} else {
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
							builder: useRailpack ? 'railpack' : '',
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
			}
			const changed = kind !== active
			if (changed) {
				await api(`${wsPath(w.id)}/services/${s.id}/source/active`, { method: 'PUT', body: { to: kind } })
			}
			await refresh(w.id, s.id, s.environmentId)
			if (changed) {
				setSaved(kind)
				toast.success(
					`Saved. ${s.name} now uses ${LABEL[kind].toLowerCase()}. Nothing changes until the next deploy.`,
				)
			} else {
				toast.success('Saved. It is used from the next deploy.')
			}
		} catch (e) {
			setError((e as Error).message)
		} finally {
			setBusy(false)
		}
	}

	// The Dockerfile is not on the branch: build without one, with Railpack.
	const noDockerfile = /Dockerfile/.test(error) && /not found|no file/i.test(error)
	const deployNow = async () => {
		try {
			await api(`${wsPath(w.id)}/services/${s.id}/deploy`, { method: 'POST', body: {} })
			setSaved(null)
			toast.success(`Deploying ${s.name}.`)
		} catch (e) {
			setError((e as Error).message)
		}
	}

	const shown = repos.data ? matchRepos(repos.data, find).slice(0, 50) : []

	return (
		<div className="grid gap-6">
			<Section
				id="set-source"
				title="Source"
				hint="Where the next deploy's image comes from. Each source keeps its own settings, so switching back loses nothing."
			>
				<fieldset className="grid gap-2" disabled={busy}>
					<legend className="sr-only">Source</legend>
					{(['git', 'registry'] as Kind[]).map((k) => (
						<label
							key={k}
							className={cn(
								'flex cursor-pointer items-center gap-2.5 rounded-md border px-3 py-2 text-ui',
								kind === k && 'border-foreground/40 bg-fill-2 font-medium',
							)}
						>
							<input
								type="radio"
								name="source"
								className="accent-foreground"
								checked={kind === k}
								onChange={() => setKind(k)}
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
			</Section>

			{kind === 'registry' ? (
				<Section title="Image" hint="The image this app runs. Save writes it, then the next deploy pulls it.">
					<div className="grid gap-4">
						<Labelled
							label="Image"
							htmlFor="src-image"
							help="Its name as the registry gives it, without the tag: nginx or louislam/uptime-kuma on Docker Hub, ghcr.io/owner/app on GitHub."
						>
							<Input
								id="src-image"
								className="h-8 font-mono text-note"
								value={image}
								onChange={(e) => setImage(e.target.value)}
								onBlur={() => {
									const [name, pasted] = splitTag(image.trim())
									if (pasted !== '') {
										setImage(name)
										setTag(pasted)
									}
								}}
							/>
							{pushed.data?.note && <p className="text-note text-ink-3">{pushed.data.note}</p>}
							{(pushed.data?.images.length ?? 0) > 0 && (
								<ul
									aria-label={`Images ${pushed.data?.repo || 'its repository'} pushes`}
									className="divide-y divide-line overflow-hidden rounded-lg bg-surface ring-1 ring-line"
								>
									{pushed.data?.images.map((p) => (
										<li key={`${p.workflow}:${p.image}`}>
											<button
												type="button"
												aria-pressed={image.trim() === p.image}
												className={cn(
													'grid w-full gap-0.5 px-3 py-2 text-left hover:bg-sunken/60',
													image.trim() === p.image && 'bg-sunken',
												)}
												onClick={() => {
													setImage(p.image)
													// Keep a version it pushes; else its first named tag.
													const tags = p.tags ?? []
													if (tags.length > 0 && !tags.includes(tag)) setTag(tags[0])
												}}
											>
												<span className="font-mono text-note">{p.image}</span>
												<span className="text-note text-ink-3">
													Pushed by {p.workflow}, {pushedTags(p)}
												</span>
											</button>
										</li>
									))}
								</ul>
							)}
						</Labelled>
						<Labelled
							label="Version (tag)"
							htmlFor="src-tag"
							help='A version you name, such as 1 or 2.3.1, changes only when you change it. "latest" moves whenever the publisher pushes.'
						>
							<Input
								id="src-tag"
								className="h-8 w-60 font-mono text-note"
								value={tag}
								onChange={(e) => setTag(e.target.value)}
							/>
							{tag.includes('@') && (
								<span className="ml-2 font-mono text-note text-ink-3" title={tag}>
									{versionLabel(tag)}
								</span>
							)}
						</Labelled>
						<Labelled
							label="Registry login"
							help="Only a private image needs one. A login saved for its registry in Settings, General is used by itself."
						>
							<p className="text-ui text-ink-3">Used automatically when one is saved for this registry.</p>
						</Labelled>
					</div>
				</Section>
			) : (
				<>
					<Section
						title="Repository"
						hint="From the GitHub accounts added in Settings, GitHub. Pushes to the branch this environment follows build it."
					>
						<div className="grid gap-2">
							<label htmlFor="src-find" className="text-ui font-medium">
								Find a repository
							</label>
							<Input
								id="src-find"
								value={find}
								onChange={(e) => setFind(e.target.value)}
								placeholder="Type part of a name"
								autoComplete="off"
							/>
							<ul
								className="max-h-72 divide-y divide-line overflow-auto rounded-lg bg-surface ring-1 ring-line"
								aria-label="Repositories"
							>
								{shown.map((r) => {
									const id = String(r.repoId)
									return (
										<li key={id}>
											<button
												type="button"
												aria-pressed={repoId === id}
												onClick={() => setRepoId(id)}
												className={cn(
													'grid w-full gap-0.5 px-3 py-2 text-left hover:bg-sunken/60',
													repoId === id && 'bg-sunken',
												)}
											>
												<span className="truncate text-ui font-medium">{r.fullName}</span>
												<span className="text-note text-ink-3">{r.defaultBranch}</span>
											</button>
										</li>
									)
								})}
								{shown.length === 0 && (
									<li className="px-3 py-3 text-ui text-ink-3">No repository matches “{find}”.</li>
								)}
							</ul>
						</div>
					</Section>

					<Section
						title="How it is built"
						hint="Railpack works out how to build an app from its files: Node, Python, Go, PHP, Ruby, Java and more."
					>
						<div className="grid gap-4">
							<fieldset className="grid gap-2 text-ui">
								<legend className="mb-1.5 font-medium">How to build</legend>
								<label className="inline-flex items-center gap-2">
									<input
										type="radio"
										name="git-builder"
										checked={!railpack}
										onChange={() => setRailpack(false)}
									/>
									With the Dockerfile
								</label>
								<label className="inline-flex items-center gap-2">
									<input
										type="radio"
										name="git-builder"
										checked={railpack}
										onChange={() => setRailpack(true)}
									/>
									Without a Dockerfile (Railpack)
								</label>
							</fieldset>
							{!railpack && (
								<Labelled label="Dockerfile" htmlFor="git-dockerfile" help="Its path in the repository.">
									<Input
										id="git-dockerfile"
										className="h-8 font-mono text-note"
										value={dockerfile}
										onChange={(e) => setDockerfile(e.target.value)}
									/>
								</Labelled>
							)}
							{!railpack && (
								<Labelled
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
								</Labelled>
							)}
							<Labelled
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
							</Labelled>
							<Labelled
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
							</Labelled>
							<Labelled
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
							</Labelled>
							<Labelled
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
							</Labelled>
							<div className="grid gap-1.5">
								<span className="text-ui font-medium">GitHub checks</span>
								<p className="text-note text-ink-3">
									When the repository has checks, the image builds at once and goes live once they pass.
								</p>
								<span className="inline-flex items-center gap-2 text-ui">
									<Switch
										checked={wait}
										onCheckedChange={setWait}
										id="git-wait"
										aria-label="Wait for GitHub checks before going live"
									/>
									<label htmlFor="git-wait">Wait for GitHub checks before going live</label>
								</span>
							</div>
						</div>
					</Section>
				</>
			)}

			<div className="grid gap-3">
				{saved && (
					<div
						role="status"
						aria-label="Source switched"
						className="flex flex-wrap items-center justify-between gap-3 rounded-md border bg-sunken px-3 py-2 text-ui"
					>
						<span>
							{s.name} now uses {LABEL[saved].toLowerCase()}. Nothing changes until the next deploy; the
							version running keeps running.
						</span>
						{deployable && (
							<Button size="sm" onClick={deployNow}>
								Deploy now
							</Button>
						)}
					</div>
				)}
				{kind === 'git' && !repoId && <p className="text-note text-ink-3">Choose a repository, then Save.</p>}
				<FormError>{error}</FormError>
				{noDockerfile && (
					<div className="flex flex-wrap items-center gap-2 text-ui">
						<span className="text-ink-3">Railpack can work out how to build it from its files instead.</span>
						<Button
							size="sm"
							variant="outline"
							disabled={busy}
							onClick={() => {
								setRailpack(true)
								void save(true)
							}}
						>
							Build without a Dockerfile (Railpack)
						</Button>
					</div>
				)}
				<div className="flex justify-end">
					<Button disabled={busy || !ready} onClick={() => save()}>
						Save
					</Button>
				</div>
			</div>
		</div>
	)
}
