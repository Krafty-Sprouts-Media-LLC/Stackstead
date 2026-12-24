// What a Settings page's groups belong to, beside them (redesign/v10 preferences.js context82):
// a short card of links to the server, the address, the code and the rest.
// Tokens only: src/test/drift.test.ts holds this file to it.
import type { ReactNode } from 'react'
import { Glyph, type GlyphName } from '@/components/glyph'
import { Go } from '@/components/link'
import { Panel } from '@/components/panel'

/** One link of the card: what it is, its value, and where it goes. */
export interface AsideLink {
	name?: string
	value: string
	href: string
	icon: GlyphName
}

/** The card. */
export function SettingsAside({
	title,
	icon,
	children,
	links,
}: {
	title: string
	icon: GlyphName
	/** Over the links: a server's load, a part's state. */
	children?: ReactNode
	links: AsideLink[]
}) {
	return (
		<Panel
			label={title}
			match="context"
			title={
				<>
					<Glyph name={icon} className="size-4.5 shrink-0 text-brand" />
					<span className="min-w-0 wrap-anywhere">{title}</span>
				</>
			}
		>
			<div className="border-t border-line">
				{children}
				{links.map((l) => (
					<Go
						key={l.href + l.value}
						href={l.href}
						data-match="context-link"
						className="flex items-center gap-3 px-5.5 py-3.5 text-more transition-colors not-first:border-t not-first:border-line last:rounded-b-card hover:bg-fill hover:text-brand max-page:px-4"
					>
						<Glyph name={l.icon} className="size-4.5 shrink-0 text-brand" />
						<span className="grid min-w-0 flex-1 gap-0.75">
							{l.name && <small className="text-fine leading-4.5 text-ink-3">{l.name}</small>}
							<b className="font-medium wrap-anywhere">{l.value}</b>
						</span>
						<Glyph name="right" size="sm" className="shrink-0 text-ink-3" />
					</Go>
				))}
			</div>
		</Panel>
	)
}
