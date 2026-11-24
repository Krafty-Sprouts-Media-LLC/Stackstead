// v6's page tabs (redesign/v6 .tabs): the sections of one area, under its
// header, the current one underlined.
import { Go } from '@/components/link'

/** One tab: its name, where it goes, and whether it is the page shown. */
export type Tab = [name: string, href: string, current: boolean]

/** A row of tabs. */
export function Tabs({ label, tabs }: { label: string; tabs: Tab[] }) {
	return (
		<nav
			aria-label={label}
			className="mt-5 flex gap-1 overflow-x-auto overflow-y-hidden border-b border-line"
		>
			{tabs.map(([name, href, current]) => (
				<Go
					key={name}
					href={href}
					aria-current={current ? 'page' : undefined}
					className="-mb-px shrink-0 border-b-2 border-transparent px-2.5 py-2.5 text-ui font-medium whitespace-nowrap text-ink-3 hover:text-ink current:border-ink current:text-ink"
				>
					{name}
				</Go>
			))}
		</nav>
	)
}
