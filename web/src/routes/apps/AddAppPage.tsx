// Add an app, v10 (redesign/v10-refresh creation.js, creation.css), in three steps: Source, Configure
// and Deploy. How it reads and what it decides are in docs/superpowers/specs/2026-11-21-add-an-app-design.md. Step 1, Add an app: where its code is,
// then Reading it. Step 2, Add <name>: what it is, Left out the Stackstead way,
// where it runs, its address, its data, what it needs and Decided for you,
// with a Summary beside them holding its name and Deploy. Every field starts
// filled; the person changes only what they want different. The first deploy
// follows on the same page (AddAppDeploy.tsx).
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { CheckIcon } from 'lucide-react'
import { useEffect, useState } from 'react'
import { type Repository, repositoriesQuery } from '@/api/apps'
import { type Policy, policiesQuery, type Storage, storagesQuery } from '@/api/backups'
import { api } from '@/api/client'
import type { AppSource, Server } from '@/api/types'
import { FormError } from '@/auth/layout'
import { Pick } from '@/components/confirm'
import { Empty } from '@/components/empty'
import { FindBox } from '@/components/find-box'
import { Glyph, type GlyphName } from '@/components/glyph'
import { InfoHint } from '@/components/hint'
import { Go } from '@/components/link'
import { Panel } from '@/components/panel'
import { matchRepos } from '@/components/RepoPicker'
import { noAutofill, SecretInput } from '@/components/secret-input'
import { Seg } from '@/components/seg'
import { Tag } from '@/components/tag'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Spinner } from '@/components/ui/spinner'
import { Switch } from '@/components/ui/switch'
import { cn } from '@/lib/utils'
import { Deploying, useFirstDeploy } from '@/routes/apps/AddAppDeploy'
import { isException, LeftOutCard, PartRow, ProfiledCard, plain } from '@/routes/apps/AddAppParts'
import {
	AddAppSource,
	fileName,
	fileValue,
	imageTag,
	SourceFiles,
	type SourceRead,
} from '@/routes/apps/AddAppSource'
import {
	canGive,
	ceilingMb,
	largestCeiling,
	needMb,
	type Part,
	type Proposal,
	proposalQuery,
	type ServerFit,
	size,
	type Var,
} from '@/routes/apps/add-app-queries'
import { LetterMark } from '@/routes/apps/app-header'
import { BuildSetUp } from '@/routes/apps/build-where'
import { waitForImports } from '@/routes/apps/import-wait'
import { joinCommand, splitCommand } from '@/routes/apps/part/settings/Behaviour'
import { localTime, scheduleWords } from '@/routes/backups/shared'
import { secs } from '@/routes/deployments/model'
import { serversQuery } from '@/routes/servers/queries'
import { atLeast, useCurrentWorkspace } from '@/workspace'

/** What making the app returns (app.create). */
type Made = {
	projectId: string
	groupId: string
	databaseIds: string[]
	/**
	 * The databases held while Stackstead looks on the server for data an
	 * earlier run left, linked or not (#1704): databaseIds leaves out those an
	 * app part links to, which the group deploy starts.
	 */
	looking?: string[]
	services: Record<string, string>
}

/** A link styled as a small outline button. */
const LINK_BUTTON =
	'inline-flex h-8 items-center rounded-lg border border-line-strong bg-surface px-3 text-ui font-medium hover:bg-sunken'

/** A text button, underlined like the drawing's .ulink. */
const ULINK =
	'text-ink-2 underline decoration-line-strong underline-offset-3 hover:text-ink hover:decoration-current'

/** A field as the drawing draws it (the v7 drawing .input): 36px, an inset outline, 9px corners. */
const FIELD =
	'h-9 w-full min-w-0 rounded-9 bg-surface px-2.75 text-ink shadow-edge transition-input outline-none placeholder:text-ink-3 focus:shadow-focus'

/** Code inside a line (the v7 drawing code). */
export const CODE = 'rounded-5 bg-fill px-1.25 py-px font-mono text-mono'

/** The three sources that stay on the page. Dokploy opens the move instead. */
type SourceChoice = 'github' | AppSource['kind']

const SOURCES: [SourceChoice | 'dokploy', string, GlyphName][] = [
	['github', 'GitHub', 'github'],
	['image', 'Docker image', 'box'],
	['compose', 'Compose', 'layers'],
	['dokploy', 'Dokploy', 'download'],
]

/** A block of the page (redesign/v10-refresh creation.css .surface10). */
const BLOCK = '@container rounded-card border border-line-strong bg-surface shadow-panel max-page:rounded-13'

/** The page. server is the server to prefer, when the person came from one. */
export function AddAppPage({ server }: { server?: string }) {
	const w = useCurrentWorkspace()
	const repos = useQuery(repositoriesQuery(w.id))
	const servers = useQuery(serversQuery(w.id))
	const [repo, setRepo] = useState<Repository | null>(null)
	const [kind, setKind] = useState<SourceChoice>('github')
	const [read, setRead] = useState<SourceRead>()
	const [draft, setDraft] = useState<{ source?: AppSource; name: string }>()
	if (!atLeast(w.role, 'admin'))
		return (
			<Page>
				<Empty
					title="Only owners and admins add apps"
					text={`Adding an app makes a project and the databases Stackstead runs. Ask an owner or admin of ${w.name}.`}
				/>
			</Page>
		)
	if (servers.isPending)
		return (
			<Page>
				<Spinner />
			</Page>
		)
	if ((servers.data?.length ?? 0) === 0)
		return (
			<Page>
				<Empty
					title="Add a server first"
					text="An app needs somewhere to run. One command, and a server joins in about a minute."
					action={
						<Go href={`/${w.id}/new/server`} className={LINK_BUTTON}>
							Add a server
						</Go>
					}
				/>
			</Page>
		)
	// Came from a server (?server=): step 1 says which, as drawn (fromSrv).
	const from = server ? servers.data?.find((s) => s.id === server) : undefined
	const source = read?.proposal.source
	return (
		<Code
			repos={repos.data ?? []}
			loadingRepos={repos.isPending}
			repo={repo}
			onPick={setRepo}
			kind={kind}
			onKind={(next) => {
				if (next === kind) return
				setKind(next)
				setRepo(null)
				setRead(undefined)
				setDraft(undefined)
			}}
			read={!!read}
			sourceContent={
				read && source ? (
					<ChosenSource
						source={source}
						name={read.proposal.name}
						partCount={read.proposal.parts.length}
						onChange={() => setRead(undefined)}
					/>
				) : kind !== 'github' ? (
					<AddAppSource
						key={kind}
						ws={w.id}
						kind={kind}
						initial={draft?.source}
						initialName={draft?.name}
						onRead={(result, name) => {
							setRead(result)
							setDraft({ source: result.proposal.source, name })
						}}
					/>
				) : undefined
			}
			render={(code) =>
				read ? (
					<Choose
						proposal={read.proposal}
						servers={read.servers}
						takenNames={read.takenNames}
						prefer={server}
						code={code}
						onAnother={() => {
							setRead(undefined)
							setDraft(undefined)
						}}
					/>
				) : repo ? (
					<Proposed
						key={`${repo.installationId}:${repo.repoId}`}
						repo={repo}
						prefer={server}
						code={code}
						onAnother={() => setRepo(null)}
					/>
				) : (
					<Page from={from && <FromServer s={from} />} aside={<HowItGoes />}>
						{code}
					</Page>
				)
			}
		/>
	)
}

/** The source switch, followed by the chosen source or the GitHub repository picker. */
function Code({
	repos,
	loadingRepos,
	repo,
	onPick,
	kind,
	onKind,
	sourceContent,
	read,
	render,
}: {
	repos: Repository[]
	loadingRepos: boolean
	repo: Repository | null
	onPick: (r: Repository | null) => void
	kind: SourceChoice
	onKind: (kind: SourceChoice) => void
	sourceContent?: React.ReactNode
	/** An image or a Compose file was read: only what was chosen shows. */
	read: boolean
	render: (code: React.ReactNode) => React.ReactNode
}) {
	const w = useCurrentWorkspace()
	const navigate = useNavigate()
	const [q, setQ] = useState('')
	const shown = matchRepos(repos, q).slice(0, 50)
	const pick = (v: SourceChoice | 'dokploy') => {
		if (v === 'dokploy') return void navigate({ href: `/${w.id}/imports` })
		setQ('')
		onKind(v)
	}
	const chosen = !!repo || !!read
	return render(
		<section aria-label="Where its code is" data-match="code" className={cn(BLOCK, 'overflow-hidden')}>
			{!chosen && (
				// biome-ignore lint/a11y/useSemanticElements: toggle buttons, not form fields.
				<div
					role="group"
					aria-label="Where its code is"
					data-match="source-tabs"
					className="flex gap-7 overflow-x-auto border-b border-line px-6 [scrollbar-width:none] @max-row-xs:gap-4.5 @max-row-xs:px-4"
				>
					{SOURCES.map(([v, name, icon]) => (
						<button
							key={v}
							type="button"
							aria-pressed={kind === v}
							onClick={() => pick(v)}
							className="relative flex h-15 shrink-0 items-center gap-2 text-ui font-item text-ink-2 whitespace-nowrap hover:text-brand aria-pressed:text-brand aria-pressed:after:absolute aria-pressed:after:inset-x-0 aria-pressed:after:-bottom-px aria-pressed:after:h-0.75 aria-pressed:after:rounded-pill aria-pressed:after:bg-brand"
						>
							<Glyph name={icon} />
							{name}
							{v === 'dokploy' && <Glyph name="external" size="sm" className="text-ink-3" />}
						</button>
					))}
				</div>
			)}
			<div className={cn('px-6 @max-row-xs:px-4', chosen ? 'py-4' : 'py-5.5')}>
				{sourceContent ? (
					sourceContent
				) : loadingRepos ? (
					<div className="mt-3">
						<Spinner />
					</div>
				) : repos.length === 0 ? (
					<Empty
						title="Connect GitHub first"
						text="Stackstead reads your app from its repository. Connect GitHub in a new tab, share the repositories you want, then come back: this list fills in by itself."
						action={
							<a href={`/${w.id}/settings/github`} target="_blank" rel="noreferrer" className={LINK_BUTTON}>
								Connect GitHub
							</a>
						}
					/>
				) : repo ? (
					<p data-match="repo-chosen" className="flex min-h-10 items-center gap-3.5">
						<Glyph name="github" />
						<span className="min-w-0 flex-1">
							<b className="font-bold">{repo.fullName.split('/').pop()}</b>{' '}
							<span className="font-mono text-note text-ink-3">
								{repo.fullName}, {repo.defaultBranch}
							</span>
						</span>
						<button type="button" className={cn(ULINK, 'text-note')} onClick={() => onPick(null)}>
							Choose another
						</button>
					</p>
				) : (
					<>
						<FindBox
							id="repo-search"
							label="Repository"
							placeholder="Search repositories"
							className="w-full"
							tall
							value={q}
							onChange={setQ}
						/>
						<ul aria-label="Repositories" className="mt-1.5 flex flex-col">
							{shown.map((r) => {
								const [owner, name] = r.fullName.split('/')
								return (
									<li key={`${r.installationId}:${r.repoId}`} className="group flex flex-col">
										<button
											type="button"
											data-match="repo"
											onClick={() => onPick(r)}
											className="group/repo flex min-h-20 items-center gap-3.5 border-b border-line py-3 text-left"
										>
											<LetterMark name={name} className="size-10 rounded-11" />
											<span className="min-w-0 flex-1">
												<b className="block truncate text-base font-name tracking-tight group-hover/repo:text-brand">
													{name}
												</b>
												<span className="mt-0.5 block truncate text-note text-ink-3">{owner}</span>
											</span>
											{r.private && <Tag>Private</Tag>}
											<span className="flex items-center gap-1.5 text-note text-ink-2 @max-row-xs:hidden">
												<Glyph name="branch" size="sm" className="text-ink-3" />
												{r.defaultBranch}
											</span>
											<span
												aria-hidden
												className="inline-flex h-8.5 items-center gap-2 rounded-8 border border-line-strong px-3.5 text-more font-name shadow-xs group-hover/repo:border-brand group-hover/repo:bg-brand group-hover/repo:text-brand-ink @max-row-xs:hidden"
											>
												Import
												<Glyph name="arrow" size="sm" />
											</span>
										</button>
									</li>
								)
							})}
						</ul>
						{shown.length > 0 && (
							<p className="mt-4.5 flex flex-wrap items-center gap-1.75 text-more text-ink-2">
								<Glyph name="github" size="sm" className="text-ink-3" />
								Missing a repository?{' '}
								<a
									href={`/${w.id}/settings/github`}
									target="_blank"
									rel="noreferrer"
									className="font-jump text-brand hover:underline"
								>
									Manage GitHub access
								</a>
							</p>
						)}
						{shown.length === 0 && (
							<p data-match="repo-empty" className="py-9 text-center text-ink-3">
								No repository called “{q}”.{' '}
								<a href={`/${w.id}/settings/github`} target="_blank" rel="noreferrer" className={ULINK}>
									Share more on GitHub
								</a>
							</p>
						)}
					</>
				)}
			</div>
		</section>,
	)
}

/** A source that has been read, with a way back to its inputs. */
function ChosenSource({
	source,
	name,
	partCount,
	onChange,
}: {
	source: AppSource
	name: string
	partCount: number
	onChange: () => void
}) {
	const image = source.kind === 'image'
	return (
		<p className="flex min-h-10 items-center gap-3.5">
			<Glyph name={image ? 'box' : 'list'} />
			<span className="min-w-0 flex-1">
				<b className="font-bold">{name}</b>{' '}
				<span className="font-mono text-note text-ink-3">
					{image
						? source.image
						: `Pasted Compose file, ${partCount} ${partCount === 1 ? 'service' : 'services'}`}
				</span>
			</span>
			<button type="button" className={cn(ULINK, 'text-note')} onClick={onChange}>
				Change
			</button>
		</p>
	)
}

/**
 * The server the person came from, under step 1's lead (the v7 drawing fromSrv):
 * its vCPU and memory. Its free memory, as Where it runs counts it, comes with
 * the proposal once a repository is read, so it is said there.
 */
function FromServer({ s }: { s: Server }) {
	return (
		<p data-match="from" className="mt-2 text-note">
			<Glyph name="server" size="sm" className="inline text-brand" /> For{' '}
			<b className="font-semibold">{s.name}</b>: {s.cpuCount} vCPU,{' '}
			{size(Math.round(s.memTotalBytes / 2 ** 20))}.
		</p>
	)
}

/** A block's heading (redesign/v10-refresh .blockTitle10), with its icon and a muted count after it. */
function H2({
	children,
	sub,
	hint,
	icon,
}: {
	children: React.ReactNode
	sub?: React.ReactNode
	hint?: string
	icon?: GlyphName
}) {
	return (
		<h2 className="flex flex-wrap items-center gap-x-2.5 gap-y-0.5 text-base font-panel tracking-h2">
			{icon && <Glyph name={icon} className="shrink-0 text-brand" />}
			{children}
			{sub != null && ' '}
			{sub != null && (
				<span className="text-note font-normal tracking-normal text-ink-3 tabular-nums">{sub}</span>
			)}
			{hint && <InfoHint text={hint} />}
		</h2>
	)
}

/** A block of step 2 (redesign/v10-refresh .block10). */
function Sec({
	title,
	sub,
	hint,
	match,
	icon,
	children,
}: {
	title: React.ReactNode
	sub?: React.ReactNode
	hint?: string
	match?: string
	icon: GlyphName
	children: React.ReactNode
}) {
	return (
		<section
			aria-label={typeof title === 'string' ? title : undefined}
			data-match={match}
			className={cn(BLOCK, 'min-w-0 px-6 py-5.5 @max-row-xs:px-4 @max-row-xs:py-4')}
		>
			<H2 sub={sub} hint={hint} icon={icon}>
				{title}
			</H2>
			{children}
		</section>
	)
}

const STEPS = ['Source', 'Configure', 'Deploy']

/** Where you are of the three (redesign/v10-refresh .steps10). */
function Steps({ at }: { at: number }) {
	return (
		<ol
			aria-label="Steps"
			className="flex items-center text-more font-back text-ink-3 @max-row-xs/page:text-xs @max-row-xs/page:leading-4.5"
		>
			{STEPS.map((name, i) => (
				<li
					key={name}
					aria-current={i === at ? 'step' : undefined}
					data-match={i === at ? 'add-step' : undefined}
					className={cn(
						'flex items-center gap-2 @max-row-xs/page:gap-1.25 not-first:before:mr-2 not-first:before:ml-3 not-first:before:h-px not-first:before:w-7 not-first:before:bg-line-strong @max-row-xs/page:not-first:before:w-3',
						i <= at && 'text-brand',
					)}
				>
					<span
						aria-hidden
						className={cn(
							'grid size-6.5 place-items-center rounded-full border text-xs',
							i === at
								? 'border-brand bg-brand text-brand-ink'
								: i < at
									? 'border-transparent bg-brand-soft text-brand'
									: 'border-line-strong bg-surface',
						)}
					>
						{i < at ? <Glyph name="check" size="sm" /> : i + 1}
					</span>
					<span className="@max-row-xs/page:sr-only">{name}</span>
				</li>
			))}
		</ol>
	)
}

/** What the three steps do, beside the first (as Add a server says its own). */
function HowItGoes() {
	return (
		<Panel title="How it goes" className="pb-3">
			<ol className="grid gap-4 px-5.5 pb-3 text-more text-ink-2">
				{(
					[
						[
							'search',
							'Stackstead reads it',
							'Its parts, its databases, the memory and the variables it needs.',
						],
						['sliders', 'You check', 'Every line starts filled in. Change only what you want different.'],
						[
							'rocket',
							'It deploys',
							'Visitors reach it once it answers. Every push after that deploys by itself.',
						],
					] as const
				).map(([icon, title, text]) => (
					<li key={title} className="flex gap-3">
						<span
							aria-hidden
							className="grid size-8.25 shrink-0 place-items-center rounded-10 bg-brand-soft text-brand"
						>
							<Glyph name={icon} size="sm" />
						</span>
						<span>
							<b className="block font-name text-ink">{title}</b>
							{text}
						</span>
					</li>
				))}
			</ol>
		</Panel>
	)
}

/** The page: its heading, where you are, and the step with what stands beside it. */
function Page({
	title = 'Add an app',
	lead = 'Say where its code is. Stackstead reads it and fills in the rest.',
	step = 0,
	aside,
	from,
	children,
}: {
	title?: React.ReactNode
	lead?: string
	/** Which of the three steps this is. */
	step?: number
	/** The server the person came from, under the lead (step 1). */
	from?: React.ReactNode
	/** Beside the step: the Summary, or how it goes. */
	aside?: React.ReactNode
	children: React.ReactNode
}) {
	return (
		<div className="@container/page tracking-body">
			<header className="flex flex-wrap items-end justify-between gap-x-6 gap-y-4">
				<div className="min-w-0">
					<h1
						data-match="h1"
						className={cn(
							'text-page font-hello tracking-title8 max-page:text-page-s',
							typeof title !== 'string' && 'flex flex-wrap items-center gap-3',
						)}
					>
						{title}
					</h1>
					<p data-match="lead" className="mt-1.5 text-ink-2">
						{lead}
					</p>
					{from}
				</div>
				<Steps at={step} />
			</header>
			{aside ? (
				<div className="mt-6.5 grid min-w-0 grid-cols-setup items-start gap-5.5 @max-pair/page:grid-cols-1">
					<div className="grid min-w-0 gap-4">{children}</div>
					<aside aria-label="Summary" data-match="sum" className="min-w-0 side:sticky side:top-3">
						{aside}
					</aside>
				</div>
			) : (
				<div className="mt-6.5 min-w-0">{children}</div>
			)}
		</div>
	)
}

function Proposed({
	repo,
	prefer,
	code,
	onAnother,
}: {
	repo: Repository
	prefer?: string
	code: React.ReactNode
	onAnother: () => void
}) {
	const w = useCurrentWorkspace()
	// A Compose file the person picked to read instead (#1127).
	const [composeFile, setComposeFile] = useState('')
	// The file last read fine: a pick that cannot be read keeps it (#804).
	const [readFile, setReadFile] = useState('')
	const q = useQuery(proposalQuery(w.id, repo.installationId, repo.repoId, composeFile))
	const last = useQuery({
		...proposalQuery(w.id, repo.installationId, repo.repoId, readFile),
		enabled: false,
	})
	useEffect(() => {
		if (q.data) setReadFile(composeFile)
	}, [q.data, composeFile])
	// Reading the repository also brings its row up to date with GitHub (#1610):
	// the list shows it as it now is when the person goes back to it.
	const queries = useQueryClient()
	const read = !!q.data
	useEffect(() => {
		if (read) void queries.invalidateQueries({ queryKey: ['github', w.id, 'repositories'] })
	}, [read, queries, w.id])
	// While a picked file is read, or when it cannot be, the file read
	// before stays on the page with all the person changed (#1127 review).
	const pending = composeFile !== readFile && !q.data
	const data = q.data ?? (pending ? last.data : undefined)
	// A proposal already read stays, even if a later read fails (#804).
	if (!data)
		return (
			<Page lead="Reading the repository." aside={<HowItGoes />}>
				{code}
				<section aria-label="Reading" className={cn(BLOCK, 'px-6 py-5.5')}>
					{q.isError ? (
						<FormError>{(q.error as Error).message}</FormError>
					) : (
						<H2>
							<span className="inline-flex animate-spin text-brand">
								<Glyph name="spin" />
							</span>
							Reading {repo.fullName.split('/').pop()}
						</H2>
					)}
				</section>
			</Page>
		)
	// Picking again the file that could not be read reads it again.
	const pick = (f: string) => (f === composeFile && q.isError ? void q.refetch() : setComposeFile(f))
	return (
		<Choose
			proposal={data.proposal}
			servers={data.servers}
			takenNames={data.takenNames}
			onComposeFile={pick}
			reading={pending && q.isFetching ? composeFile : undefined}
			readError={pending && q.isError ? (q.error as Error).message : undefined}
			prefer={prefer}
			code={code}
			onAnother={onAnother}
		/>
	)
}

/**
 * The server cards show the room left after the app's limits, as the drawing says it. Room is
 * what the server really uses, measured (#2050); limits past it are said, not refused: they are
 * ceilings. largest is the part with the largest limit, which must fit in what the server can give.
 */
function fitText(s: ServerFit & { fits: boolean; tight: boolean }, need: number, largest?: Part) {
	const why =
		s.totalMb === 0
			? `Waiting: ${s.name} has not said yet how much memory it has.`
			: `Does not fit: ${largest?.name} may use up to ${size(largest?.memoryMb ?? 0)}, more than ${s.name} can give.`
	if (s.appsOff) return <span className="text-warn-ink">{s.why}</span>
	// A server not reporting says so first, whatever room it has (#1617).
	if (s.online === false) {
		return (
			<span className="text-warn-ink">
				Offline. {s.fits ? `Not chosen by itself: ${s.name} is not reporting.` : why}
			</span>
		)
	}
	if (s.fits && s.tight)
		return (
			<span className="text-warn-ink">
				Tight: its limits add up to {size(need)}, and {s.name} has {size(s.freeMb)} of room.
			</span>
		)
	return s.fits ? (
		<>
			<span className="text-ok-ink">Fits.</span> {size(s.freeMb - need)} left after
		</>
	) : (
		<span className="text-warn-ink">{why}</span>
	)
}

/**
 * The server an app starts on: the preferred one if it fits, else the first
 * that fits. An app built from Git skips servers with builds off while any
 * other server fits (#1032).
 */
export function pickFirstFit<
	T extends { id: string; fits: boolean; tight?: boolean; online?: boolean; buildsOff?: boolean },
>(fits: T[], builds: boolean, prefer?: string): T | undefined {
	// A server that is not reporting is never picked by itself (#1617).
	const up = (s: T) => s.fits && s.online !== false
	const ok = (s: T) => up(s) && !(builds && s.buildsOff)
	// The server the person came from is kept, tight or not; else one with room comes first (#2050).
	return (
		(prefer ? fits.find((s) => ok(s) && s.id === prefer) : undefined) ??
		fits.find((s) => ok(s) && !s.tight) ??
		fits.find(ok) ??
		fits.find(up)
	)
}

function Choose({
	proposal,
	servers,
	takenNames = [],
	onComposeFile,
	reading,
	readError,
	prefer,
	code,
	onAnother,
}: {
	proposal: Proposal
	servers: ServerFit[]
	/** Names other apps' parts have, whose address this app's part cannot have (#1005). */
	takenNames?: string[]
	/** Reads the repository again with another of its Compose files (#1127). */
	onComposeFile?: (file: string) => void
	/** The Compose file being read instead, while it is. */
	reading?: string
	/** Why the Compose file last picked could not be read. */
	readError?: string
	prefer?: string
	code: React.ReactNode
	onAnother: () => void
}) {
	const w = useCurrentWorkspace()
	const [parts, setParts] = useState<Part[]>(proposal.parts)
	const [name, setName] = useState(proposal.name)
	const [values, setValues] = useState<Record<string, string>>({})
	const source = proposal.source
	const needFiles = proposal.needFiles ?? []
	const [files, setFiles] = useState<Record<string, string>>(
		source?.kind === 'compose' ? (source.files ?? {}) : {},
	)
	const missingFiles = needFiles.filter(({ path }) => !fileValue(files, path).trim())
	const firstFile = missingFiles[0]
	const [domain, setDomain] = useState('')
	// Registry watching for an image the server says it watches: on unless the person turns it off (#192).
	const [watching, setWatching] = useState(true)
	// The release step, as proposed; the person can change or clear it (#1195).
	const [release, setRelease] = useState(joinCommand(proposal.releaseStep ?? []))
	// Another Compose file read: its parts and release step are the new
	// file's; the name, the server and the values typed stay (#1127 review).
	const [readFrom, setReadFrom] = useState(proposal)
	if (readFrom !== proposal) {
		setReadFrom(proposal)
		setParts(proposal.parts)
		setRelease(joinCommand(proposal.releaseStep ?? []))
	}
	// Its address: Stackstead's own, the person's, or none (kept private).
	const [address, setAddress] = useState<'stackstead' | 'own' | 'none'>('stackstead')
	const ownDomain = address === 'own'
	// The part it goes to, once the person picks one of several (#2085).
	const [addressPart, setAddressPart] = useState('')
	const [showAll, setShowAll] = useState(false)
	// Variables every part sets the same are shared unless the person keeps them apart (#1088).
	const [unshared, setUnshared] = useState<Set<string>>(new Set())
	// The kept parts' limits, against each server's measured room (#2050): short of it is said, not
	// refused; every limit must still fit in what a server can give.
	const need = needMb(parts)
	const largest = largestCeiling(parts)
	const fits = servers.map((s) => ({
		...s,
		// An older control server sends no total: what it sent decides.
		fits:
			!s.appsOff && (s.totalMb === undefined ? s.fits : s.totalMb > 0 && canGive(s, largest?.memoryMb ?? 0)),
		tight: need > s.freeMb,
	}))
	// An app built from Git needs a server that builds (#1014), so it comes first (#1032).
	const builds = !source && parts.some((p) => p.kind === 'build')
	// Where it builds (#1800): On GitHub unless the person says otherwise, and
	// only for an app with a part built from its repository. A workflow cannot
	// build with Railpack, so such an app builds on the server.
	const [where, setWhere] = useState<'github' | 'server'>('github')
	const railpack = parts.filter((p) => p.kind === 'build' && p.builder === 'railpack').map((p) => p.name)
	const onGitHub = where === 'github' && builds && railpack.length === 0
	// On GitHub the server builds nothing, so one with builds off is fine.
	const firstFit = pickFirstFit(fits, builds && !onGitHub, prefer)
	const [server, setServer] = useState(firstFit?.id ?? '')
	useEffect(() => {
		if (!fits.find((s) => s.id === server)?.fits) setServer(firstFit?.id ?? '')
	}, [fits, server, firstFit])
	// A part built from the repository cannot be built where builds are off (#1014).
	const noBuilds = builds && !onGitHub ? fits.find((s) => s.id === server && s.buildsOff) : undefined
	const needs = proposal.variables.filter((v) => v.state === 'need')
	// Only a variable the file calls required stops the deploy while it is
	// empty (#895). Any other can be left empty from this page, and the app
	// starts without it (#803).
	// A profiled part's required variable is required once it is kept (#1278).
	const required = (v: Var) =>
		!!v.required ||
		(v.requiredFor ?? []).some((n) => parts.some((p) => p.name === n && p.kind !== 'left-out'))
	const blocks = (v: Var) => required(v) && !values[v.name]?.trim()
	const missing = needs.find(blocks)
	const left = needs.filter(blocks).length
	const emptied = needs.filter((v) => !required(v) && !values[v.name]?.trim())
	const change = (n: string, c: Partial<Part>) =>
		setParts((ps) => ps.map((p) => (p.name === n ? { ...p, ...c } : p)))
	// With no address nothing is public: the parts are made private.
	const sent = address === 'none' ? parts.map((p) => ({ ...p, public: false })) : parts
	// A part left out, or made a database, is not on the web, whatever it was found as (#1014).
	const onWeb = (p: Part) => p.public && p.kind !== 'left-out' && p.kind !== 'database'
	// The address goes to the part the person picks, else the one named web, as
	// the server decides an app's address, else the first (#2085).
	const webParts = sent.filter(onWeb)
	const web =
		webParts.find((p) => p.name === addressPart) ?? webParts.find((p) => p.name === 'web') ?? webParts[0]
	// Offered while the app parts are the ones that set it, as read: the
	// server shares it only then (#1088 review).
	const appParts = parts.filter((p) => p.kind === 'build' || p.kind === 'image').map((p) => p.name)
	const shareable = (proposal.shared ?? []).filter(
		(v) => v.parts.length === appParts.length && v.parts.every((n) => appParts.includes(n)),
	)
	// Whether the app still has a web part, as the person has edited the parts, to offer an address.
	const hasWeb = parts.some(onWeb)
	// A part on the web must say its port before anything is made.
	const noPort = sent.find((p) => onWeb(p) && p.kind === 'build' && !p.port)
	const needsImagePort = source?.kind === 'image' && proposal.needPort
	const portPart = needsImagePort ? parts.find((p) => p.kind === 'image') : undefined
	const missingImagePort =
		!!portPart &&
		(!Number.isInteger(portPart.port) || (portPart.port ?? 0) < 1 || (portPart.port ?? 0) > 65535)
	// The server says when nothing can be made (an image its registry could not be read for, or one
	// that keeps data in a folder Stackstead cannot keep): the same state create refuses on (#1925).
	const unmakable = proposal.canMake === false
	const [deploymentId, setDeploymentId] = useState<string | null>(null)
	// What is already done, so a step that fails (the domain, say) is tried
	// again on its own, without making the app twice.
	const [made, setMade] = useState<Made | null>(null)
	const [fromDokploy, setFromDokploy] = useState(false)
	const navigate = useNavigate()
	const [domainDone, setDomainDone] = useState(false)
	// While Stackstead looks on the server for data an earlier run left (#1683).
	const [looking, setLooking] = useState(false)
	// A successful switch to GitHub is remembered, so a retry does not repeat it.
	const [whereSet, setWhereSet] = useState(false)
	// The databases are deployed once, whatever is tried again after them.
	const [dbsDone, setDbsDone] = useState(false)
	// On GitHub the app is made and switched; the set-up is offered, nothing is deployed.
	const [whereDone, setWhereDone] = useState(false)
	const go = useMutation({
		mutationFn: async () => {
			let m = made
			if (!m) {
				m = await api<Made>(`/api/v1/workspaces/${w.id}/apps`, {
					method: 'POST',
					body: {
						...(source
							? { source: source.kind === 'compose' && needFiles.length ? { ...source, files } : source }
							: { repo: proposal.repo }),
						name,
						serverId: server,
						parts: sent,
						values,
						empty: emptied.map((v) => v.name),
						share: shareable.filter((v) => !unshared.has(v.name)).map((v) => v.name),
						releaseStep: splitCommand(release),
						...(source?.kind === 'image' && proposal.watch && !watching ? { watch: false } : {}),
					},
				})
				setMade(m)
			}
			const webId = web && m.services[web.name]
			if (ownDomain && domain.trim() && webId && !domainDone) {
				await api(`/api/v1/workspaces/${w.id}/services/${webId}/domains`, {
					method: 'POST',
					body: { host: domain.trim() },
				})
				setDomainDone(true)
			}
			// With its data coming from Dokploy nothing starts yet: pairing
			// shapes its databases after Dokploy's (user, database, version)
			// before their first start, the copy starts them, and the web and
			// worker parts start at the switch, so no job runs twice.
			if (fromDokploy) {
				navigate({ href: `/${w.id}/imports?into=${m.projectId}` })
				return
			}
			// Built on GitHub, it is switched before anything runs; a switch that
			// worked once is not made again on a retry.
			if (onGitHub && !whereSet) {
				try {
					await api(`/api/v1/workspaces/${w.id}/projects/${m.projectId}/build-where`, {
						method: 'PUT',
						body: { where: 'github' },
					})
				} catch (err) {
					// It was switched already (a reply that was lost): that is what was asked.
					if (!(err instanceof Error && /already builds on GitHub/.test(err.message))) throw err
				}
				setWhereSet(true)
			}
			// A database made from a Compose file is held stopped while Stackstead
			// looks for data an earlier run of the stack left: deploy after the look,
			// not into a refusal (#1683).
			const looked = m.looking ?? m.databaseIds
			if (looked.length > 0) {
				const dbs = looked.map((id) => ({
					id,
					name: Object.entries(m.services).find(([, sid]) => sid === id)?.[0] ?? 'the database',
				}))
				setLooking(true)
				try {
					const held = await waitForImports(w.id, dbs)
					if (held.length > 0) {
						throw new Error(
							`${held.join(' ')} Nothing was deployed. Open ${name} to import again, or remove the database.`,
						)
					}
				} finally {
					setLooking(false)
				}
			}
			// Databases first, each once; then the app's parts as one group.
			// Once each, even when a later step is tried again.
			if (!dbsDone) {
				for (const id of m.databaseIds) {
					await api(`/api/v1/workspaces/${w.id}/services/${id}/deploy`, { method: 'POST' })
				}
				setDbsDone(true)
			}
			// Built on GitHub, its parts have no image until the workflow has run:
			// the set-up is offered instead of a first deploy of them.
			if (onGitHub) {
				setWhereDone(true)
				return
			}
			const d = await api<{ deploymentId: string }>(`/api/v1/workspaces/${w.id}/groups/${m.groupId}/deploy`, {
				method: 'POST',
			})
			setDeploymentId(d.deploymentId)
		},
	})
	const projectId = made?.projectId ?? null
	const hasData = parts.some((p) => p.kind === 'database')
	// Folders an image keeps its data in: the server says so in what it found (`VOLUME` in the image) (#192).
	const folders = source?.kind === 'image' && proposal.found.some((f) => f.includes('`VOLUME` in the image'))
	// What the workspace's default policy really does with a new part (#1932).
	const policies = useQuery(policiesQuery(w.id))
	const storages = useQuery(storagesQuery(w.id))
	const backup = backupLine({
		policies: policies.data,
		storages: storages.data,
		image: source?.kind === 'image',
		hasData,
		folders,
		name,
	})
	// Left out, and kept anyway (an exception): both have a card under "Left out".
	// A service only in a Compose profile has its own list, to keep (#1278).
	const out = parts.filter((p) => !p.keepAs && (p.kind === 'left-out' || isException(p)))
	const profiled = parts.filter((p) => p.keepAs && (p.profiles ?? []).length > 0)
	// No app code found: the Railpack part, left out unless kept (#1707).
	const maybe = parts.filter((p) => p.keepAs && (p.profiles ?? []).length === 0)
	const kept = parts.filter((p) => p.kind !== 'left-out')
	const dbs = parts.filter((p) => p.kind === 'database').length
	const stillOut = parts.filter((p) => !p.keepAs && p.kind === 'left-out')
	// Keeping a profiled part keeps what it needs; letting one go lets go
	// the kept profiled parts that need it (#1278).
	const keepProfiled = (name: string, keep: boolean) =>
		setParts((ps) => {
			const on = new Set<string>()
			const walk = (n: string) => {
				if (on.has(n) || !ps.some((p) => p.name === n && p.keepAs)) return
				on.add(n)
				const next = keep
					? (ps.find((p) => p.name === n)?.needs ?? [])
					: ps.filter((p) => p.keepAs && p.needs?.includes(n)).map((p) => p.name)
				for (const d of next) walk(d)
			}
			walk(name)
			return ps.map((p) => {
				if (!on.has(p.name) || !p.keepAs) return p
				if (keep) return p.kind === 'left-out' ? { ...p, kind: p.keepAs, what: p.keepWhat ?? p.what } : p
				const was = proposal.parts.find((o) => o.name === p.name)
				return { ...p, kind: 'left-out' as const, what: was?.what ?? p.what }
			})
		})
	const todo = stillOut.length ? (proposal.todo ?? []) : []
	const chosen = fits.find((s) => s.id === server)
	// Some server has the room but none of them is reporting (#1617): say so with the numbers.
	// The control server's own machine is the only one, and takes no apps yet (#2505).
	const shut = fits.every((s) => s.appsOff) ? fits[0] : undefined
	const noneOnline = fits.some((s) => s.fits && s.online === false)
	// The server the person came with cannot fit the app, and another is chosen: say so (fromSrv).
	// When none fits, "No server fits" below says it all.
	const passed = prefer && chosen ? fits.find((s) => s.id === prefer && !s.fits) : undefined
	// Its Stackstead address on the chosen server, as it will be (#1005);
	// a name another app has gets another, so none is said then.
	const host =
		// A part on the web with no port gets no address (create makes it private).
		web?.port && chosen?.addressDomain && !takenNames.includes(web.name)
			? `${web.name}.${chosen.addressDomain}`
			: ''
	const liveAt = !web ? '' : ownDomain ? domain.trim() : host
	const progress = useFirstDeploy(deploymentId ?? '')
	if (whereDone && projectId)
		return (
			<Page
				step={2}
				title={
					<>
						<Glyph name="okc" size="lg" className="text-ok-ink" />
						{name} is made
					</>
				}
				lead="It builds on GitHub. Add the workflow to the repository and merge it, and the next push builds and deploys it. Its ready-made parts start with the first run of the workflow."
			>
				<BuildSetUp ws={w.id} projectId={projectId} can />
				<p className="mt-5">
					<Go href={`/${w.id}/apps/${projectId}`} className={LINK_BUTTON}>
						Open {name}
					</Go>
				</p>
			</Page>
		)
	if (deploymentId)
		return (
			<Page
				step={2}
				title={
					progress.done ? (
						<>
							<Glyph name="okc" size="lg" className="text-ok-ink" />
							{name} is live
						</>
					) : progress.failed ? (
						<>{name} did not deploy</>
					) : (
						<>Deploying {name}</>
					)
				}
				lead={
					progress.done
						? `${took(progress.d) ? `In ${took(progress.d)}, on` : 'On'} ${chosen?.name ?? 'its server'}.`
						: `On ${chosen?.name ?? 'its server'}. You can leave this page; it carries on.`
				}
			>
				<div className={cn(BLOCK, 'px-6 py-5.5')}>
					<Deploying
						id={deploymentId}
						name={name}
						projectId={projectId}
						progress={progress}
						todo={todo}
						address={liveAt}
						onAnother={onAnother}
						onStopped={() => {
							// Nothing of it is left: deploying again makes it anew.
							setDeploymentId(null)
							setMade(null)
							setDomainDone(false)
						}}
					/>
				</div>
			</Page>
		)
	const suggested = (n: string) => proposal.parts.find((p) => p.name === n)
	// Whether the chosen server can give p a limit of mb at all: a limit is a ceiling, not held (#2050).
	const room = (_p: Part) => (chosen ? (mb: number) => canGive(chosen, mb) : null)
	// What the button does while something is missing: take the person to it.
	const focus = (id: string) => document.getElementById(id)?.focus()
	const ready = !missing && !noPort && !firstFile && !missingImagePort && !unmakable && !!server
	const deploy = (
		<Button
			data-match="go"
			// A long variable name wraps inside the button, never past it (#803).
			className="mt-4 h-11 w-full rounded-11 py-0 text-center text-go break-words whitespace-normal"
			variant={ready ? 'default' : 'outline'}
			disabled={!server || go.isPending || kept.length === 0 || !!firstFile || missingImagePort || unmakable}
			onClick={() => {
				if (noPort) return focus(`port-${noPort.name}`)
				if (missing) return focus(`var-${missing.name}`)
				go.mutate()
			}}
		>
			{go.isPending ? (
				<Spinner />
			) : !server ? (
				shut ? (
					`Apps are not allowed on ${shut.name} yet`
				) : (
					'No server has room'
				)
			) : firstFile ? (
				`${fileName(firstFile.path)} still needs pasting`
			) : unmakable ? (
				'Nothing can be made from it yet'
			) : missingImagePort ? (
				'Give its port'
			) : noPort ? (
				`Say which port ${noPort.name} answers on`
			) : missing ? (
				// One name, or how many, so the button and the Summary say the same (#803).
				left === 1 ? (
					`${missing.name} still needs a value`
				) : (
					`${left} variables still need a value`
				)
			) : (
				<>
					<Glyph name="rocket" />
					{onGitHub ? `Add ${name}` : `Deploy ${name}`}
				</>
			)}
		</Button>
	)
	const rows: [string, string][] = [
		[
			'Parts',
			// "2, 1 run by Stackstead, nginx left out".
			`${kept.length}${dbs ? `, ${dbs} run by Stackstead` : ''}${stillOut.length ? `, ${stillOut.map((p) => p.name).join(', ')} left out` : ''}`,
		],
		[
			'Server',
			chosen ? `${chosen.name} · ${size(Math.max(0, chosen.freeMb - need))} left after` : 'None fits',
		],
		['Memory', `${size(ceilingMb(parts))} limits`],
		['Release step', release.trim() || 'None'],
		[
			'Address',
			web
				? ownDomain
					? domain.trim() || 'Your domain'
					: host || 'Its Stackstead address'
				: 'None, kept private',
		],
		[
			'Variables',
			missing
				? `${left} still ${left === 1 ? 'needs' : 'need'} you`
				: emptied.length
					? `All set, ${emptied.length} left empty`
					: 'All set',
		],
		...(todo.length
			? [['To do', `${todo.length} ${todo.length === 1 ? 'item' : 'items'} for ${name}`] as [string, string]]
			: []),
		...(out.length - stillOut.length
			? [['Exceptions', String(out.length - stillOut.length)] as [string, string]]
			: []),
	]
	const summary = (
		<>
			<H2>Summary</H2>
			<dl className="mt-1.5">
				{rows.map(([k, v]) => (
					<div
						key={k}
						data-match="kv"
						className="flex items-baseline justify-between gap-4 border-t border-line py-2.25"
					>
						<dt className="flex-none text-ink-3">{k}</dt>
						<dd className="min-w-0 text-right font-medium wrap-anywhere">{v}</dd>
					</div>
				))}
			</dl>
			<label htmlFor="app-name" className="mt-4 grid gap-1 text-ui">
				Its name
				<Input
					id="app-name"
					className="h-8"
					value={name}
					aria-describedby="app-name-help"
					onChange={(e) => setName(e.target.value)}
					{...noAutofill}
				/>
			</label>
			<p id="app-name-help" className="mt-1 text-note text-ink-3">
				{source
					? 'Your name for this site. The app and its parts keep their own names.'
					: "Your name for this site. Each app's name is its own; the part inside keeps the repository's name."}
			</p>
			{deploy}
			{go.isError ? (
				<div className="mt-2">
					<FormError>
						{(go.error as Error).message}
						{made &&
							` ${name} is made; choose ${onGitHub ? 'Add' : 'Deploy'} ${name} again to carry on, or change the domain first.`}
					</FormError>
				</div>
			) : looking ? (
				<p data-match="go-note" className="mt-2 text-center text-note text-ink-3">
					Looking on the server for data an earlier run of this stack left. It deploys by itself when that is
					done.
				</p>
			) : (
				// Said once, and true: never "ready" while a value is still missing (#803).
				<p data-match="go-note" className="mt-2 text-center text-note text-ink-3">
					{!server
						? shut
							? 'Allow them in its Settings, or add a server.'
							: 'Add a server, or make its parts smaller.'
						: firstFile
							? 'Paste the files it reads to deploy.'
							: unmakable
								? (proposal.cantMakeWhy ?? 'Nothing can be made from this image yet.')
								: missingImagePort
									? 'Give the port the image listens on.'
									: noPort
										? `Say which port ${noPort.name} answers on, and it is ready.`
										: missing
											? `Give ${left === 1 ? 'it' : 'them'} a value and it is ready to deploy.`
											: 'Everything else is ready.'}
				</p>
			)}
		</>
	)
	const counts = tally(proposal)
	return (
		<Page
			title={`Add ${name}`}
			lead="Everything is filled in. Change a line only if it is wrong."
			step={1}
			aside={<div className={cn(BLOCK, 'px-6 py-5.5')}>{summary}</div>}
		>
			{code}
			<Sec title="Read just now" match="found" icon="search">
				<ul className="mt-3.5 grid gap-1.5">
					{proposal.found.map((f) => (
						<li key={f} data-match="found-line" className="flex items-start gap-2.5 text-ui">
							<Glyph name="check" className="mt-px text-ok-ink" />
							<span>{plain(f)}</span>
						</li>
					))}
					{(proposal.warnings ?? []).map((w) => (
						<li key={w} className="flex items-start gap-2.5 text-ui text-warn-ink">
							<Glyph name="warn" className="mt-px text-warn-ink" />
							<span className="whitespace-pre-line">{w}</span>
						</li>
					))}
				</ul>
				{onComposeFile && (proposal.composeFiles?.length ?? 0) > 0 && (
					<p className="mt-3 flex flex-wrap items-center gap-2 text-ui">
						<span className="text-ink-2">The Compose file it reads</span>
						<Pick
							label="Compose file it reads"
							value={proposal.composeFile ?? ''}
							// With none read (the Dockerfile was used), that is the choice shown (#1622).
							options={[
								...(proposal.composeFile ? [] : [['', 'None: the Dockerfile'] as [string, string]]),
								...(proposal.composeFiles ?? []).map((f): [string, string] => [f, f]),
							]}
							onChange={onComposeFile}
							disabled={!!reading}
							className="font-mono"
						/>
						{reading && (
							<span className="flex items-center gap-2 text-ink-2">
								<Spinner /> Reading {reading}…
							</span>
						)}
					</p>
				)}
				{readError && <FormError>{readError}</FormError>}
			</Sec>

			<Sec
				title="What it is"
				icon="layers"
				sub={`${kept.length} ${kept.length === 1 ? 'part' : 'parts'}`}
				match="parts"
			>
				<ul>
					{kept.map((p) => (
						<PartRow
							key={p.name}
							part={p}
							suggested={suggested(p.name)?.memoryMb}
							askPort={!suggested(p.name)?.port}
							room={room(p)}
							beside={
								(!!proposal.composeFile || source?.kind === 'compose') &&
								kept.length > 1 &&
								kept.every((q) => q.name === p.name || q.kind !== 'build')
							}
							onChange={(c) =>
								p.keepAs && c.kind === 'left-out' ? keepProfiled(p.name, false) : change(p.name, c)
							}
						/>
					))}
				</ul>
				{portPart && (
					<label htmlFor="app-source-port" className="mt-2 flex items-center gap-2 text-ui">
						Port
						<Input
							type="number"
							id="app-source-port"
							min={1}
							max={65535}
							className="h-8 w-24"
							value={portPart.port || ''}
							onChange={(event) =>
								change(portPart.name, { port: Number(event.target.value) || 0, public: true })
							}
						/>
					</label>
				)}
			</Sec>

			{source && needFiles.length > 0 && (
				<Sec
					title="Files it reads"
					icon="files"
					sub={missingFiles.length ? `${missingFiles.length} to paste` : 'all pasted'}
				>
					<SourceFiles
						source={source}
						files={needFiles}
						values={files}
						onPaste={(entries, fill = false) =>
							setFiles((current) => ({
								...current,
								...Object.fromEntries(
									Object.entries(entries).filter(([path]) => !fill || !fileValue(current, path).trim()),
								),
							}))
						}
					/>
				</Sec>
			)}

			{out.length > 0 && (
				<Sec
					title="Left out, the Stackstead way"
					icon="shield"
					match="left-out"
					hint="A part whose only job Stackstead already does, once, for every app, is left out. Each thing it did is shown with where it goes now. Keeping it is allowed; it is then an exception, marked on the app and counted on Home."
				>
					{out.map((p) =>
						source && p.what.includes('builds from source, which needs its repository') ? (
							<p key={p.name} className="mt-2 text-ui text-ink-2">
								{plain(p.what)}
							</p>
						) : (
							<LeftOutCard
								key={p.name}
								part={p}
								onKeep={(keep) =>
									change(p.name, {
										kind: keep ? (p.dockerfile || p.builder ? 'build' : 'image') : 'left-out',
										what: keep ? p.what : p.what.startsWith('Left out') ? p.what : `Left out. ${p.what}`,
									})
								}
							/>
						),
					)}
				</Sec>
			)}

			{maybe.length > 0 && (
				<Sec
					title="Railpack may build it"
					icon="hammer"
					hint="No Dockerfile and none of the files Railpack usually builds from were found. Keep it to try a Railpack build."
				>
					{maybe.map((p) => (
						<ProfiledCard key={p.name} part={p} onKeep={(keep) => keepProfiled(p.name, keep)} />
					))}
				</Sec>
			)}

			{profiled.length > 0 && (
				<Sec
					title="Only in a profile"
					icon="box"
					hint="docker compose up does not start these. Keep one to make it part of the app."
				>
					{profiled.map((p) => (
						<ProfiledCard key={p.name} part={p} onKeep={(keep) => keepProfiled(p.name, keep)} />
					))}
				</Sec>
			)}

			<Sec title="Where it runs" icon="server" match="runs">
				{passed && (
					<p data-match="passed" className="mt-1.5 text-note text-warn-ink">
						{passed.name} was chosen, but {proposal.name} cannot go there. {chosen?.name} is chosen instead.
					</p>
				)}
				<div className="mt-2.5 grid grid-cols-srv gap-2.5">
					{fits.map((s) => (
						<button
							key={s.id}
							type="button"
							data-match="srv"
							disabled={!s.fits}
							aria-pressed={server === s.id}
							onClick={() => setServer(s.id)}
							className={cn(
								'rounded-12 px-3.5 py-3 text-left transition-srv',
								!s.fits
									? 'cursor-not-allowed bg-transparent opacity-75 shadow-line'
									: server === s.id
										? 'bg-brand-soft shadow-srv-on'
										: 'shadow-edge hover:bg-fill',
							)}
						>
							<b className="font-semibold">{s.name}</b>
							<span className="block text-note text-ink-3">
								{s.spec}, {size(s.freeMb)} room for new apps
							</span>
							<span className="mt-1 block text-note">{fitText(s, need, largest)}</span>
						</button>
					))}
				</div>
				{noBuilds && (
					<p className="mt-2 text-note text-warn-ink">
						{noBuilds.name} does not build images: builds are turned off there, so {proposal.name} would fail
						at its build. Choose another server, or turn builds on in {noBuilds.name}'s Settings. Nothing is
						lost either way.
					</p>
				)}
				{!firstFit && !shut && (
					<p className="mt-2 text-note text-warn-ink">
						{noneOnline ? (
							<>Fits on no server that is online. Lower the parts' memory, or add a bigger server.</>
						) : (
							<>
								{largest?.name ?? proposal.name} may use more memory than any server can give. Make its limit
								smaller above, or add a bigger server.
							</>
						)}
					</p>
				)}
			</Sec>

			{hasWeb && (
				<Sec title="Its address" icon="globe" match="address">
					<div className="mt-2.5">
						<Seg
							small
							label="Its address"
							value={address}
							options={[
								['stackstead', 'A Stackstead address'],
								['own', 'My own domain'],
								['none', 'None, keep it private'],
							]}
							onChange={(v) => setAddress(v as 'stackstead' | 'own' | 'none')}
						/>
					</div>
					{web && webParts.length > 1 && (
						<div className="mt-3 flex flex-wrap items-center gap-2.5">
							<span className="text-ink-2">It opens</span>
							<Seg
								small
								label="The part its address opens"
								value={web.name}
								options={webParts.map((p) => [p.name, p.name] as [string, string])}
								onChange={setAddressPart}
							/>
						</div>
					)}
					{ownDomain ? (
						<div className="mt-3 max-w-115">
							<Input
								aria-label="Your own domain"
								{...noAutofill}
								value={domain}
								onChange={(e) => setDomain(e.target.value)}
								placeholder={`${proposal.name.toLowerCase()}.example.com`}
							/>
							<p className="mt-1.5 text-note text-ink-3">
								After Deploy its DNS record shows in the app's Addresses; HTTPS is issued once it points at
								the server.
							</p>
						</div>
					) : address === 'none' ? (
						<p className="mt-3 text-note text-ink-3">No address: it is reached only by its own parts.</p>
					) : (
						<p data-match="addr-line" className="mt-3 flex flex-wrap items-center gap-2">
							<Glyph name="lock" className="text-ok-ink" />
							{host ? (
								<>
									<span className="font-mono text-mono">https://{host}</span>
									<span className="text-note text-ink-3">ready the moment it is live, with HTTPS</span>
								</>
							) : (
								<span className="text-ink-2">
									Its Stackstead address, ready the moment it is live, with HTTPS
								</span>
							)}
						</p>
					)}
				</Sec>
			)}

			{hasData && (
				<Sec title="Its data" icon="database">
					<div className="mt-2.5">
						<Seg
							small
							label="Its data"
							value={fromDokploy ? 'dokploy' : 'empty'}
							options={[
								['empty', 'Start empty'],
								['dokploy', 'Bring it from Dokploy'],
							]}
							onChange={(v) => setFromDokploy(v === 'dokploy')}
						/>
					</div>
					{fromDokploy && (
						<p className="mt-3 text-note text-ink-3">
							Nothing starts yet. Next, you connect Dokploy and pair its databases with these parts; the data
							is copied while the app keeps running on Dokploy, checked, and the app starts here at the
							switch.
						</p>
					)}
				</Sec>
			)}

			<Sec
				title="Release step"
				icon="play"
				hint="Runs once on each deploy, after its databases start and before its parts do, while the old version keeps serving, so a change must keep that version working: add first, remove later."
			>
				<div className="mt-3 max-w-115">
					<input
						aria-label="Release step command"
						{...noAutofill}
						className={cn(FIELD, 'font-mono text-more')}
						placeholder="for example: npm run migrate"
						value={release}
						onChange={(e) => setRelease(e.target.value)}
					/>
				</div>
				<p className="mt-1.5 text-note text-ink-3">
					{proposal.releaseWhy && <>{plain(proposal.releaseWhy)} </>}
					{proposal.releaseIn &&
						parts.some((x) => x.name === proposal.releaseIn && x.kind === 'build') &&
						parts.filter((x) => x.kind === 'build').length > 1 && (
							<>{plain(`It runs in the image of \`${proposal.releaseIn}\`.`)} </>
						)}
					{release.trim() && releaseElsewhere(proposal.releaseIn, parts) && (
						<span className="text-warn-ink">{plain(releaseElsewhere(proposal.releaseIn, parts))} </span>
					)}
					Leave it empty for none; change it later in Settings, New versions.
				</p>
			</Sec>

			<Sec
				title="What it needs"
				icon="braces"
				sub={
					source
						? `${proposal.variables.length} variables`
						: `${proposal.variables.length} variables in .env.example`
				}
				match="needs"
			>
				<p data-match="tally" className="mt-1.5 flex flex-wrap gap-x-4 gap-y-1 text-note">
					{counts}
				</p>
				<div className="mt-3.5 divide-y divide-line">
					{needs.map((v) => (
						<div
							key={v.name}
							data-match="vrow"
							className="grid items-center gap-3.5 py-2 page:grid-cols-vrow"
						>
							<label htmlFor={`var-${v.name}`} className="min-w-0">
								<span className="font-mono text-mono font-medium break-all">{v.name}</span>
								{/* The tag follows the field: a value given is no longer a to-do (#1991). */}
								{values[v.name]?.trim() ? (
									<Tag className="ml-2 bg-ok-soft text-ok-ink">
										<CheckIcon className="size-3" aria-hidden="true" />
										Given
									</Tag>
								) : required(v) ? (
									<Tag className="ml-2 bg-warn-soft text-warn-ink">Needed</Tag>
								) : (
									<Tag className="ml-2">Optional</Tag>
								)}
								{required(v) && (
									<span className="block text-fine text-ink-3">
										{v.reason ?? `${name} cannot start without it.`}
									</span>
								)}
								{!required(v) && optionalWhy(v.name, parts) ? (
									<span className="block text-fine text-ink-3">{optionalWhy(v.name, parts)}</span>
								) : (
									v.note && <span className="block text-fine text-ink-3">{v.note}</span>
								)}
							</label>
							<SecretInput
								plain
								id={`var-${v.name}`}
								className={cn(
									FIELD,
									'font-mono text-more',
									required(v) && !values[v.name]?.trim() && 'shadow-need',
								)}
								placeholder={required(v) ? 'Paste it here' : 'Leave it empty, or paste it'}
								value={values[v.name] ?? ''}
								onChange={(e) => setValues((x) => ({ ...x, [v.name]: e.target.value }))}
							/>
						</div>
					))}
					{needs.length === 0 && (
						<p className="py-2 text-ui text-ink-2">Nothing: Stackstead fills in everything.</p>
					)}
				</div>
				{showAll && (
					<div className="mt-3.5 divide-y divide-line">
						{proposal.variables
							.filter((v) => v.state !== 'need')
							.map((v) => (
								<div key={v.name} className="grid items-center gap-3.5 py-2 page:grid-cols-vrow">
									<span className="font-mono text-mono text-note">{v.name}</span>
									<span className="text-note">
										<Tag
											className={
												v.state === 'set'
													? 'bg-ok-soft text-ok-ink'
													: v.state === 'out'
														? 'bg-warn-soft text-warn-ink'
														: undefined
											}
										>
											{WORD[v.state]}
										</Tag>{' '}
										<span className="text-ink-3">{v.note}</span>
									</span>
								</div>
							))}
					</div>
				)}
				{shareable.length > 0 && (
					<ul className="mt-3.5 divide-y divide-line" aria-label="Set the same by every part">
						{shareable.map((v) => (
							<li key={v.name} className="flex min-h-13 items-center justify-between gap-4.5 py-2">
								<span className="min-w-0 flex-1">
									<span className="font-mono text-mono font-medium break-all">{v.name}</span>
									<span className="block text-note leading-sh text-ink-3">
										{v.parts.join(' and ')} set it the same. Shared, it is one value they all read.
									</span>
								</span>
								<Switch
									aria-label={`Share ${v.name}`}
									checked={!unshared.has(v.name)}
									onCheckedChange={(on) =>
										setUnshared((s) => {
											const next = new Set(s)
											if (on) next.delete(v.name)
											else next.add(v.name)
											return next
										})
									}
								/>
							</li>
						))}
					</ul>
				)}
				<p className="mt-2.5">
					<button
						type="button"
						data-match="show-all"
						className={cn(ULINK, 'text-note')}
						onClick={() => setShowAll((x) => !x)}
					>
						{showAll ? 'Show only what needs you' : `Show all ${proposal.variables.length}`}
					</button>
				</p>
			</Sec>

			{builds && (
				<Sec
					title="Where it builds"
					icon="hammer"
					match="where"
					sub="Settings, New versions changes it later."
				>
					<div role="radiogroup" aria-label="Where it builds" className="mt-3 grid gap-2">
						{(
							[
								[
									'github',
									'On GitHub',
									'GitHub builds it and your server only runs it. No building on the server.',
								],
								['server', 'On this server', 'Stackstead builds it here on every push.'],
							] as const
						).map(([v, label, note]) => (
							<label key={v} className="flex cursor-pointer items-start gap-2.5 text-ui">
								<input
									type="radio"
									name="build-where"
									aria-label={label}
									className="mt-1"
									checked={(onGitHub ? 'github' : 'server') === v}
									disabled={!!made || (v === 'github' && railpack.length > 0)}
									onChange={() => setWhere(v)}
								/>
								<span>
									<span className="font-medium">{label}</span>
									<span className="block text-note text-ink-3">
										{v === 'github' && railpack.length > 0
											? `${railpack.join(', ')} needs a Dockerfile to build on GitHub. Add one, or build on this server.`
											: note}
									</span>
								</span>
							</label>
						))}
					</div>
				</Sec>
			)}

			<Sec title="Decided for you" icon="check" match="decided">
				<ul className="mt-1">
					{source ? (
						<SourceDecision
							source={source}
							watch={proposal.watch}
							on={watching}
							disabled={!!made}
							onChange={setWatching}
						/>
					) : (
						<Decided
							title={
								<>
									Deploys again on every push to <code className={CODE}>{proposal.repo?.defaultBranch}</code>
								</>
							}
							note="Change it later in the app's Settings, New versions."
							on
						/>
					)}
					<Decided
						title="Goes live only once it answers"
						note="The version before keeps serving until the new one does."
						on
					/>
					<Decided title={backup.title} note={backup.note} on={backup.on} />
				</ul>
			</Sec>
		</Page>
	)
}

/**
 * What leaving an optional variable empty does (#1991): an override of an
 * address Stackstead sets for a database it runs, a name only tests read, or
 * else nothing the Compose file needs. "" when it is none of these and the
 * row's own note says enough.
 */
export function optionalWhy(name: string, parts: { kind: string; engine?: string }[]): string {
	const n = name.toUpperCase()
	if (/(^|_)TESTS?_/.test(n)) return "Only used when running tests, so it's not needed on a server."
	const runs = (re: RegExp) => parts.some((p) => p.kind === 'database' && re.test(p.engine ?? ''))
	if (n.endsWith('DATABASE_URL') && n !== 'DATABASE_URL' && runs(/postgres|mysql|mariadb/))
		return 'Empty is fine: Stackstead sets DATABASE_URL for the database it runs. Fill this only to use a different one.'
	if (n.endsWith('REDIS_URL') && n !== 'REDIS_URL' && runs(/redis|valkey/))
		return 'Empty is fine: Stackstead sets REDIS_URL for the Redis it runs. Fill this only to use a different one.'
	return "Empty leaves it unset: the Compose file doesn't require it."
}

/**
 * The Add an app line on backups, as the workspace's default policy really
 * has it (#1932): a new part follows that policy, and only that policy, and
 * is sent nowhere when the policy has no storage that passed its test.
 */
export function backupLine({
	policies,
	storages,
	image,
	hasData,
	folders,
	name,
}: {
	policies?: Policy[]
	storages?: Storage[]
	image: boolean
	hasData: boolean
	folders: boolean
	name: string
}): { title: string; note: string; on?: boolean } {
	// An image says which folders it keeps; other sources may have volumes in any part.
	const what = image
		? hasData && folders
			? 'Its databases and folders'
			: hasData
				? 'Its databases'
				: 'Its folders'
		: hasData
			? 'Its databases and any folders its parts keep'
			: 'Any folders its parts keep'
	if (image && !hasData && !folders) {
		return { title: 'No backup', note: `${name} keeps no data on the server.` }
	}
	if (!policies || !storages) {
		return {
			title: 'Backups',
			note: `${what} follow the workspace's backup policy. Change it later in Backups.`,
		}
	}
	const def = policies.find((p) => p.isDefault)
	if (!def) {
		return {
			title: 'Not backed up',
			note: `The workspace has no default backup policy, so nothing backs up ${what.toLowerCase()}. Set one in Backups.`,
		}
	}
	if (!storages.some((st) => st.ready && def.storageIds.includes(st.id))) {
		return {
			title: 'Not backed up yet',
			note: `${def.name} has no storage that passed its test, so nothing is sent yet. Add or fix one in Backups.`,
		}
	}
	// Said in the viewer's own time, as the Backups page says it; a policy on
	// chosen days, weeks or months keeps its UTC words, as a day can differ.
	const daily = def.every === 'day' && (def.days ?? []).length % 7 === 0
	const when = daily
		? `every night at ${localTime(def.at)}${def.at2 ? ` and ${localTime(def.at2)}` : ''} your time`
		: (() => {
				const w = scheduleWords(def)
				return w.charAt(0).toLowerCase() + w.slice(1)
			})()
	return {
		title: 'Its data is backed up',
		note: `${what}, ${when}, by the ${def.name} policy. Change it later in Backups.`,
		on: true,
	}
}

/** How long the first deploy took, as the drawing says it once live ("In 9 s, on test-01."); '' while not known. */
function took(d?: { createdAt?: string; finishedAt?: string | null }): string {
	const from = d?.createdAt ? new Date(d.createdAt).getTime() : Number.NaN
	const to = d?.finishedAt ? new Date(d.finishedAt).getTime() : Number.NaN
	return Number.isNaN(from) || Number.isNaN(to) ? '' : secs((to - from) / 1000)
}

/** Who fills a variable, in the words the drawing uses. */
const WORD: Record<string, string> = {
	need: 'need you',
	set: 'set by Stackstead',
	default: 'keeps its default',
	empty: 'left empty',
	out: 'left out',
}

/**
 * One line of "Decided for you" (the v7 drawing .sline): what is decided and its
 * line under it, and On or Off in words where the drawing has a switch: it
 * cannot be changed here, only later in the app's Settings (#803).
 */
function Decided({
	title,
	note,
	on,
	control,
}: {
	title: React.ReactNode
	note: string
	on?: boolean
	control?: React.ReactNode
}) {
	return (
		<li
			data-match="sline"
			className="flex min-h-13 items-center justify-between gap-4.5 border-t border-line py-2 first:border-t-0"
		>
			<span className="min-w-0 flex-1">
				<span className="inline-flex items-center gap-1.5">{title}</span>
				<span className="block text-note leading-sh text-ink-3">{note}</span>
			</span>
			{control ??
				(on != null && <Tag className={on ? 'bg-ok-soft text-ok-ink' : undefined}>{on ? 'On' : 'Off'}</Tag>)}
		</li>
	)
}

/**
 * What the control server does about new versions for this source. An image
 * is watched only when the server says so (watch): then a switch, on, turns
 * it off. A Compose file is not watched yet (#1918).
 */
function SourceDecision({
	source,
	watch,
	on,
	disabled,
	onChange,
}: {
	source: AppSource
	watch?: { pattern: string; line: string }
	on: boolean
	disabled: boolean
	onChange: (on: boolean) => void
}) {
	if (source.kind === 'compose')
		return (
			<Decided
				title="Its images are not watched yet"
				note="A new version of one changes nothing until you press Deploy."
			/>
		)
	const tag = imageTag(source.image)
	if (!watch)
		return (
			<Decided
				title="Does not follow new versions"
				note={
					tag
						? `:${tag} names no version, so a new image under it is not told apart from a new version. Name one, such as :1, to follow its line.`
						: 'It is pinned to one image, so it never changes by itself.'
				}
				on={false}
			/>
		)
	return (
		<Decided
			title={`Deploys a new ${watch.line} version when the image gets one`}
			note={`Stackstead watches the registry for :${tag}. Off means it changes only when you press Deploy.`}
			control={
				<Switch
					aria-label={`Deploys a new ${watch.line} version when the image gets one`}
					checked={on}
					disabled={disabled}
					onCheckedChange={onChange}
				/>
			}
		/>
	)
}

/** How many variables a state has; those needing a value are split into the ones the app requires and the optional ones (#803). */
function countOf(p: Proposal, k: string): number {
	if (k === 'need') return p.variables.filter((v) => v.state === 'need' && v.required).length
	if (k === 'optional') return p.variables.filter((v) => v.state === 'need' && !v.required).length
	return p.variables.filter((v) => v.state === k).length
}

/** How many variables each state has, as the drawing's line under "What it needs". */
function tally(p: Proposal) {
	const word: Record<string, string> = {
		need: 'need you',
		optional: 'optional',
		set: 'set by Stackstead',
		default: 'keep their defaults',
		empty: 'left empty',
		out: 'left out',
	}
	return Object.keys(word)
		.map((k) => [k, countOf(p, k)] as const)
		.filter(([, n]) => n > 0)
		.map(([k, n]) => (
			<span key={k}>
				<b className={cn('font-bold', k === 'need' && 'text-warn-ink')}>{n}</b> {word[k]}
			</span>
		))
}

/** Says the release step runs in another part's image when the part that
 * proposed it is left out (#1276 review); '' when it runs where proposed. */
function releaseElsewhere(releaseIn: string | undefined, parts: Part[]): string {
	if (!releaseIn || parts.some((x) => x.name === releaseIn && x.kind === 'build')) return ''
	const first = parts.find((x) => x.kind === 'build')
	return first
		? `\`${releaseIn}\` is left out, so it runs in the image of \`${first.name}\`, the first part built from the repository: check that image can run it.`
		: `\`${releaseIn}\` is left out, and no part is built from the repository to run it in.`
}
