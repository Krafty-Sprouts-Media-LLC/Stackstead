// Chooses an app's or a server's icon, or the workspace's logo (redesign/v10-refresh identity.js
// paintEditor82; #2162): automatic, an uploaded image, the library, or initials on a colour. The
// draft and its preview stay in the panel until Save. An image is drawn to a small square PNG here,
// and checked and written again by the control server, so no markup in a file is ever kept. A site's
// own favicon is not offered yet (#2163).
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { type CSSProperties, type ReactNode, useEffect, useId, useRef, useState } from 'react'
import { toast } from 'sonner'
import { type NewIcon, setIcon } from '@/api/icons'
import { FormError } from '@/auth/layout'
import { Glyph, type GlyphName } from '@/components/glyph'
import { type Drawn, IconMark, useIcon } from '@/components/icon-mark'
import { COLOURS, LIBRARY } from '@/components/mark-library'
import { SidePanel } from '@/components/side-panel'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Spinner } from '@/components/ui/spinner'
import { cn } from '@/lib/utils'
import type { Line } from '@/routes/settings/engine'
import { useCurrentWorkspace } from '@/workspace'

type Mode = 'auto' | Drawn['mode']

const MODES: [Mode, string, GlyphName][] = [
	['auto', 'Automatic', 'wand'],
	['upload', 'Upload', 'upload'],
	['library', 'Library', 'dashboard'],
	['initials', 'Initials', 'pencil'],
]

const SIDE = 160
const MAX_FILE = 2 * 1024 * 1024
const BAD_IMAGE =
	'This image could not be used, and your icon is unchanged. Choose a PNG, SVG, ICO or WebP file up to 2 MB.'

/** A file as a small square PNG, its shape kept and the rest see-through. Decoded as an image only, so nothing in it runs. */
export async function squarePng(file: File): Promise<string> {
	if (file.size > MAX_FILE || !/\.(png|webp|ico|svg)$/i.test(file.name)) throw new Error(BAD_IMAGE)
	const url = URL.createObjectURL(file)
	try {
		const img = new Image()
		img.src = url
		await img.decode()
		// An SVG may name no size of its own; it is drawn to fill the square.
		const iw = img.naturalWidth || SIDE
		const ih = img.naturalHeight || SIDE
		const c = document.createElement('canvas')
		c.width = SIDE
		c.height = SIDE
		const k = SIDE / Math.max(iw, ih)
		const ctx = c.getContext('2d')
		if (!ctx) throw new Error(BAD_IMAGE)
		ctx.drawImage(img, (SIDE - iw * k) / 2, (SIDE - ih * k) / 2, iw * k, ih * k)
		return c.toDataURL('image/png')
	} catch {
		throw new Error(BAD_IMAGE)
	} finally {
		URL.revokeObjectURL(url)
	}
}

/** What the icon is for. */
export type IconFor =
	| { kind: 'app' | 'server'; id: string; name: string }
	| { kind: 'workspace'; name: string }

const TITLE = { app: 'App icon', server: 'Server icon', workspace: 'Workspace logo' }
const AUTO = {
	app: 'The first letter of its name, on a colour of its own.',
	server: 'The server symbol.',
	workspace: 'The first letters of its name.',
}

/** The panel. `auto` draws the automatic mark at a size, for the preview. */
export function IconEditor({
	of,
	auto,
	open,
	onOpenChange,
}: {
	of: IconFor
	auto: (className: string) => ReactNode
	open: boolean
	onOpenChange: (o: boolean) => void
}) {
	const w = useCurrentWorkspace()
	const qc = useQueryClient()
	const id = useId()
	const saved = useIcon(of.kind, of.name)
	const [mode, setMode] = useState<Mode>('auto')
	const [src, setSrc] = useState('')
	const [glyph, setGlyph] = useState('globe')
	const [letters, setLetters] = useState('')
	const [color, setColor] = useState(0)
	const [reading, setReading] = useState(false)
	const [bad, setBad] = useState('')
	const latest = useRef(0)

	// Each opening starts from what is saved; a change elsewhere never overwrites an open draft.
	// biome-ignore lint/correctness/useExhaustiveDependencies: only opening starts the draft again.
	useEffect(() => {
		if (!open) return
		latest.current++
		setMode(saved?.mode ?? 'auto')
		setSrc(saved?.mode === 'upload' ? saved.src : '')
		setGlyph(saved?.mode === 'library' ? saved.glyph : 'globe')
		setLetters(saved?.mode === 'initials' ? saved.letters : of.name.trim().slice(0, 1).toUpperCase())
		setColor(saved?.mode === 'initials' ? saved.color : 0)
		setReading(false)
		setBad('')
		save.reset()
	}, [open])

	const typed = letters.trim()
	const draft: Drawn | undefined =
		mode === 'upload'
			? src
				? { mode, src }
				: undefined
			: mode === 'library'
				? { mode, glyph }
				: mode === 'initials'
					? { mode, letters: typed, color }
					: undefined
	const lettersOk = /^[\p{L}\p{N}]{1,2}$/u.test(typed)
	const ready = mode === 'auto' || (mode === 'upload' ? !!src && !reading : mode === 'library' || lettersOk)

	const pick = async (file: File | undefined) => {
		if (!file) return
		const turn = ++latest.current
		setReading(true)
		setBad('')
		try {
			const png = await squarePng(file)
			if (turn === latest.current) setSrc(png)
		} catch (e) {
			if (turn === latest.current) setBad((e as Error).message)
		} finally {
			if (turn === latest.current) setReading(false)
		}
	}

	const save = useMutation({
		mutationFn: async () => {
			const at = of.kind === 'app' ? { projectId: of.id } : of.kind === 'server' ? { serverId: of.id } : {}
			const body: NewIcon =
				mode === 'auto'
					? { ...at, mode }
					: mode === 'library'
						? { ...at, mode, glyph }
						: mode === 'initials'
							? { ...at, mode, letters: typed, color }
							: { ...at, mode, png: src.split(',')[1] ?? '' }
			// The image already saved, looked at and left as it was.
			if (mode === 'upload' && !src.startsWith('data:')) return
			await setIcon(w.id, body)
			await qc.invalidateQueries({ queryKey: ['icons', w.id] })
		},
		onSuccess: () => {
			onOpenChange(false)
			toast(`${TITLE[of.kind]} saved.`)
		},
	})
	const big = 'size-15.5 rounded-16'
	const show = (cls: string) =>
		draft ? <IconMark icon={draft} className={cls} fallback={auto(cls)} /> : auto(cls)

	return (
		<SidePanel
			open={open}
			onOpenChange={onOpenChange}
			icon="wand"
			context={of.name}
			title={TITLE[of.kind]}
			footer={
				<>
					<Button disabled={!ready || save.isPending} onClick={() => save.mutate()}>
						{save.isPending && <Spinner data-icon="inline-start" />}
						Save
					</Button>
					<Button variant="outline" onClick={() => onOpenChange(false)}>
						Cancel
					</Button>
				</>
			}
		>
			<div
				data-match="icon-preview"
				className="flex items-center gap-3.75 rounded-13 border border-line bg-sunken p-5"
			>
				{show(big)}
				<b className="min-w-0 flex-1 text-base font-name wrap-anywhere">{of.name}</b>
				<span aria-hidden className="flex items-end gap-2.5 @max-row-xs:hidden">
					{show('size-7.75 rounded-9')}
					{show('size-5 rounded-chip')}
				</span>
			</div>

			{/* biome-ignore lint/a11y/useSemanticElements: a row of toggle buttons, not form fields. */}
			<div
				role="group"
				aria-label="Where it comes from"
				className="my-4.5 flex gap-0.75 rounded-12 border border-line bg-fill p-1"
			>
				{MODES.map(([k, name, icon]) => (
					<button
						key={k}
						type="button"
						aria-pressed={mode === k}
						onClick={() => setMode(k)}
						className="flex min-h-14.5 min-w-0 flex-1 flex-col items-center justify-center gap-1.5 rounded-9 text-xs font-nav-on text-ink-2 hover:text-brand aria-pressed:bg-surface aria-pressed:text-brand aria-pressed:shadow-xs aria-pressed:ring-1 aria-pressed:ring-line"
					>
						<Glyph name={icon} />
						{name}
					</button>
				))}
			</div>

			{mode === 'auto' && <p className="text-ui text-ink-2">{AUTO[of.kind]}</p>}

			{mode === 'upload' && (
				<>
					<label
						onDragOver={(e) => e.preventDefault()}
						onDrop={(e) => {
							e.preventDefault()
							void pick(e.dataTransfer.files[0])
						}}
						className="relative flex min-h-33 cursor-pointer flex-col items-center justify-center gap-1.5 rounded-12 border border-dashed border-line-strong bg-sunken p-3 text-center focus-within:border-brand hover:bg-brand-soft"
					>
						{reading ? <Spinner /> : <Glyph name="upload" size="lg" className="text-brand" />}
						<b className="font-name">{src ? 'Replace the image' : 'Choose an image, or drop it here'}</b>
						<small className="text-note text-ink-3">PNG, SVG, WebP or ICO, up to 2 MB</small>
						<input
							type="file"
							aria-label="Choose an image"
							accept=".png,.svg,.webp,.ico"
							className="absolute inset-0 size-full cursor-pointer opacity-0"
							onChange={(e) => {
								void pick(e.target.files?.[0])
								// The same file can be chosen again after a mistake.
								e.target.value = ''
							}}
						/>
					</label>
					<p className="mt-2.5 text-note text-ink-3">
						A small copy is kept, not your file. Everyone in the workspace sees it.
					</p>
				</>
			)}

			{mode === 'library' && (
				// biome-ignore lint/a11y/useSemanticElements: toggle buttons, not form fields.
				<div role="group" aria-label="Library" className="grid grid-cols-5 gap-1.5 @max-row-xs:grid-cols-3">
					{Object.entries(LIBRARY).map(([k, x]) => (
						<button
							key={k}
							type="button"
							aria-pressed={glyph === k}
							onClick={() => setGlyph(k)}
							className="flex min-w-0 flex-col items-center gap-1.5 rounded-9 border border-transparent px-0.5 py-2.25 text-tag font-item text-ink-2 hover:bg-brand-soft hover:text-brand aria-pressed:border-brand aria-pressed:bg-brand-soft aria-pressed:text-brand"
						>
							<IconMark icon={{ mode: 'library', glyph: k }} className="size-8.5 rounded-9" />
							{x.title}
						</button>
					))}
				</div>
			)}

			{mode === 'initials' && (
				<div className="grid gap-5 text-ui">
					<div className="grid gap-1.5">
						<label htmlFor={`${id}-l`} className="font-medium">
							Initials
						</label>
						<Input
							id={`${id}-l`}
							value={letters}
							maxLength={2}
							autoComplete="off"
							className="w-24 uppercase"
							onChange={(e) => setLetters(e.target.value.toUpperCase())}
						/>
						{!lettersOk && <p className="text-note text-ink-3">One or two letters or numbers.</p>}
					</div>
					{/* biome-ignore lint/a11y/useSemanticElements: toggle buttons, not form fields. */}
					<div role="group" aria-label="Colour" className="grid gap-2">
						<span className="font-medium">Colour</span>
						<div className="flex flex-wrap gap-2.75 p-0.75">
							{COLOURS.map((c, i) => (
								<button
									key={c.name}
									type="button"
									aria-label={c.name}
									aria-pressed={color === i}
									onClick={() => setColor(i)}
									style={{ '--mark': c.css } as CSSProperties}
									className={cn(
										'mark-chosen grid size-7.75 place-items-center rounded-full',
										color === i && 'mark-picked',
									)}
								>
									{color === i && <Glyph name="check" size="sm" />}
								</button>
							))}
						</div>
					</div>
				</div>
			)}
			{bad && (
				<p role="alert" className="mt-3 text-note text-err-ink">
					{bad}
				</p>
			)}
			<FormError>{save.error?.message}</FormError>
		</SidePanel>
	)
}

/** The settings line that shows the icon and changes it, and the panel it opens. */
export function useIconLine(
	of: IconFor,
	auto: (className: string) => ReactNode,
	readonly?: string,
): { line: Line; panel: ReactNode } {
	const [open, setOpen] = useState(false)
	const icon = useIcon(of.kind, of.name)
	const cls = 'size-8.5 rounded-10'
	return {
		line: {
			k: 'icon',
			label: TITLE[of.kind],
			type: 'custom',
			tip: 'Everyone in the workspace sees it.',
			readonly,
			render: () => (
				<span className="flex items-center gap-3">
					{icon ? <IconMark icon={icon} className={cls} fallback={auto(cls)} /> : auto(cls)}
					{!readonly && (
						<Button
							size="sm"
							variant="outline"
							aria-label={`Change: ${TITLE[of.kind]}`}
							onClick={() => setOpen(true)}
						>
							Change
						</Button>
					)}
				</span>
			),
		},
		panel: <IconEditor of={of} auto={auto} open={open} onOpenChange={setOpen} />,
	}
}
