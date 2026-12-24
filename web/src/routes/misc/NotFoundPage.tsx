// Shown for an address the dashboard does not have, or that this person may not open (the same answer,
// so it never says which), as v10 draws it (redesign/v10-refresh refresh-tools.js VIEWS.notfound).
import { Link } from '@tanstack/react-router'
import { Glyph } from '@/components/glyph'
import { Button } from '@/components/ui/button'
import { useOpenFind } from '@/shell/find'

const TILE = 'size-12 shrink-0 rounded-14 border border-line bg-surface p-2.75'
const LINE = 'w-17.5 border-t-2 border-dashed border-line-strong'

/** The not-found page. */
export function NotFoundPage() {
	const find = useOpenFind()
	return (
		<section data-match="lost" className="mx-auto mt-lost max-w-122.5 text-center tracking-body">
			<div aria-hidden className="mb-8 flex items-center justify-center gap-2.5 text-ink-3">
				<Glyph name="layers" className={TILE} />
				<span className={LINE} />
				<Glyph
					name="compass"
					className="size-16 shrink-0 rounded-20 bg-brand p-3.5 text-brand-ink ring-9 ring-brand-soft"
				/>
				<span className={LINE} />
				<Glyph name="server" className={TILE} />
			</div>
			<p data-match="lost-code" className="text-more font-semibold text-brand">
				404
			</p>
			<h1 data-match="lost-title" className="my-2.5 text-page font-hello tracking-title8">
				This page is unavailable
			</h1>
			<p data-match="lost-text" className="text-sec leading-lost text-ink-2">
				The link may be out of date, mistyped, or belong to a workspace you are not in.
			</p>
			<div className="mt-6.5 flex flex-wrap justify-center gap-2.5">
				<Button variant={find ? 'outline' : 'default'} nativeButton={false} render={<Link to="/" />}>
					<Glyph name="home" size="sm" />
					Overview
				</Button>
				{find && (
					<Button onClick={find}>
						<Glyph name="search" size="sm" />
						Search workspace
					</Button>
				)}
			</div>
		</section>
	)
}
