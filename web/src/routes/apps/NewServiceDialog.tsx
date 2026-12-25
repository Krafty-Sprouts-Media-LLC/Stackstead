// New service in an environment: from an image, from a Compose file, or a
// database. A service from an image is staged: it is created now and runs
// with the environment's next deploy. Registry logins are matched to the
// image by its registry (internal/deploys engine auth), so the dialog says
// which login will be used rather than asking for one.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { useEffect, useState } from 'react'
import { copyQuery, projectsQuery } from '@/api/apps'
import { api } from '@/api/client'
import { FormError } from '@/auth/layout'
import { Glyph } from '@/components/glyph'
import { A } from '@/components/link'
import { Button } from '@/components/ui/button'
import {
	Dialog,
	DialogContent,
	DialogDescription,
	DialogFooter,
	DialogHeader,
	DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Spinner } from '@/components/ui/spinner'
import { Icon } from '@/lib/icons'
import type { GroupValues } from '@/routes/apps/app-values'
import { ComposeImportDialog } from '@/routes/apps/ComposeImport'
import { LetRead } from '@/routes/apps/let-read'
import { NewDatabaseDialog } from '@/routes/apps/part/database/NewDatabaseDialog'
import { ToneWord } from '@/routes/apps/part/tone'
import { integrationsQuery, registryOf } from '@/routes/projects/queries'
import { atLeast, useCurrentWorkspace } from '@/workspace'

/** GET /workspaces/{ws}/images/port: the port an image says it listens on, or 3000 when it says nothing. */
type ImagePort = { ports: number[]; port: number; found: boolean; note: string; unread?: boolean }

/** The new-service dialog for one environment. */
export function NewServiceDialog({
	envId,
	open,
	onOpenChange,
}: {
	envId: string
	open: boolean
	onOpenChange: (open: boolean) => void
}) {
	const [compose, setCompose] = useState(false)
	const [database, setDatabase] = useState(false)
	return (
		<>
			<Dialog open={open} onOpenChange={onOpenChange}>
				<DialogContent icon="plus">
					{open && (
						<NewService
							envId={envId}
							close={() => onOpenChange(false)}
							openCompose={() => {
								onOpenChange(false)
								setCompose(true)
							}}
							openDatabase={() => {
								onOpenChange(false)
								setDatabase(true)
							}}
						/>
					)}
				</DialogContent>
			</Dialog>
			<ComposeImportDialog envId={envId} open={compose} onOpenChange={setCompose} />
			<NewDatabaseDialog envId={envId} open={database} onOpenChange={setDatabase} />
		</>
	)
}

type Choice = [key: 'github' | 'image' | 'compose' | 'database', title: string, desc: string, icon: string]

function NewService({
	envId,
	close,
	openCompose,
	openDatabase,
}: {
	envId: string
	close: () => void
	openCompose: () => void
	openDatabase: () => void
}) {
	const w = useCurrentWorkspace()
	const navigate = useNavigate()
	const projects = useQuery(projectsQuery(w.id))
	const env = projects.data?.flatMap((p) => p.environments).find((e) => e.id === envId)
	const app = projects.data?.find((p) => p.environments.some((e) => e.id === envId))
	// The app's deploy group: the one most of its app parts deploy with. A part
	// added to the app joins it, so it is one of the app's parts (#1244).
	const counts = new Map<string, number>()
	for (const x of env?.services ?? [])
		if (x.kind === 'app' && x.groupId) counts.set(x.groupId, (counts.get(x.groupId) ?? 0) + 1)
	const appGroup = [...counts].sort((a, b) => b[1] - a[1])[0]?.[0]
	const [step, setStep] = useState<'choose' | 'image'>('choose')
	const choices: Choice[] = [
		...(atLeast(w.role, 'admin')
			? [
					[
						'github',
						'From GitHub',
						'Stackstead reads the repository and proposes its parts, server and variables. It becomes an app of its own.',
						'git-branch',
					] as Choice,
				]
			: []),
		[
			'image',
			'From an image',
			'Any image from Docker Hub, GitHub or another registry, public or private.',
			'ph-cube',
		],
		[
			'compose',
			'From a Compose file',
			'Paste or upload a Compose file and the small files it mounts. Each of its services becomes a part.',
			'ph-stack',
		],
		...(atLeast(w.role, 'admin')
			? [
					[
						'database',
						'Database',
						'A managed database: PostgreSQL, MariaDB, MySQL, Redis or Valkey, with its own password.',
						'ph-database',
					] as Choice,
				]
			: []),
	]

	if (step === 'image')
		return (
			<FromImage
				ws={w.id}
				app={app?.slug ?? app?.id ?? ''}
				envId={envId}
				envName={env?.name}
				keep={app ? copyQuery(app, env) : ''}
				serverId={env?.serverId}
				groupId={appGroup}
				close={close}
				back={() => setStep('choose')}
			/>
		)
	return (
		<>
			<DialogHeader>
				<DialogTitle>Add a part{env ? ` to ${env.name}` : ''}</DialogTitle>
				<DialogDescription>Nothing runs until you deploy it.</DialogDescription>
			</DialogHeader>
			<div className="grid gap-2.5">
				{choices.map(([k, title, desc, icon]) => (
					<button
						key={k}
						type="button"
						onClick={() =>
							k === 'github'
								? navigate({ href: `/${w.id}/new/app` })
								: k === 'image'
									? setStep('image')
									: k === 'compose'
										? openCompose()
										: openDatabase()
						}
						className="group flex items-center gap-3.25 rounded-11 border border-line p-3.25 text-left hover:border-brand-edge hover:bg-brand-soft"
					>
						<span
							aria-hidden
							className="grid size-8.25 shrink-0 place-items-center rounded-10 bg-brand-soft text-brand group-hover:bg-surface"
						>
							<Icon name={icon} className="size-4.5" />
						</span>
						<span className="min-w-0 flex-1">
							<span className="block text-ui font-name">{title}</span>
							<span className="mt-0.5 block text-note text-ink-2">{desc}</span>
						</span>
						<Glyph name="right" size="sm" className="shrink-0 text-ink-3 group-hover:text-brand" />
					</button>
				))}
			</div>
		</>
	)
}

function FromImage({
	app,
	ws,
	envId,
	envName,
	keep,
	serverId,
	groupId,
	close,
	back,
}: {
	/** What keeps a link on this copy (copyQuery). */
	keep: string
	/** The app the new part is in. */
	app: string
	ws: string
	envId: string
	envName?: string
	/** The server the app runs on: the image is read for its processor (#1924). */
	serverId?: string
	/** The app's deploy group, which the new part joins. */
	groupId?: string
	close: () => void
	back: () => void
}) {
	const w = useCurrentWorkspace()
	const qc = useQueryClient()
	const navigate = useNavigate()
	const integrations = useQuery(integrationsQuery(ws))
	const [image, setImage] = useState('')
	const [tag, setTag] = useState('latest')
	const [name, setName] = useState('')
	const [typedPort, setPort] = useState<string | null>(null)
	// The image’s own port (#454): read from its registry once the name stops changing.
	const [asked, setAsked] = useState('')
	useEffect(() => {
		const t = setTimeout(() => setAsked(image.trim() ? `${image.trim()}:${tag.trim() || 'latest'}` : ''), 600)
		return () => clearTimeout(t)
	}, [image, tag])
	const proposed = useQuery({
		queryKey: ['images', ws, 'port', asked, serverId ?? ''],
		queryFn: () => {
			const i = asked.lastIndexOf(':')
			const q = new URLSearchParams({ image: asked.slice(0, i), tag: asked.slice(i + 1) })
			if (serverId) q.set('server', serverId)
			return api<ImagePort>(`/api/v1/workspaces/${ws}/images/port?${q}`)
		},
		enabled: asked !== '',
		staleTime: 5 * 60_000,
		retry: false,
	})
	// Until someone types a port, the image's own one is proposed.
	const port = typedPort ?? (proposed.data ? String(proposed.data.port) : '')
	const portNum = port.trim() === '' ? undefined : Number(port)
	const portOk = portNum === undefined || (Number.isInteger(portNum) && portNum > 0 && portNum < 65536)
	const host = image.trim() ? registryOf(image) : ''
	const login = integrations.data?.find((i) => i.kind === 'registry' && (i.meta.server ?? i.name) === host)

	const create = useMutation({
		mutationFn: () =>
			api<{ id: string; name: string } & GroupValues>(
				`/api/v1/workspaces/${ws}/environments/${envId}/services`,
				{
					method: 'POST',
					body: {
						name: name.trim(),
						image: image.trim(),
						tag: tag.trim() || 'latest',
						...(portNum !== undefined ? { settings: { port: portNum } } : {}),
						...(groupId ? { groupId } : {}),
					},
				},
			),
		onSuccess: async () => {
			await Promise.all([
				qc.invalidateQueries({ queryKey: ['staged', ws, envId] }),
				qc.invalidateQueries({ queryKey: ['projects', ws] }),
			])
		},
	})

	if (create.data) {
		const made = create.data
		const could = made.could ?? []
		return (
			<>
				<DialogHeader>
					<DialogTitle>Added {made.name}</DialogTitle>
					<DialogDescription className="sr-only">The new service is staged.</DialogDescription>
				</DialogHeader>
				<p className="text-ui">
					<ToneWord tone="idle">Not deployed yet</ToneWord> {made.name} is in {envName ?? 'the environment'},
					waiting with its other staged changes. Nothing runs until you deploy it.
				</p>
				{made.reads?.length ? (
					<p className="text-ui">It deploys with the app’s parts and reads {made.reads.join(', ')}.</p>
				) : null}
				{could.length > 0 && (
					<div className="grid justify-items-start gap-2">
						<p className="text-note text-ink-3">
							It could also read {could.join(', ')}, limited to other parts by hand.
						</p>
						<LetRead ws={ws} serviceId={made.id} part={made.name} who="it" names={could} />
					</div>
				)}
				<p className="text-note text-ink-3">
					Set its variables and address on its page first if it needs them, then deploy from the staged
					changes bar.
				</p>
				<DialogFooter>
					<Button variant="ghost" onClick={close}>
						Done
					</Button>
					<Button
						onClick={() => {
							close()
							navigate({
								href: `/${ws}/apps/${app}/settings?part=${encodeURIComponent(made.name)}${keep && `&${keep}`}`,
							})
						}}
					>
						Open {made.name}
					</Button>
				</DialogFooter>
			</>
		)
	}

	return (
		<>
			<DialogHeader>
				<DialogTitle>New service from an image</DialogTitle>
				<DialogDescription>
					It is added to {envName ?? 'this environment'} as a staged change. Nothing runs until you deploy it.
				</DialogDescription>
			</DialogHeader>
			<form
				id="from-image"
				className="grid gap-3 text-ui sm:grid-cols-4"
				onSubmit={(e) => {
					e.preventDefault()
					if (image.trim() && name.trim() && portOk) create.mutate()
				}}
			>
				<div className="grid gap-1.5 sm:col-span-3">
					<Label htmlFor="ns-image">Image</Label>
					<Input
						id="ns-image"
						className="font-mono"
						value={image}
						onChange={(e) => setImage(e.target.value)}
						placeholder="ghcr.io/your-org/app or nginx"
						autoComplete="off"
					/>
				</div>
				<div className="grid gap-1.5">
					<Label htmlFor="ns-tag">Tag</Label>
					<Input
						id="ns-tag"
						className="font-mono"
						value={tag}
						onChange={(e) => setTag(e.target.value)}
						autoComplete="off"
					/>
				</div>
				<div className="sm:col-span-4" aria-live="polite">
					<p className="text-note font-medium">Registry login</p>
					<p className="text-note text-ink-3">
						{!host ? (
							'Give the image first. A login is picked by the registry the image comes from.'
						) : integrations.isPending ? (
							'Checking the registry logins.'
						) : login ? (
							<>
								Signs in to {host} as {login.meta.username || 'the saved user'}, with the login saved in
								Settings, General.
							</>
						) : (
							<>
								No login saved for {host}, so the image is pulled as public. For a private image,{' '}
								{atLeast(w.role, 'admin') ? (
									<A to="/$ws/settings/$section" params={{ ws, section: 'general' }} onClick={close}>
										add a registry login
									</A>
								) : (
									'an owner or admin adds a registry login'
								)}{' '}
								first.
							</>
						)}
					</p>
				</div>
				<div className="grid gap-1.5 sm:col-span-3">
					<Label htmlFor="ns-name">Name</Label>
					<Input
						id="ns-name"
						className="font-mono"
						value={name}
						onChange={(e) => setName(e.target.value.toLowerCase())}
						placeholder="web or booking-api"
						autoComplete="off"
					/>
					<p className="text-note text-ink-3">
						Other services reach it by this name. Lowercase letters, digits and dashes.
					</p>
				</div>
				<div className="grid content-start gap-1.5">
					<Label htmlFor="ns-port">Port (optional)</Label>
					<Input
						id="ns-port"
						inputMode="numeric"
						value={port}
						onChange={(e) => setPort(e.target.value)}
						placeholder="8080"
						aria-invalid={!portOk || undefined}
					/>
					{!portOk && <p className="text-note text-destructive">Give a port from 1 to 65535.</p>}
					{typedPort === null && proposed.data && (
						<p className="text-note text-ink-3">{proposed.data.note}</p>
					)}
				</div>
				<p className="text-note text-ink-3 sm:col-span-4">
					The port the app listens on, for its address and health check. Leave it empty for a worker with no
					address.
				</p>
				<div className="sm:col-span-4">
					<FormError>{create.error?.message}</FormError>
				</div>
			</form>
			<DialogFooter>
				<Button variant="ghost" onClick={back}>
					Back
				</Button>
				<Button
					type="submit"
					form="from-image"
					disabled={!image.trim() || !name.trim() || !portOk || create.isPending}
				>
					{create.isPending && <Spinner data-icon="inline-start" />}
					Add service
				</Button>
			</DialogFooter>
		</>
	)
}
