// Reads an image or pasted Compose file before Add an app shows its proposal.
import { useMutation, useQuery } from '@tanstack/react-query'
import { useEffect, useState } from 'react'
import { api } from '@/api/client'
import type { AppSource, AppSourceFile } from '@/api/types'
import { FormError } from '@/auth/layout'
import { Glyph } from '@/components/glyph'
import { noAutofill } from '@/components/secret-input'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Spinner } from '@/components/ui/spinner'
import { Textarea } from '@/components/ui/textarea'
import { cn } from '@/lib/utils'
import { type Proposal, type ServerFit, withLists } from '@/routes/apps/add-app-queries'
import { registryOf } from '@/routes/projects/queries'

const EXAMPLE_IMAGE = 'louislam/uptime-kuma:1'
/**
 * The commit of plausible/community-edition that Plausible's example files are read from.
 * Its release v3.0.1 is a branch there, not a tag, which can move; a commit cannot.
 */
const PLAUSIBLE_COMMIT = '33a33aae8838e77f2fd6d318ca5d68c59473368d'
const PLAUSIBLE_YAML = `services:
  plausible_db:
    image: postgres:16-alpine
    restart: always
    volumes:
      - db-data:/var/lib/postgresql/data
    environment:
      - POSTGRES_PASSWORD=postgres

  plausible_events_db:
    image: clickhouse/clickhouse-server:24.12-alpine
    restart: always
    volumes:
      - event-data:/var/lib/clickhouse
      - event-logs:/var/log/clickhouse-server
      - ./clickhouse/logs.xml:/etc/clickhouse-server/config.d/logs.xml:ro
      - ./clickhouse/ipv4-only.xml:/etc/clickhouse-server/config.d/ipv4-only.xml:ro
      - ./clickhouse/low-resources.xml:/etc/clickhouse-server/config.d/low-resources.xml:ro

  plausible:
    image: ghcr.io/plausible/community-edition:v3.0.1
    restart: always
    command: sh -c "/entrypoint.sh db createdb && /entrypoint.sh db migrate && /entrypoint.sh run"
    depends_on: [plausible_db, plausible_events_db]
    ports:
      - 80:8000
    env_file: plausible-conf.env

volumes:
  db-data:
  event-data:
  event-logs:`
const PLAUSIBLE_FILES = ['clickhouse/logs.xml', 'clickhouse/ipv4-only.xml', 'clickhouse/low-resources.xml']

const ULINK =
	'text-ink-2 underline decoration-line-strong underline-offset-3 hover:text-ink hover:decoration-current'

/** The source read, including the server fits and the name offered for it. */
export type SourceRead = {
	proposal: Proposal
	servers: ServerFit[]
	takenNames?: string[]
}

/** The final component of a pasted file's path, as used by the Summary. */
export function fileName(path: string) {
	return path.split('/').pop() ?? path
}

/** A missing file has no value even when its path matches an inherited property. */
export function fileValue(values: Record<string, string>, path: string) {
	return Object.hasOwn(values, path) ? values[path] : ''
}

/** The tag without the registry port or digest. */
export function imageTag(image: string) {
	const tail = image.split('/').pop() ?? ''
	if (image.includes('@')) return undefined
	const colon = tail.lastIndexOf(':')
	return colon < 0 ? 'latest' : tail.slice(colon + 1)
}

/** The first step for a source that needs no repository. */
export function AddAppSource({
	ws,
	kind,
	initial,
	initialName = '',
	onRead,
}: {
	ws: string
	kind: AppSource['kind']
	initial?: AppSource
	initialName?: string
	onRead: (result: SourceRead, name: string) => void
}) {
	const image = kind === 'image'
	const [text, setText] = useState(initial?.kind === 'image' ? initial.image : (initial?.file ?? ''))
	const [name, setName] = useState(initialName)
	const ready = text.trim()
	const read = useMutation({
		mutationFn: async () => {
			const source: AppSource = image ? { kind, image: ready } : { kind, file: text }
			const result = await api<SourceRead>(`/api/v1/workspaces/${ws}/apps/proposal/source`, {
				method: 'POST',
				body: { source, ...(name.trim() && { name: name.trim() }) },
			})
			return {
				...result,
				proposal: withLists({ ...result.proposal, source: result.proposal.source ?? source }),
				servers: result.servers ?? [],
			}
		},
	})
	const update = (value: string) => {
		setText(value)
		if (image) setName('')
		read.reset()
	}
	const example = image ? EXAMPLE_IMAGE : PLAUSIBLE_YAML
	return (
		<form
			onSubmit={(event) => {
				event.preventDefault()
				if (ready && !read.isPending) read.mutate(undefined, { onSuccess: (result) => onRead(result, name) })
			}}
		>
			{image ? (
				<div className="relative mt-3.5 max-w-130">
					<Glyph name="box" size="sm" className="pointer-events-none absolute top-2.5 left-3 text-ink-3" />
					<Input
						{...noAutofill}
						aria-label="Image"
						spellCheck={false}
						aria-describedby={read.isError ? 'app-source-error image-look' : 'image-look'}
						className="h-9 pl-9 font-mono"
						placeholder="An image and its version, such as louislam/uptime-kuma:1"
						value={text}
						disabled={read.isPending}
						onChange={(event) => update(event.target.value)}
					/>
				</div>
			) : (
				<Textarea
					{...noAutofill}
					aria-label="Compose file"
					spellCheck={false}
					aria-describedby={read.isError ? 'app-source-error compose-count' : 'compose-count'}
					className={cn(
						'mt-3.5 field-sizing-fixed resize-y bg-surface font-mono text-ui md:text-ui',
						ready ? 'min-h-85' : 'min-h-50',
					)}
					rows={ready ? 16 : 9}
					placeholder={'services:\n  app:\n    image: …'}
					value={text}
					disabled={read.isPending}
					onChange={(event) => update(event.target.value)}
				/>
			)}
			{read.isError && (
				<div id="app-source-error">
					<FormError>{read.error.message}</FormError>
				</div>
			)}
			{image ? (
				<ImageLook ws={ws} image={ready} />
			) : (
				<p id="compose-count" className="mt-1.5 text-note text-ink-3">
					{composeCount(ready)}
				</p>
			)}
			<p className="mt-1 text-note text-ink-3">
				{image ? (
					<>
						Docker Hub, GitHub's registry or another. A private one uses a{' '}
						<a href={`/${ws}/settings/general`} target="_blank" rel="noreferrer" className={ULINK}>
							registry login
						</a>{' '}
						saved in this workspace.
					</>
				) : (
					'Ready images only: a service that builds from source needs its repository, so choose GitHub for it.'
				)}{' '}
				<button type="button" className={ULINK} disabled={read.isPending} onClick={() => update(example)}>
					{image ? `Try ${EXAMPLE_IMAGE}` : "Use Plausible's file"}
				</button>
			</p>
			<label htmlFor="app-source-name" className="mt-4 grid max-w-80 gap-1 text-note text-ink-3">
				Its name
				<Input
					{...noAutofill}
					id="app-source-name"
					className="h-9 text-ink"
					placeholder={image ? 'Taken from the image' : 'Taken from the file'}
					value={name}
					disabled={read.isPending}
					onChange={(event) => setName(event.target.value)}
				/>
			</label>
			<Button type="submit" className="mt-4" disabled={!ready || read.isPending}>
				{read.isPending ? (
					<>
						<Spinner /> Reading it
					</>
				) : (
					'Read it'
				)}
			</Button>
		</form>
	)
}

/** Counts the service keys at the first indentation level under services. The server validates the YAML. */
function composeCount(file: string) {
	if (!file) return 'Paste the whole file, as the project publishes it.'
	const lines = file.split('\n')
	let indentation: number | undefined
	let services = 0
	const start = lines.findIndex((line) => /^services:\s*(?:#.*)?$/.test(line))
	if (start >= 0) {
		for (const line of lines.slice(start + 1)) {
			if (/^\s*(?:#.*)?$/.test(line)) continue
			if (/^\S/.test(line)) break
			const key = /^( +)(?:[\w.-]+|'[^']+'|"[^"]+"):\s*(?:$|#|\{)/.exec(line)
			if (!key) continue
			indentation ??= key[1].length
			if (indentation === key[1].length) services++
		}
	}
	const count = services ? `, ${services} ${services === 1 ? 'service' : 'services'}` : ''
	return `${lines.length} ${lines.length === 1 ? 'line' : 'lines'}${count}. Nothing runs until you choose Deploy.`
}

/** Reports only a port the registry actually supplied. */
function ImageLook({ ws, image }: { ws: string; image: string }) {
	const [asked, setAsked] = useState('')
	useEffect(() => {
		const timer = setTimeout(() => setAsked(image), 450)
		return () => clearTimeout(timer)
	}, [image])
	const lookup = useQuery({
		queryKey: ['images', ws, 'app-source-port', asked],
		queryFn: ({ signal }) =>
			api<{ found: boolean; port: number; note?: string; unread?: boolean }>(
				`/api/v1/workspaces/${ws}/images/port?image=${encodeURIComponent(asked)}`,
				{ signal },
			),
		enabled: !!asked && asked === image,
		staleTime: 5 * 60_000,
		retry: false,
	})
	const found = asked === image && lookup.data?.found ? lookup.data : undefined
	const looking = !!image && (asked !== image || lookup.isPending)
	const registry = registryOf(image)
	const hub = registry === 'docker.io' || registry === 'index.docker.io'
	const noTag = imageTag(image) === 'latest' && !image.endsWith(':latest')
	const withoutTag = noTag && (
		<>
			{' '}
			No tag given, so <code>:latest</code>, which changes under you. Name a version, such as{' '}
			<code>{image}:1</code>.
		</>
	)
	const note = lookup.data?.note?.split(', so ')[0] || 'The registry did not report a port'
	const error = lookup.isError ? lookup.error.message : note
	return (
		<p id="image-look" role="status" className="mt-2 flex min-h-5 items-baseline gap-1.5 text-note">
			{looking ? (
				<>
					<Glyph name="spin" size="sm" className="shrink-0 animate-spin text-ink-3" />
					<span className="text-ink-3">
						Looking for <code>{image}</code>…
					</span>
				</>
			) : found ? (
				<>
					<Glyph name="check" size="sm" className="shrink-0 text-ok-ink" />
					<span>
						<b>Found on {hub ? 'Docker Hub' : registry}.</b> The image answers on port {found.port}.
						{withoutTag}
					</span>
				</>
			) : image ? (
				<span className="text-warn-ink">
					{error.replace(/\.$/, '')}.{' '}
					{lookup.isError || lookup.data?.unread
						? 'Choose Read it to check again: the app can be added only while Stackstead can read its registry.'
						: 'Choose Read it, then give the port it answers on.'}
					{withoutTag}
				</span>
			) : null}
		</p>
	)
}

/** Pastes the small files the Compose file mounts beside itself. */
export function SourceFiles({
	source,
	files,
	values,
	onPaste,
}: {
	source: AppSource
	files: AppSourceFile[]
	values: Record<string, string>
	onPaste: (values: Record<string, string>, fill?: boolean) => void
}) {
	const missing = files.filter(({ path }) => !fileValue(values, path).trim())
	const example = source.kind === 'compose' && source.file.trim() === PLAUSIBLE_YAML
	const paste = useMutation({
		mutationFn: async (paths: string[]) =>
			Object.fromEntries(
				await Promise.all(
					paths.map(async (path) => {
						const reply = await fetch(
							`https://raw.githubusercontent.com/plausible/community-edition/${PLAUSIBLE_COMMIT}/${path}`,
							{
								credentials: 'omit',
								signal: AbortSignal.timeout(10_000),
							},
						)
						if (!reply.ok)
							throw new Error(
								'Plausible’s files could not be read from GitHub. Paste them below, or try again.',
							)
						return [path, await reply.text()]
					}),
				),
			),
	})
	return (
		<>
			<p className="mt-1.5 text-note text-ink-3">
				The file mounts these from the folder beside it on a computer. Paste each as the project publishes it;
				each becomes a file the part reads.{' '}
				{example && missing.some(({ path }) => PLAUSIBLE_FILES.includes(path)) && (
					<button
						type="button"
						className={ULINK}
						disabled={paste.isPending}
						onClick={() =>
							paste.mutate(
								[
									...new Set(
										missing.map(({ path }) => path).filter((path) => PLAUSIBLE_FILES.includes(path)),
									),
								],
								{ onSuccess: (entries) => onPaste(entries, true) },
							)
						}
					>
						{paste.isPending ? 'Reading the files…' : "Paste the three from Plausible's repository"}
					</button>
				)}
			</p>
			{paste.isError && (
				<FormError>
					Plausible's files could not be read from GitHub. Paste them below, or try again.
				</FormError>
			)}
			{files.map(({ path, target, service }, i) => {
				const pasted = !!fileValue(values, path).trim()
				return (
					<div key={`${service}:${path}:${target}`} className="mt-3">
						<div className="flex flex-wrap items-baseline justify-between gap-2">
							<label htmlFor={`app-source-file-${i}`}>
								<code className="font-mono text-mono">{path}</code>
							</label>
							<span className="mr-auto text-note text-ink-3">
								read at <code>{target}</code>
							</span>
							<span className={cn('flex items-center gap-1.5 text-note', !pasted && 'text-warn-ink')}>
								{pasted ? (
									<>
										<Glyph name="check" size="sm" className="text-ok-ink" /> Pasted
									</>
								) : (
									'Needed'
								)}
							</span>
						</div>
						<Textarea
							{...noAutofill}
							id={`app-source-file-${i}`}
							spellCheck={false}
							className="mt-1.5 field-sizing-fixed resize-y bg-surface font-mono text-ui md:text-ui"
							rows={pasted ? 2 : 3}
							placeholder={`Paste ${fileName(path)}`}
							value={fileValue(values, path)}
							onChange={(event) => onPaste({ [path]: event.target.value })}
						/>
					</div>
				)
			})}
		</>
	)
}
