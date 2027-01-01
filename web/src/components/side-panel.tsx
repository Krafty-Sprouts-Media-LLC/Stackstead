// A panel that slides in at the right (redesign/v10-refresh drawers.css): an icon, where you are and what
// this is, a body that scrolls on its own, and what to do at the foot. Every side panel is this one, so
// they open, read and close the same way.
import type { ReactNode, RefObject } from 'react'
import { Glyph, type GlyphName } from '@/components/glyph'
import { Button } from '@/components/ui/button'
import {
	Sheet,
	SheetClose,
	SheetContent,
	SheetDescription,
	SheetFooter,
	SheetTitle,
} from '@/components/ui/sheet'
import { cn } from '@/lib/utils'

/** The heading: an icon, a small line on where you are, the title, and what closes it. The assistant has it too. */
export function PanelHeading({
	icon,
	context,
	title,
	close,
}: {
	icon: GlyphName
	context?: ReactNode
	title: ReactNode
	/** The buttons at the right, the closing one last. */
	close: ReactNode
}) {
	return (
		<header
			data-match="slide-head"
			className="flex flex-none items-center gap-3.5 border-b border-line bg-surface px-slide py-5.25 max-sm:gap-2.5 max-sm:py-3.75"
		>
			<span
				aria-hidden
				className="grid size-10.5 shrink-0 place-items-center rounded-12 bg-brand-soft text-brand max-sm:size-8.75 max-sm:rounded-10"
			>
				<Glyph name={icon} size="lg" />
			</span>
			<div className="min-w-0 wrap-anywhere">
				{context && <div className="text-note text-ink-3">{context}</div>}
				<div className="mt-0.5 text-slide font-title8 tracking-slide max-sm:text-slide-s">{title}</div>
			</div>
			<div className="ml-auto flex flex-none items-center gap-1">{close}</div>
		</header>
	)
}

/** The panel. */
export function SidePanel({
	open,
	onOpenChange,
	icon,
	context,
	title,
	description,
	label,
	wide,
	beside,
	footer,
	focus,
	children,
}: {
	open: boolean
	onOpenChange: (open: boolean) => void
	icon: GlyphName
	/** Where you are: the app, the server, or the group of settings. */
	context?: ReactNode
	title: ReactNode
	/** A line under the heading, read out with it. */
	description?: ReactNode
	/** Its name for a screen reader, when its title is not enough. */
	label?: string
	/** For a table. */
	wide?: boolean
	/** The page stays readable beside it (#986). */
	beside?: boolean
	footer?: ReactNode
	/** Where the keyboard starts; else the first control. */
	focus?: RefObject<HTMLElement | null>
	children: ReactNode
}) {
	return (
		<Sheet open={open} onOpenChange={onOpenChange}>
			<SheetContent
				side="right"
				showCloseButton={false}
				aria-label={label}
				initialFocus={focus}
				overlayClassName={
					beside ? 'bg-transparent supports-backdrop-filter:backdrop-blur-none' : 'bg-slide-veil'
				}
				className={cn(
					'w-full gap-0 overflow-hidden leading-start tracking-body shadow-slide',
					wide ? 'sm:max-w-3xl' : 'sm:max-w-131',
				)}
			>
				<PanelHeading
					icon={icon}
					context={context}
					title={
						<SheetTitle className="text-slide font-title8 tracking-slide max-sm:text-slide-s">
							{title}
						</SheetTitle>
					}
					close={
						<SheetClose
							render={
								<Button variant="outline" size="icon" aria-label="Close">
									<Glyph name="x" size="sm" />
								</Button>
							}
						/>
					}
				/>
				<div
					data-match="slide-body"
					className="scroll-thin @container min-h-0 flex-1 overflow-y-auto overscroll-contain p-slide"
				>
					{description && <SheetDescription className="mb-4 leading-normal">{description}</SheetDescription>}
					{children}
				</div>
				{footer && (
					<SheetFooter
						data-match="slide-foot"
						className="mt-0 flex-none flex-row flex-wrap items-center justify-start gap-2.5 border-t border-line bg-surface px-slide py-4 empty:hidden"
					>
						{footer}
					</SheetFooter>
				)}
			</SheetContent>
		</Sheet>
	)
}
