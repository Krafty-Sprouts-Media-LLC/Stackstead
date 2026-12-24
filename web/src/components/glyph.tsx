// The drawing's line icon (the v7 drawing ic()): its own shapes, at its sizes.
import { createElement, type SVGProps } from 'react'
import { cn } from '@/lib/utils'
import { GLYPHS } from './glyph-shapes'

export type GlyphName = keyof typeof GLYPHS

/** One of the drawing's icons; sm is 15px, lg 22px, else 18px. */
export function Glyph({
	name,
	size,
	className,
	label,
	...rest
}: {
	name: GlyphName
	size?: 'sm' | 'lg'
	className?: string
	/** Read out instead of hidden, when the icon alone says something. */
	label?: string
} & Omit<SVGProps<SVGSVGElement>, 'name'>) {
	return (
		<svg
			viewBox="0 0 24 24"
			data-glyph={name}
			aria-hidden={label ? undefined : true}
			aria-label={label}
			role={label ? 'img' : undefined}
			{...rest}
			className={cn('icon', size === 'sm' && 'icon-sm', size === 'lg' && 'icon-lg', className)}
		>
			{GLYPHS[name].map(([tag, attrs], i) =>
				// biome-ignore lint/suspicious/noArrayIndexKey: an icon's shapes never move.
				createElement(tag, { key: i, ...attrs }),
			)}
		</svg>
	)
}
