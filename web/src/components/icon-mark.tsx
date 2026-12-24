// A chosen icon, drawn (redesign/v10-refresh identity.js drawMark82; #2162): an uploaded image, an
// icon of the library or initials, filling the size its place gives it. Decoration: the name it
// stands for is always written beside it.
import { useQuery } from '@tanstack/react-query'
import { type CSSProperties, useState } from 'react'
import { iconsQuery, imageUrl, type SavedIcon } from '@/api/icons'
import { Glyph } from '@/components/glyph'
import { COLOURS, LIBRARY } from '@/components/mark-library'
import { cn } from '@/lib/utils'
import { useWorkspace } from '@/workspace'

/** An icon as it is drawn; `src` is where an uploaded image is, or the image itself before it is saved. */
export type Drawn =
	| { mode: 'upload'; src: string }
	| { mode: 'library'; glyph: string }
	| { mode: 'initials'; letters: string; color: number }

/** What someone chose for this app, server or workspace; undefined while nothing was. */
export function useIcon(kind: SavedIcon['kind'], name?: string): Drawn | undefined {
	const ws = useWorkspace()?.id ?? ''
	const icons = useQuery({ ...iconsQuery(ws), enabled: !!ws })
	const i = icons.data?.find((x) => x.kind === kind && (kind === 'workspace' || x.name === name))
	if (!i) return undefined
	if (i.mode === 'upload') return i.image ? { mode: 'upload', src: imageUrl(ws, i.image) } : undefined
	if (i.mode === 'library')
		return i.glyph && LIBRARY[i.glyph] ? { mode: 'library', glyph: i.glyph } : undefined
	return { mode: 'initials', letters: i.letters ?? '', color: i.color }
}

/** The icon; className gives its size and corners. `fallback` shows if an image cannot be loaded. */
export function IconMark({
	icon,
	className,
	fallback = null,
}: {
	icon: Drawn
	className?: string
	fallback?: React.ReactNode
}) {
	const [broken, setBroken] = useState<string>()
	const box = 'grid shrink-0 place-items-center overflow-hidden'
	if (icon.mode === 'upload') {
		if (broken === icon.src) return fallback
		return (
			<span aria-hidden data-icon="upload" className={cn(box, 'shadow-line', className)}>
				<img src={icon.src} alt="" onError={() => setBroken(icon.src)} className="size-full object-contain" />
			</span>
		)
	}
	const lib = icon.mode === 'library' ? LIBRARY[icon.glyph] : undefined
	const css = icon.mode === 'initials' ? COLOURS[icon.color]?.css : lib?.css
	return (
		<span
			aria-hidden
			data-icon={icon.mode}
			style={{ '--mark': css } as CSSProperties}
			className={cn(box, 'mark-chosen', className)}
		>
			{icon.mode === 'initials' ? (
				<span className="mark-letter">{icon.letters}</span>
			) : lib?.glyph ? (
				<Glyph name={lib.glyph} className="size-17/25" />
			) : (
				<svg viewBox="0 0 24 24" aria-hidden="true" className="size-17/20" fill="none" stroke="currentColor">
					{lib?.paths?.map((p) => (
						<path
							key={p.d}
							d={p.d}
							fill={p.solid ? 'currentColor' : undefined}
							stroke={p.solid ? 'none' : p.stroke}
							strokeWidth={p.width ?? 1.6}
							strokeLinecap="round"
							strokeLinejoin="round"
						/>
					))}
				</svg>
			)}
		</span>
	)
}

/** The server symbol, for a server with no icon chosen. */
export function ServerSymbol({
	className,
	glyph = 'size-4',
	match,
}: {
	className?: string
	glyph?: string
	match?: string
}) {
	return (
		<span
			aria-hidden
			data-match={match}
			className={cn('grid shrink-0 place-items-center bg-brand-soft text-brand', className)}
		>
			<Glyph name="server" className={glyph} />
		</span>
	)
}

/** A server's mark (redesign/v10 serverMark82): what was chosen, else its icon on the brand's soft tile. className sizes the tile, glyph the icon in it. */
export function ServerMark({
	name,
	className,
	glyph = 'size-4',
	match,
}: {
	name?: string
	className?: string
	glyph?: string
	match?: string
}) {
	const icon = useIcon('server', name)
	const own = <ServerSymbol className={className} glyph={glyph} match={match} />
	return icon ? <IconMark icon={icon} className={className} fallback={own} /> : own
}

export const initials = (name: string) =>
	name
		.split(/\s+/)
		.filter((w) => /^[\p{L}\p{N}]/u.test(w))
		.slice(0, 2)
		.map((w) => w[0].toUpperCase())
		.join('') || '?'

/** The workspace's own mark while no logo is chosen: its initials. */
export function WorkspaceLetters({ name, className }: { name: string; className?: string }) {
	return (
		<span
			aria-hidden
			data-match="logo"
			className={cn(
				'grid shrink-0 place-items-center bg-rail-on text-xs font-tile tracking-tile text-rail-bright',
				className,
			)}
		>
			{initials(name)}
		</span>
	)
}

/** The workspace's logo: the one chosen (#2162), else its initials. */
export function WorkspaceLogo({ name, className }: { name: string; className?: string }) {
	const icon = useIcon('workspace')
	const own = <WorkspaceLetters name={name} className={className} />
	return icon ? <IconMark icon={icon} className={className} fallback={own} /> : own
}
