// An app's Files, v10 (redesign/v10 interiors.js tabFiles7 over v7's tools7.js), on the
// Files API (#815, internal/api/files_handlers.go): the folders the app keeps on its
// server (its parts' volumes) across the top, as every page chooses; the chosen one in a panel with find,
// New folder and Upload; a file opens beside the list (a text file to edit and save).
// Deleting asks first, and so does an upload that would replace a file. Under it, a panel
// with SFTP for that volume (SftpCard.tsx), a part whose files are off the server, and
// what is kept.
//
// Every path is built from names the listing gave, or one typed name with no
// "/" in it, so the dashboard never asks for a path outside the volume (the
// control server refuses one anyway: internal/files Clean).
import { useQueries, useQuery, useQueryClient } from '@tanstack/react-query'
import { type DragEvent, type ReactNode, useEffect, useMemo, useRef, useState } from 'react'
import { toast } from 'sonner'
import { appMapQuery } from '@/api/app-map'
import { copyQuery, type Environment, type Project } from '@/api/apps'
import { coverageQuery, policiesQuery } from '@/api/backups'
import { ApiError } from '@/api/client'
import {
	deleteFile,
	downloadURL,
	type FileEntry,
	folderQuery,
	goodName,
	inFolder,
	makeFolder,
	partVolumesQuery,
	renameFile,
	saveText,
	textQuery,
	upload,
	uploadFits,
	uploadURL,
	withLineEnds,
} from '@/api/files'
import { Confirm } from '@/components/confirm'
import { Glyph } from '@/components/glyph'
import { Go } from '@/components/link'
import { say } from '@/components/toast7'
import { Button, buttonVariants } from '@/components/ui/button'
import { clock, day, when } from '@/lib/format'
import { cn } from '@/lib/utils'
import { Choice, ChoiceBar, ChoiceMark } from '@/routes/apps/part-bar'
import { envVarsQuery } from '@/routes/services/queries'
import { atLeast, useCurrentWorkspace } from '@/workspace'
import { SftpCard } from './SftpCard'

/** A folder the app keeps on its server: one volume, the parts that mount it, the part the tab reaches it through. */
export interface Place {
	name: string
	/** Where the part it is reached through sees it. */
	path: string
	parts: string[]
	/** The part the Files API is asked through: one that may write it, when any can. */
	via: string
	readOnly: boolean
}

/** The volumes of the app's parts, one entry per volume, in the parts' order. */
export function placesOf(
	parts: { id: string; name: string }[],
	volumes: ({ name: string; path: string; readOnly: boolean }[] | undefined)[],
): Place[] {
	const out: Place[] = []
	parts.forEach((p, i) => {
		for (const v of volumes[i] ?? []) {
			const had = out.find((x) => x.name === v.name)
			if (!had) {
				out.push({ name: v.name, path: v.path, parts: [p.name], via: p.id, readOnly: v.readOnly })
				continue
			}
			if (!had.parts.includes(p.name)) had.parts.push(p.name)
			if (had.readOnly && !v.readOnly) Object.assign(had, { path: v.path, via: p.id, readOnly: false })
		}
	})
	return out
}

const KB = 1024
/** A size in words, as the drawing writes it: "2.4 GB", "180 MB", "24 KB". */
export function sizeWords(bytes: number) {
	const gb = bytes / KB ** 3
	if (gb >= 1) return `${gb.toFixed(1)} GB`
	if (bytes / KB ** 2 >= 1) return `${Math.round(bytes / KB ** 2)} MB`
	return `${Math.max(1, Math.round(bytes / KB))} KB`
}

/** How long ago, in days: "today", "yesterday", "12 days ago". */
export function daysAgo(iso: string, now = new Date()) {
	const d = new Date(iso)
	const day = (x: Date) => new Date(x.getFullYear(), x.getMonth(), x.getDate()).getTime()
	const n = Math.max(0, Math.round((day(now) - day(d)) / 86400000))
	return n === 0 ? 'today' : n === 1 ? 'yesterday' : `${n} days ago`
}

/** Names that are not text, so they are not read to be shown. */
const BINARY =
	/\.(png|jpe?g|gif|webp|avif|ico|bmp|tiff?|pdf|zip|gz|tgz|tar|7z|rar|bz2|xz|mp[34]|mov|webm|avi|wav|ogg|flac|woff2?|ttf|otf|eot|exe|dll|so|bin|sqlite3?|db|psd)$/i

/** Folders first, then by name. */
const order = (a: FileEntry, b: FileEntry) =>
	a.kind === b.kind
		? a.name.localeCompare(b.name)
		: a.kind === 'dir'
			? -1
			: b.kind === 'dir'
				? 1
				: a.name.localeCompare(b.name)

/** Downloads through a hidden frame, so a large file streams to disk; a refusal comes back as words. */
function fetchDownload(url: string, onRefused: (words: string) => void) {
	const f = document.createElement('iframe')
	f.hidden = true
	f.src = url
	// A download never loads the frame; a refusal is a JSON page, read here.
	f.onload = () => {
		let words = 'The download did not start. Nothing in the folder changed.'
		try {
			const body = f.contentDocument?.body?.textContent ?? ''
			words = JSON.parse(body).error?.message ?? words
		} catch {
			// not JSON: the words above
		}
		onRefused(words)
		f.remove()
	}
	document.body.appendChild(f)
	setTimeout(() => f.remove(), 3600_000)
}

/**
 * How the rail names the variables an app reaches outside storage with: by
 * their common first word ("S3_ variables") when its bucket and endpoint
 * variables share one, else "storage variables" (and so for a viewer, who
 * does not see variables). The names match the map's (internal/api
 * app_map_handlers.go storageVar).
 */
export function storagePrefix(names: string[]) {
	const words = (n: string) => n.toUpperCase().split('_')
	const storage = names.filter((n) => {
		const w = words(n)
		return (
			w.includes('BUCKET') ||
			(w.includes('ENDPOINT') && ['S3', 'R2', 'B2', 'SPACES'].some((x) => w.includes(x)))
		)
	})
	const first = [...new Set(storage.map((n) => n.split('_')[0]))]
	return first.length === 1 && storage[0].includes('_') ? `${first[0]}_ variables` : 'storage variables'
}

/** The order parts are named in: by what they do. */
const ROLES = ['web', 'worker', 'job', 'proxy']

/** The tab for env of app p. */
export function AppFiles({ p, env }: { p: Project; env: Environment | undefined }) {
	const w = useCurrentWorkspace()
	const dev = atLeast(w.role, 'developer')
	const map = useQuery({ ...appMapQuery(w.id, p.id, env?.id), enabled: !!env })
	// The app's parts by what they do (its web part first, then workers and jobs), so a folder names them as the drawing does.
	const rank = (id: string) => {
		const parts = map.data?.parts ?? []
		const i = parts.findIndex((x) => x.id === id)
		if (i < 0) return Number.MAX_SAFE_INTEGER
		const r = ROLES.indexOf(parts[i].role)
		return (r < 0 ? ROLES.length : r) * 1000 + i
	}
	const apps = (env?.services ?? []).filter((s) => s.kind === 'app').sort((a, b) => rank(a.id) - rank(b.id))
	const vols = useQueries({ queries: apps.map((s) => partVolumesQuery(w.id, s.id)) })
	const places = placesOf(
		apps,
		vols.map((v) => v.data?.volumes),
	)
	const outside = (map.data?.parts ?? []).filter((x) => x.outside)
	const [chosen, setChosen] = useState<string | null>(null)
	const place = places.find((x) => x.name === chosen) ?? places[0]
	const backup = useBackupWords(place?.via ?? apps[0]?.id)
	const vars = useQuery({ ...envVarsQuery(w.id, env?.id ?? ''), enabled: dev && !!env && outside.length > 0 })
	const storageWords = storagePrefix((vars.data ?? []).map((v) => v.name))

	if (!env) return <p className="text-ink-2">This app has no environment yet, so it keeps no files.</p>
	const server = env.serverName
	const keep = copyQuery(p, env)
	const loading = vols.some((v) => v.isPending)
	const failed = vols.find((v) => v.isError)

	const info = (outside.length > 0 || place) && (
		<section
			aria-label="How its files are kept"
			data-match="fileinfo"
			className="flex flex-wrap items-center gap-4 rounded-card border border-line bg-surface px-5.5 py-4 shadow-panel max-page:rounded-13 @max-dash-m/page:px-4"
		>
			{place && (
				<div className="min-w-0 flex-1 basis-60">
					<SftpCard key={`${place.via}/${place.name}`} ws={w.id} service={place.via} volume={place.name} />
				</div>
			)}
			{outside.map((x) => (
				<div
					key={x.id}
					data-match="f7-ext"
					className="flex min-w-0 flex-1 basis-60 items-start gap-2.25 text-more"
				>
					<Glyph name="cloud" size="sm" className="mt-0.75 flex-none text-ink-3" />
					<div className="min-w-0">
						<h2 className="font-name">{x.name}, off the server</h2>
						<p className="mt-1 text-note text-ink-3">
							<span data-match="f7-ext-where">{x.where}</span>. Browse it in its own dashboard; {p.name}{' '}
							reaches it with its{' '}
							<Go
								href={`/${w.id}/apps/${p.slug ?? p.id}/variables${keep && `?${keep}`}`}
								className="font-medium text-brand hover:underline hover:underline-offset-3"
							>
								{storageWords}
							</Go>
							.
						</p>
					</div>
				</div>
			))}
			{place && (
				<p data-match="f7-kept" className="min-w-0 flex-1 basis-60 text-note leading-normal text-ink-3">
					Kept through every deploy{backup.kept}. Reached by a small helper that mounts only that folder, as
					the app’s own user, so it works while the app is stopped.
				</p>
			)}
		</section>
	)

	let main: ReactNode
	if (loading)
		main = (
			<p role="status" className="text-ink-2">
				Looking at its folders…
			</p>
		)
	else if (failed && !places.length)
		main = (
			<Nothing
				title={`Could not see the folders ${p.name} keeps`}
				words={`${failed.error instanceof Error ? failed.error.message : 'The control server did not answer.'} Nothing was changed. Try again in a moment.`}
			/>
		)
	else if (!place)
		main = (
			<Nothing
				title={`${p.name} keeps no files on ${server}`}
				words={`${outside.length ? `Its uploads go to ${outside.map((x) => x.name).join(' and ')}, outside the server. ` : ''}Its data is in its databases, which Backups keep.`}
			/>
		)
	else main = <FolderView key={place.name} ws={w.id} place={place} dev={dev} backup={backup} />

	return (
		<div data-match="files" className="grid min-w-0 grid-cols-1 gap-4">
			{places.length > 1 && (
				<ChoiceBar label="Which files" bare>
					{places.map((x) => (
						<Choice
							key={x.name}
							on={x.name === place?.name}
							mark={
								<ChoiceMark>
									<Glyph name="files" size="sm" className="text-brand" />
								</ChoiceMark>
							}
							name={x.name}
							onClick={() => setChosen(x.name)}
						>
							<span className="truncate">On {server}</span>
						</Choice>
					))}
				</ChoiceBar>
			)}
			{main}
			{info}
		</div>
	)
}

/** The drawing's .f7-empty: an app with no folders on the server, or folders that could not be read. */
function Nothing({ title, words }: { title: string; words: string }) {
	return (
		<section
			data-match="f7-empty"
			className="flex items-start gap-3.5 rounded-card border border-line bg-surface px-5.5 py-8.5 shadow-panel max-page:rounded-13 @max-dash-m/page:px-4"
		>
			<Glyph name="files" className="mt-0.5 text-ink-3" />
			<div>
				<p data-match="f7-empty-t" className="font-semibold">
					{title}
				</p>
				{words && (
					<p data-match="f7-empty-c" className="mt-1 max-w-160 text-ui text-ink-2">
						{words}
					</p>
				)}
			</div>
		</section>
	)
}

/** What the backups keep of a volume, for the rail's note and the question before deleting. */
interface BackupWords {
	/** ", and backed up each night at 02:00", or ", but it is not backed up". */
	kept: string
	/** The sentence about the last backup that holds a deleted file, or that none does. */
	still: string
	/** When the last backup stops holding it: "12 December", or "". */
	until: string
}

function useBackupWords(service: string | undefined): BackupWords {
	const w = useCurrentWorkspace()
	const cov = useQuery({ ...coverageQuery(w.id), enabled: !!service })
	const pol = useQuery({ ...policiesQuery(w.id), enabled: !!service })
	const c = (cov.data ?? []).find((x) => x.serviceId === service)
	const policy = (pol.data ?? []).find((x) => x.id === c?.policyId)
	if (!service || !cov.data || !pol.data) return { kept: '', still: '', until: '' }
	if (!policy)
		return {
			kept: ', but it is not backed up',
			still: 'No backup holds it, so nothing brings it back.',
			until: '',
		}
	const hour = Number(policy.at.slice(0, 2))
	const kept =
		policy.every === 'hour'
			? ' and backed up every hour'
			: ` and backed up each ${hour < 6 || hour >= 20 ? 'night' : 'day'} at ${policy.at}`
	const last = c?.parts.find((x) => x.part === 'volumes')?.lastAt
	if (!last) return { kept, still: 'No backup holds it yet, so nothing brings it back.', until: '' }
	const at = new Date(last)
	const days = policy.every === 'hour' ? Math.max(1, Math.ceil(policy.keepHourly / 24)) : policy.keepDaily
	const end = new Date(at.getTime() + days * 86400000)
	const hhmm = clock(last)
	const lastNight = Date.now() - at.getTime() < 30 * 3600000
	const which = lastNight ? `last night's backup (${hhmm})` : `the backup from ${when(last)}`
	return {
		kept,
		still: `It stays in ${which} for ${days} days: restore it from Backups if you need it.`,
		until: day(end.toISOString()),
	}
}

/** One volume: its folder, the bar above it, the open file beside it. */
function FolderView({
	ws,
	place,
	dev,
	backup,
}: {
	ws: string
	place: Place
	dev: boolean
	backup: BackupWords
}) {
	const qc = useQueryClient()
	const [path, setPath] = useState('')
	const [open, setOpen] = useState<string | null>(null)
	const [find, setFind] = useState('')
	const [menu, setMenu] = useState<string | null>(null)
	const [naming, setNaming] = useState<{ was: string | null; name: string } | null>(null)
	const [gone, setGone] = useState<FileEntry | null>(null)
	const [replace, setReplace] = useState<File[] | null>(null)
	const picker = useRef<HTMLInputElement>(null)
	const folder = useQuery(folderQuery(ws, place.via, place.name, path))
	const entries = useMemo(() => (folder.data?.entries ?? []).slice().sort(order), [folder.data])
	const shown = find ? entries.filter((e) => e.name.toLowerCase().includes(find.toLowerCase())) : entries
	const opened = open ? entries.find((e) => e.name === open) : undefined
	const writable = dev && !place.readOnly && !folder.data?.readOnly
	const segs = path ? path.split('/') : []
	const where = path || place.name
	const refresh = () => qc.invalidateQueries({ queryKey: ['services', ws, place.via, 'files', place.name] })

	useEffect(() => {
		if (!menu) return
		const close = () => setMenu(null)
		window.addEventListener('click', close)
		return () => window.removeEventListener('click', close)
	}, [menu])

	const go = (to: string) => {
		setPath(to)
		setOpen(null)
		setFind('')
		setNaming(null)
	}
	const download = (e: FileEntry) => {
		const folderToo = e.kind === 'dir'
		say(`Downloading ${e.name}`, folderToo ? `The folder as ${e.name}.tar.gz.` : 'As it is.')
		fetchDownload(downloadURL(ws, place.via, place.name, inFolder(path, e.name), folderToo), (words) =>
			say(`${e.name} was not downloaded`, words, 'bad'),
		)
	}
	// Uploads go without Replace, so a name that is there (even one past the
	// first 1,000, or added since the list loaded) is refused, not replaced;
	// those files are asked about, then sent again with Replace (#1234).
	const sendFiles = async (files: File[], replacing = false) => {
		const id = `upload-${place.name}-${path}-${Date.now()}`
		const total = files.reduce((n, f) => n + f.size, 0)
		const what = files.length === 1 ? files[0].name : `${files.length} files`
		const sent: string[] = []
		const there: File[] = []
		let now = ''
		let before = 0
		say(`Uploading ${what} to ${where}`, 'Keep this page open until it is done.', 'ok', id, true)
		try {
			for (const f of files) {
				now = f.name
				try {
					const to = inFolder(path, f.name)
					await uploadFits(ws, place.via, place.name, to, f.size, replacing)
					await upload(uploadURL(ws, place.via, place.name, to, replacing), f, (n) => {
						const pct = total ? Math.floor(((before + n) / total) * 100) : 100
						say(
							`Uploading ${what} to ${where}`,
							`${pct}%. Keep this page open until it is done.`,
							'ok',
							id,
							true,
						)
					})
					sent.push(f.name)
				} catch (err) {
					if (!replacing && err instanceof ApiError && err.code === 'files_exists') there.push(f)
					else throw err
				}
				before += f.size
			}
			if (sent.length)
				say(
					`${sent.length === 1 ? sent[0] : `${sent.length} files`} uploaded to ${where}`,
					'Each part that uses it sees it at once.',
					'ok',
					id,
				)
			else toast.dismiss(id)
			if (there.length) setReplace(there)
		} catch (err) {
			const why = err instanceof Error ? err.message : 'The upload stopped.'
			say(
				`${what} ${files.length === 1 ? 'was' : 'were'} not all uploaded`,
				files.length === 1 ? why : `${now} stopped: ${why} ${wentThrough(sent, files.length)}`,
				'bad',
				id,
			)
		}
		void refresh()
	}
	const take = (list: FileList | null) => {
		const files = [...(list ?? [])]
		if (!files.length || !writable) return
		void sendFiles(files)
	}
	const drop = (e: DragEvent) => {
		e.preventDefault()
		take(e.dataTransfer.files)
	}
	const submitName = async () => {
		if (!naming) return
		const name = naming.name.trim()
		if (!goodName(name)) {
			say('That name cannot be used', 'Use one name, without "/". Nothing was changed.', 'bad')
			return
		}
		try {
			if (naming.was === null) await makeFolder(ws, place.via, place.name, inFolder(path, name))
			else if (name !== naming.was)
				await renameFile(ws, place.via, place.name, inFolder(path, naming.was), inFolder(path, name))
			setNaming(null)
			void refresh()
		} catch (err) {
			say(
				naming.was === null ? 'The folder was not made' : `${naming.was} was not renamed`,
				err instanceof Error ? err.message : 'Nothing was changed. Try again.',
				'bad',
			)
		}
	}

	const nameRow = (was: string | null) => (
		<form
			className="flex min-w-0 items-center gap-2.25"
			onSubmit={(e) => {
				e.preventDefault()
				void submitName()
			}}
		>
			<Glyph name="files" size="sm" className="flex-none text-ink-3" />
			<input
				// biome-ignore lint/a11y/noAutofocus: the row appears to be typed in.
				autoFocus
				aria-label={was === null ? 'New folder name' : `New name for ${was}`}
				value={naming?.name ?? ''}
				onChange={(e) => setNaming((n) => n && { ...n, name: e.target.value })}
				onKeyDown={(e) => e.key === 'Escape' && setNaming(null)}
				onBlur={() => naming && !naming.name.trim() && setNaming(null)}
				className="h-7.5 min-w-0 flex-1 rounded-8 bg-surface px-2.5 font-mono text-mono shadow-edge outline-none focus:shadow-focus"
			/>
		</form>
	)

	return (
		<section
			data-match="f7-main"
			className="min-w-0 rounded-card border border-line bg-surface shadow-panel max-page:rounded-13"
			aria-label={`Files in ${place.name}`}
		>
			<div
				data-match="f7-bar"
				className="flex flex-wrap items-center gap-x-3 gap-y-2 px-5.5 py-3.75 @max-dash-m/page:px-4"
			>
				<nav
					data-match="fl-crumbs"
					aria-label="Folder"
					className="flex min-w-0 flex-wrap items-center gap-1.5 text-ui"
				>
					<button
						type="button"
						data-match={segs.length ? 'crumb-link' : 'crumb'}
						onClick={() => go('')}
						className={cn(
							'font-mono text-mono',
							segs.length &&
								'text-ink-2 underline decoration-line-strong underline-offset-3 hover:text-ink hover:decoration-current',
						)}
					>
						{place.name}
					</button>
					{segs.map((s, i) => (
						<span key={segs.slice(0, i + 1).join('/')} className="contents">
							<span className="text-ink-3">/</span>
							<button
								type="button"
								data-match={i < segs.length - 1 ? 'crumb-link' : 'crumb'}
								onClick={() => go(segs.slice(0, i + 1).join('/'))}
								className={cn(
									'font-mono text-mono',
									i < segs.length - 1 &&
										'text-ink-2 underline decoration-line-strong underline-offset-3 hover:text-ink hover:decoration-current',
								)}
							>
								{s}
							</button>
						</span>
					))}
				</nav>
				<span data-match="f7-path" className="font-mono text-mono text-note text-ink-3 wrap-anywhere">
					{place.path}
					{path ? `/${path}` : ''}
				</span>
				<span className="flex-1" />
				<label data-match="f7-q" className="relative block w-f7-q">
					<Glyph
						name="search"
						size="sm"
						className="pointer-events-none absolute top-1/2 left-2.75 -translate-y-1/2 text-ink-3"
					/>
					<input
						aria-label="Find in this folder"
						placeholder="Find in this folder"
						value={find}
						onChange={(e) => setFind(e.target.value)}
						className="h-9 w-full rounded-9 bg-surface pr-2.75 pl-8.5 shadow-edge transition-edge outline-none focus:shadow-focus"
					/>
				</label>
				{writable && (
					<>
						<Button
							size="sm"
							variant="outline"
							data-match="btn-folder"
							onClick={() => {
								setNaming({ was: null, name: '' })
								say('New folder', 'Type its name in the row that appears.', 'brand')
							}}
						>
							<Glyph name="plus" size="sm" />
							New folder
						</Button>
						<Button size="sm" data-match="btn-upload" onClick={() => picker.current?.click()}>
							<Glyph name="upload" size="sm" />
							Upload
						</Button>
						<input
							ref={picker}
							type="file"
							multiple
							hidden
							onChange={(e) => {
								take(e.target.files)
								e.target.value = ''
							}}
						/>
					</>
				)}
			</div>
			<div
				data-match="f7-grid"
				className={cn('grid grid-cols-1 align-start', opened && 'f7:grid-cols-f7-open')}
			>
				{/* biome-ignore lint/a11y/noStaticElementInteractions: dropping files is a shortcut for Upload. */}
				<div
					data-match="f7-table"
					className="min-w-0 border-t border-line"
					onDragOver={(e) => writable && e.preventDefault()}
					onDrop={drop}
				>
					<div
						data-match="f7-head"
						aria-hidden="true"
						className="grid min-h-9.5 grid-cols-f7 items-center gap-3.5 border-b border-line bg-fill px-5.5 text-fine font-medium text-ink-3 @max-dash-m/page:px-4"
					>
						<span>Name</span>
						<span>Size</span>
						<span className="max-rail:hidden">Changed</span>
						<span />
					</div>
					{naming?.was === null && <Row on={false}>{nameRow(null)}</Row>}
					{folder.isError ? (
						<p data-match="f7-error" role="alert" className="px-4.5 py-7 text-center text-err-ink">
							Could not open {path ? path : place.name}.{' '}
							{folder.error instanceof Error ? folder.error.message : 'The control server did not answer.'}{' '}
							Nothing was changed.
						</p>
					) : folder.isPending ? (
						<p role="status" className="px-4.5 py-7 text-center text-ink-3">
							Opening the folder…
						</p>
					) : shown.length ? (
						shown.map((e, i) => (
							<Row key={e.name} on={open === e.name} first={i === 0 && naming?.was !== null}>
								{naming?.was === e.name ? (
									nameRow(e.name)
								) : (
									<button
										type="button"
										data-match="f7-name"
										onClick={() =>
											e.kind === 'dir' ? go(inFolder(path, e.name)) : setOpen(open === e.name ? null : e.name)
										}
										className="group inline-flex min-w-0 items-center gap-2.25 text-left font-medium text-ink"
									>
										<Glyph
											name={e.kind === 'dir' ? 'files' : 'braces'}
											size="sm"
											className="flex-none text-brand"
										/>
										<span
											className={cn(
												'truncate group-hover:text-brand',
												e.kind !== 'dir' && 'font-mono text-mono',
											)}
										>
											{e.name}
										</span>
									</button>
								)}
								<span data-match="f7-size" className="tabular-nums">
									{e.kind === 'dir' ? '' : sizeWords(e.size)}
								</span>
								<span data-match="f7-changed" className="max-rail:hidden">
									{daysAgo(e.changed)}
								</span>
								<span data-match="f7-acts" className="flex justify-end gap-0.5">
									{dev && (
										<button
											type="button"
											data-tip={`Download${e.kind === 'dir' ? ' as .tar.gz' : ''}`}
											aria-label={`Download ${e.name}`}
											data-match="f7-dl"
											onClick={() => download(e)}
											className={buttonVariants({ variant: 'ghost', size: 'icon-sm' })}
										>
											<Glyph name="download" size="sm" />
										</button>
									)}
									{writable && (
										<span className="relative">
											<button
												type="button"
												aria-label="More"
												aria-expanded={menu === e.name}
												data-match="f7-more"
												onClick={(ev) => {
													ev.stopPropagation()
													setMenu(menu === e.name ? null : e.name)
												}}
												className={buttonVariants({ variant: 'ghost', size: 'icon-sm' })}
											>
												<Glyph name="more" />
											</button>
											{menu === e.name && (
												<div
													role="menu"
													data-match="menu"
													className="absolute top-8.5 right-0 z-40 min-w-55 rounded-13 bg-surface p-1.5 shadow-float"
												>
													<MenuItem
														icon="logs"
														onClick={() => {
															setNaming({ was: e.name, name: e.name })
															say(`Rename ${e.name}`, 'Type the new name in its row.', 'brand')
														}}
													>
														Rename
													</MenuItem>
													<div className="my-1.25 h-px bg-line" />
													<MenuItem icon="trash" bad onClick={() => setGone(e)}>
														Delete
													</MenuItem>
												</div>
											)}
										</span>
									)}
								</span>
							</Row>
						))
					) : (
						<p data-match="f7-none" className="px-4.5 py-7 text-center text-ink-3">
							{find ? 'Nothing here matches.' : 'This folder is empty. Drop files here, or Upload.'}
						</p>
					)}
				</div>
				{opened && (
					<OpenFile
						key={opened.name}
						ws={ws}
						place={place}
						path={inFolder(path, opened.name)}
						entry={opened}
						dev={dev}
						writable={writable}
						onClose={() => setOpen(null)}
						onDownload={() => download(opened)}
						onSaved={() => {
							setOpen(null)
							void refresh()
						}}
					/>
				)}
			</div>
			<p
				data-match="f7-foot"
				className="border-t border-line px-5.5 py-3 text-note text-ink-3 @max-dash-m/page:px-4"
			>
				{writable ? 'Drop files anywhere on the list to upload them here. ' : ''}
				{place.name} is used by {place.parts.join(' and ')}
				{place.parts.length > 1 ? ': a change is seen by each at once' : ''}.
				{folder.data?.truncated ? ' Only its first 1,000 names are listed.' : ''}
			</p>
			<Confirm
				open={!!gone}
				onOpenChange={(o) => !o && setGone(null)}
				title={`Delete ${gone?.name ?? ''}?`}
				desc={
					<>
						It is gone from <b>{place.name}</b> for every part that shares it. {backup.still}
					</>
				}
				action="Delete"
				onConfirm={async () => {
					if (!gone) return
					await deleteFile(ws, place.via, place.name, inFolder(path, gone.name))
					say(
						`${gone.name} deleted`,
						backup.until ? `Still in last night’s backup until ${backup.until}.` : undefined,
					)
					if (open === gone.name) setOpen(null)
					void refresh()
				}}
			/>
			<Confirm
				destructive={false}
				open={!!replace}
				onOpenChange={(o) => !o && setReplace(null)}
				title={
					replace?.length === 1 ? `Replace ${replace[0].name}?` : `Replace ${replace?.length ?? 0} files?`
				}
				desc={
					<>
						A file of the same name is already in <b>{where}</b>. The upload replaces it for every part that
						shares {place.name}. {backup.still}
					</>
				}
				action="Replace"
				onConfirm={async () => {
					const files = replace ?? []
					setReplace(null)
					void sendFiles(files, true)
				}}
			/>
		</section>
	)
}

/**
 * After a failed upload of several files, which went through (#1234): the
 * ones before it are in the folder, the one that failed and those after it are not.
 */
export function wentThrough(sent: string[], of: number) {
	if (!sent.length) return 'None of them was uploaded.'
	const list = sent.length === 1 ? sent[0] : `${sent.slice(0, -1).join(', ')} and ${sent.at(-1)}`
	return `${list} ${sent.length === 1 ? 'was' : 'were'} uploaded; the other ${of - sent.length === 1 ? 'one was' : `${of - sent.length} were`} not.`
}

/** One line of the folder (the v7 drawing .f7-row). */
function Row({ on, first, children }: { on: boolean; first?: boolean; children: ReactNode }) {
	return (
		<div
			data-match={on ? 'f7-row-on' : 'f7-row'}
			className={cn(
				'grid min-h-13 grid-cols-f7 items-center gap-3.5 border-t border-line px-5.5 text-more text-ink-2 hover:bg-fill @max-dash-m/page:px-4',
				first && 'border-t-0',
				on && 'bg-brand-soft hover:bg-brand-soft',
			)}
		>
			{children}
		</div>
	)
}

/** One choice in a line's menu (the v7 drawing .menu button). */
function MenuItem({
	icon,
	bad,
	onClick,
	children,
}: {
	icon: 'logs' | 'trash'
	bad?: boolean
	onClick: () => void
	children: ReactNode
}) {
	return (
		<button
			type="button"
			role="menuitem"
			data-match="menu-item"
			onClick={onClick}
			className={cn(
				'group/item flex min-h-8.5 w-full items-center gap-2.25 rounded-8 px-2.5 py-1.25 text-left text-ui',
				bad ? 'text-err-ink hover:bg-err-soft' : 'hover:bg-brand-soft hover:text-brand',
			)}
		>
			<Glyph name={icon} className="size-4 text-ink-3 group-hover/item:text-current" />
			{children}
		</button>
	)
}

/** A file opened beside the list (the v7 drawing .f7-open): a text file to edit and save, or a download. */
function OpenFile({
	ws,
	place,
	path,
	entry,
	dev,
	writable,
	onClose,
	onDownload,
	onSaved,
}: {
	ws: string
	place: Place
	path: string
	entry: FileEntry
	dev: boolean
	writable: boolean
	onClose: () => void
	onDownload: () => void
	onSaved: () => void
}) {
	const big = entry.size > 1024 * 1024
	const readable = dev && entry.kind === 'file' && !big && !BINARY.test(entry.name)
	const text = useQuery({ ...textQuery(ws, place.via, place.name, path), enabled: readable })
	const content = text.data?.content
	const isText = content !== undefined && !/[\0�]/.test(content)
	const [draft, setDraft] = useState<string | null>(null)
	// What was on screen when typing began: a read since then is not what was changed (#2313).
	const [from, setFrom] = useState<typeof text.data>()
	const [busy, setBusy] = useState(false)
	// stale: the save found the file changed since it was opened (#1234).
	const [stale, setStale] = useState(false)
	const save = async () => {
		setBusy(true)
		try {
			// The version opened goes with the text, and a file with Windows
			// line endings keeps them (#1234).
			await saveText(
				ws,
				place.via,
				place.name,
				path,
				withLineEnds(from?.content ?? content ?? '', draft ?? content ?? ''),
				(from ?? text.data)?.version ?? '',
			)
			// The next change is made to what was just saved.
			if (draft !== null) await text.refetch()
			setDraft(null)
			setFrom(undefined)
			say(`${entry.name} saved`, 'The part reads it at once; nothing restarts.')
			onSaved()
		} catch (err) {
			if (err instanceof ApiError && err.code === 'files_changed') setStale(true)
			say(
				`${entry.name} was not saved`,
				err instanceof Error ? err.message : 'Nothing was changed. Try again.',
				'bad',
			)
		} finally {
			setBusy(false)
		}
	}
	const reload = async () => {
		await text.refetch()
		setDraft(null)
		setFrom(undefined)
		setStale(false)
	}
	let body: ReactNode
	if (!dev) body = <p className="text-note text-ink-3">Opening a file needs the developer role or higher.</p>
	else if (readable && text.isPending)
		body = (
			<p role="status" className="text-note text-ink-3">
				Reading it…
			</p>
		)
	else if (readable && text.isError)
		body = (
			<p role="alert" className="text-note text-err-ink">
				{text.error instanceof Error ? text.error.message : 'It could not be read.'} Nothing was changed.
			</p>
		)
	else if (readable && isText)
		body = (
			<>
				<textarea
					data-match="f7-edit"
					spellCheck={false}
					readOnly={!writable}
					aria-label={`Contents of ${entry.name}`}
					value={draft ?? content}
					onChange={(e) => {
						if (draft === null) setFrom(text.data)
						setDraft(e.target.value)
					}}
					className="min-h-55 w-full resize-y rounded-10 border border-line bg-side p-3 font-mono text-note leading-edit text-ink"
				/>
				{stale && (
					<p data-match="f7-stale" role="alert" className="text-note text-err-ink">
						{entry.name} changed since you opened it, so your text was not saved over it. Reload shows it as
						it is now; copy your change first if you want to keep it.
					</p>
				)}
				<div className="flex flex-wrap items-center gap-1.5">
					{writable && !stale && (
						<Button size="sm" data-match="btn-save" disabled={busy} onClick={save}>
							Save
						</Button>
					)}
					{writable && stale && (
						<Button size="sm" data-match="btn-reload" onClick={reload}>
							Reload
						</Button>
					)}
					<Button size="sm" variant="ghost" data-match="btn-dl-text" onClick={onDownload}>
						<Glyph name="download" size="sm" />
						Download
					</Button>
					{writable && (
						<span data-match="f7-save-note" className="text-note text-ink-3">
							The part reads it at once.
						</span>
					)}
				</div>
			</>
		)
	else
		body = (
			<>
				<p data-match="f7-not-text" className="text-note text-ink-3">
					{big ? 'Over 1 MB, so it is not shown here.' : 'Not text, so it is not shown here.'}
				</p>
				<div>
					<Button size="sm" variant="outline" data-match="btn-dl-file" onClick={onDownload}>
						<Glyph name="download" size="sm" />
						Download
					</Button>
				</div>
			</>
		)
	return (
		<aside
			data-match="f7-open"
			aria-label={entry.name}
			className="grid content-start gap-2.5 border-t border-line px-5.5 py-3.5 @max-dash-m/page:px-4 f7:border-l"
		>
			<div data-match="f7-oh" className="flex flex-wrap items-center gap-2">
				<Glyph name="braces" size="sm" />
				<b className="font-mono text-mono">{entry.name}</b>
				<span className="text-note text-ink-3">
					{sizeWords(entry.size)} · changed {daysAgo(entry.changed)}
				</span>
				<span className="flex-1" />
				<button
					type="button"
					aria-label="Close"
					data-match="f7-close"
					onClick={onClose}
					className={buttonVariants({ variant: 'ghost', size: 'icon-sm' })}
				>
					<Glyph name="x" size="sm" />
				</button>
			</div>
			{body}
		</aside>
	)
}
