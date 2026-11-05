// Section tabs under a page header (Overview, Metrics, Activity...).
import type { ReactNode } from 'react'

/** One tab. `count` shows a small number badge. */
export type TabItem = { id: string; label: string; icon?: ReactNode; count?: number }

/** Props for Tabs. */
export type TabsProps = { items: TabItem[]; value: string; onChange: (id: string) => void; label?: string }

/** A row of tabs; the active one is underlined. */
export function Tabs({ items, value, onChange, label = 'Sections' }: TabsProps) {
	return (
		<div role="tablist" aria-label={label} className="scroll-thin -mb-px flex gap-1 overflow-x-auto">
			{items.map((t) => {
				const active = t.id === value
				return (
					<button
						key={t.id}
						type="button"
						role="tab"
						aria-selected={active}
						onClick={() => onChange(t.id)}
						className={`flex shrink-0 items-center gap-1.5 border-b-2 px-2.5 py-2 text-[13px] font-medium ${
							active
								? 'border-zinc-900 text-zinc-900 dark:border-zinc-100 dark:text-zinc-100'
								: 'border-transparent text-zinc-500 hover:text-zinc-800 dark:hover:text-zinc-200'
						}`}
					>
						{t.icon}
						{t.label}
						{t.count != null && (
							<span className="rounded bg-zinc-100 px-1 text-[11px] text-zinc-600 dark:bg-zinc-800 dark:text-zinc-300">
								{t.count}
							</span>
						)}
					</button>
				)
			})}
		</div>
	)
}
