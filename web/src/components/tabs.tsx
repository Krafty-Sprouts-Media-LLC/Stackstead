// v6's page tabs (redesign/v6 .tabs): the sections of one area, under its
// header, the current one underlined (V7 .tabs: 40px tall, a 2px bar under the current one).
// The frame's second column lists the same sections (components/frame-sections.tsx, v10).

import { sectionIcon, useFrameSections } from '@/components/frame-sections'
import { Go } from '@/components/link'

/** One tab: its name, where it goes, and whether it is the page shown. */
export type Tab = [name: string, href: string, current: boolean]

/** A row of tabs. */
export function Tabs({ label, tabs }: { label: string; tabs: Tab[] }) {
	useFrameSections({
		label,
		items: tabs.map(([name, href, current]) => {
			const id = name.toLowerCase()
			return { id, name, href, current, icon: sectionIcon(id) }
		}),
	})
	return (
		<nav
			aria-label={label}
			className="mt-6.5 flex gap-0.5 overflow-x-auto overflow-y-hidden border-b border-line [scrollbar-width:none]"
		>
			{tabs.map(([name, href, current]) => (
				<Go
					key={name}
					href={href}
					aria-current={current ? 'page' : undefined}
					className="relative inline-flex h-10 shrink-0 items-center gap-1.75 px-2.75 font-medium whitespace-nowrap text-ink-3 transition-colors after:absolute after:inset-x-2 after:-bottom-px after:h-0.5 after:rounded-full hover:text-ink current:text-ink current:after:bg-ink"
				>
					{name}
				</Go>
			))}
		</nav>
	)
}
