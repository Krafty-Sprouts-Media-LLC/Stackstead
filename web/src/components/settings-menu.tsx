// The settings groups in the page's own column (redesign/v10 preferences.js prefsMenu82,
// interiors.css .prefnav82): the groups of what is open, an app's parts with their state, and
// Danger zone last, on its own. Drawn by the frame's column (shell/local-nav.tsx); a page drawn
// without a frame, as in a test, draws it itself.
// Tokens only: src/test/drift.test.ts holds this file to it.
import { Dot } from '@/components/dot'
import type { FrameSettings, SettingsGroupLink } from '@/components/frame-sections'
import { Glyph } from '@/components/glyph'
import { Go } from '@/components/link'
import { cn } from '@/lib/utils'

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
			data-v7={g.current ? 'item-on' : 'item'}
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

/** The menu. */
export function SettingsMenu({ menu, onPick }: { menu: FrameSettings; onPick?: () => void }) {
	const danger = menu.groups.filter((g) => g.danger)
	return (
		<>
			{menu.up && (
				<Go href={menu.up.href} onClick={onPick} data-v7="item" className={ITEM}>
					<Glyph name="left" className="size-4 shrink-0 text-ink-3" />
					<span className={NAME}>{menu.up.name}</span>
				</Go>
			)}
			<h3
				data-v7="local-h"
				className={cn(HEAD, menu.up ? 'mt-4.25 min-h-9 border-t border-line pt-2.25' : 'mt-0.5 min-h-6')}
			>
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
			{menu.parts && menu.parts.length > 0 && (
				<>
					<h3 data-v7="local-h" className={cn(HEAD, 'mt-4.25 min-h-9 border-t border-line pt-2.25')}>
						Parts <span className="text-mini tracking-normal">{menu.parts.length}</span>
					</h3>
					<ul aria-label="Parts">
						{menu.parts.map((p) => (
							<li key={p.id}>
								<Go
									href={p.href}
									onClick={onPick}
									aria-current={p.current ? 'location' : undefined}
									data-v7="item"
									className={cn(ITEM, 'aria-[current=location]:bg-fill aria-[current=location]:text-ink')}
								>
									<Glyph name={p.icon} className="size-4 shrink-0 text-ink-3" />
									<span className={cn(NAME, p.current && 'font-semibold')}>{p.name}</span>
									<span role="img" aria-label={p.word} title={p.word}>
										<Dot tone={p.tone} className="size-1.75" />
									</span>
								</Go>
							</li>
						))}
					</ul>
				</>
			)}
			{danger.map((g) => (
				<Group key={g.id} g={g} onPick={onPick} />
			))}
		</>
	)
}
