// The settings groups in the page's own column (redesign/v10 preferences.js prefsMenu82,
// interiors.css .prefnav82): the groups of what is open, what stops or deletes it last, and an
// app's parts with their state. Drawn by the frame's column (shell/local-nav.tsx); a page drawn
// without a frame, as in a test, draws it itself.
// Tokens only: src/test/drift.test.ts holds this file to it.
import { Dot } from '@/components/dot'
import type { FrameSettings, SettingsGroupLink, SettingsPartLink } from '@/components/frame-sections'
import { Glyph } from '@/components/glyph'
import { Go } from '@/components/link'
import { cn } from '@/lib/utils'
import { AppTile } from '@/routes/apps/app-header'

const ITEM =
	'group mb-0.5 flex min-h-9.5 max-side:min-h-10 w-full items-center gap-2.75 rounded-8 px-2.75 py-1.5 text-left text-more font-item text-ink-2 transition-colors hover:bg-fill hover:text-ink short:min-h-8.5 shorter:min-h-8'
const NAME = 'min-w-0 flex-1 leading-sh wrap-anywhere'
const HEAD =
	'mx-1.5 mb-1 flex items-center gap-1.75 px-1.25 pb-1.25 text-cap-s font-semibold tracking-side-cap text-ink-3 uppercase'

function Group({ g, onPick }: { g: SettingsGroupLink; onPick?: () => void }) {
	return (
		<Go
			href={g.href}
			onClick={onPick}
			aria-current={g.current ? 'page' : undefined}
			data-match={g.current ? 'item-on' : 'item'}
			className={cn(
				ITEM,
				g.danger
					? 'mt-3.75 text-err-ink hover:bg-err-soft hover:text-err-ink current:bg-err-soft current:font-item-on'
					: 'current:bg-brand-soft current:font-item-on current:text-brand',
			)}
		>
			<Glyph
				name={g.icon}
				className={cn('size-4 shrink-0', g.danger ? 'text-err-ink' : 'text-ink-3 group-current:text-brand')}
			/>
			<span className={NAME}>{g.name}</span>
			{g.changed && (
				<span
					role="img"
					aria-label="changed"
					title="Changed from defaults"
					className="size-1.75 shrink-0 rounded-dot bg-brand"
				/>
			)}
		</Go>
	)
}

/** One of an app's parts, with its state. */
function Part({ p, onPick }: { p: SettingsPartLink; onPick?: () => void }) {
	return (
		<Go href={p.href} onClick={onPick} data-match="item" className={ITEM}>
			<Glyph name={p.icon} className="size-4 shrink-0 text-ink-3" />
			<span className={NAME}>{p.name}</span>
			<span role="img" aria-label={p.word} title={p.word}>
				<Dot tone={p.tone} className="size-1.75" />
			</span>
		</Go>
	)
}

/**
 * An app's settings, or one part's (#2196): the groups of the thing open are in one box under its
 * name, with what stops or deletes it last; the whole app and the other parts are apart, below.
 */
function OwnMenu({ menu, onPick }: { menu: FrameSettings; onPick?: () => void }) {
	const { own, up, groups } = menu
	const parts = menu.parts?.filter((p) => !p.current) ?? []
	if (!own) return null
	const head = cn(HEAD, 'mt-4.25 min-h-9 border-t border-line pt-2.25')
	return (
		<>
			<section
				data-match="own"
				aria-label={`${own.name}: settings`}
				className="mt-1 mb-3 rounded-12 border border-line bg-fill px-1.5 pt-2 pb-1.75"
			>
				<header className="flex items-center gap-2.25 px-2 pt-1 pb-2.25">
					{own.app ? (
						<AppTile name={own.app} mark />
					) : (
						<Glyph name={own.icon ?? 'box'} className="size-5 shrink-0 text-ink-2" />
					)}
					<div className="min-w-0">
						<h3 className="text-ui leading-snug font-semibold wrap-anywhere text-ink">{own.name}</h3>
						<p className="text-fine text-ink-3">{own.sub}</p>
					</div>
				</header>
				<ul aria-label="Groups">
					{[...groups.filter((g) => !g.danger), ...groups.filter((g) => g.danger)].map((g) => (
						<li key={g.id}>
							<Group g={g} onPick={onPick} />
						</li>
					))}
				</ul>
			</section>
			{up && (
				<>
					<h3 data-match="local-h" className={head}>
						The whole app
					</h3>
					<Go href={up.href} onClick={onPick} data-match="item" className={ITEM}>
						<Glyph name="apps" className="size-4 shrink-0 text-ink-3" />
						<span className={NAME}>{up.name}</span>
					</Go>
				</>
			)}
			{parts.length > 0 && (
				<>
					<h3 data-match="local-h" className={head}>
						{up ? 'Another part' : 'Settings of one part'}
					</h3>
					<ul aria-label="Parts">
						{parts.map((p) => (
							<li key={p.id}>
								<Part p={p} onPick={onPick} />
							</li>
						))}
					</ul>
				</>
			)}
		</>
	)
}

/** The menu. */
export function SettingsMenu({ menu, onPick }: { menu: FrameSettings; onPick?: () => void }) {
	if (menu.own) return <OwnMenu menu={menu} onPick={onPick} />
	const danger = menu.groups.filter((g) => g.danger)
	return (
		<>
			<h3 data-match="local-h" className={cn(HEAD, 'mt-0.5 min-h-6')}>
				{menu.heading}
			</h3>
			<ul aria-label="Groups">
				{menu.groups
					.filter((g) => !g.danger)
					.map((g) => (
						<li key={g.id}>
							<Group g={g} onPick={onPick} />
						</li>
					))}
			</ul>
			{danger.map((g) => (
				<Group key={g.id} g={g} onPick={onPick} />
			))}
		</>
	)
}
