// V7's Settings (redesign/v7 views/settings7.js settingsPane7): a rail of groups,
// every group on one page, each a heading and one line on the left and its rows on
// a card on the right, so a wide screen is used. The rail finds a setting, shows only
// what was changed, and follows the scroll. A line the server cannot do yet is not
// drawn (no "Coming soon"). Built on the same lines as the settings engine.
import { type ReactNode, useEffect, useId, useRef, useState } from 'react'
import { useOptionalAssistant } from '@/assistant/useAssistant'
import { FindBox } from '@/components/find-box'
import { GroupNames } from '@/components/section'
import { Tag } from '@/components/tag'
import { Switch } from '@/components/ui/switch'
import { cn } from '@/lib/utils'
import { changed, SettingLine, type SettingsSection } from '@/routes/settings/engine'

/** The lines a group really has: what is not built is left out. */
const built = (s: SettingsSection) => (s.lines ?? []).filter((l) => !l.soon)

/** The page: `current` is the group the address names, scrolled to once. */
export function SettingsPane7({
	sections,
	current,
	intro,
	thing,
}: {
	sections: SettingsSection[]
	current?: string
	/** A line over the groups (the page's own heading block). */
	intro?: ReactNode
	/** What the settings belong to, named when nothing is changed: "Everything in Harbour is still on its default." */
	thing?: string
}) {
	const [q, setQ] = useState('')
	const [only, setOnly] = useState(false)
	const [on, setOn] = useState<string | undefined>(current ?? sections[0]?.id)
	const onlyId = useId()
	const assistant = useOptionalAssistant()
	const find = q.trim().toLowerCase()
	const wide = !!find || only
	const total = sections.reduce((n, s) => n + built(s).filter(changed).length, 0)
	const root = useRef<HTMLDivElement>(null)

	// Scroll to the group the address names, once per address.
	useEffect(() => {
		if (!current) return
		document.getElementById(`s7-${current}`)?.scrollIntoView?.({ block: 'start' })
	}, [current])

	// The rail follows the scroll: the group whose heading is nearest the top is marked.
	useEffect(() => {
		const spy = () => {
			const secs = [...(root.current?.querySelectorAll<HTMLElement>('[data-sec]') ?? [])].filter((e) =>
				e.classList.contains('s7-sec'),
			)
			if (!secs.length) return
			let cur = secs[0]
			for (const s of secs) if (s.getBoundingClientRect().top < window.innerHeight * 0.35) cur = s
			setOn(cur.dataset.sec)
		}
		document.addEventListener('scroll', spy, true)
		return () => document.removeEventListener('scroll', spy, true)
	}, [])

	const groups = sections
		.map((sec) => {
			if (sec.custom) return wide ? null : { sec, lines: null }
			let ls = built(sec)
			if (find) ls = ls.filter((l) => `${l.label} ${l.tip ?? ''} ${sec.name}`.toLowerCase().includes(find))
			if (only) ls = ls.filter(changed)
			return ls.length ? { sec, lines: ls } : null
		})
		.filter((g): g is NonNullable<typeof g> => g !== null)

	return (
		<div ref={root} className="mt-6.5 grid grid-cols-1 gap-x-14 lg:grid-cols-settings">
			<aside
				aria-label="Settings"
				className="sticky top-5 grid max-h-rail gap-2.5 self-start overflow-y-auto p-0.5 max-lg:static"
			>
				<FindBox label="Find a setting" value={q} onChange={setQ} />
				<div className="flex h-7.5 items-center gap-2.25 text-more text-ink-2">
					<Switch id={onlyId} checked={only} onCheckedChange={(v: boolean) => setOnly(v)} />
					<label htmlFor={onlyId}>Only what I changed</label>
					{total > 0 && <Tag className="ml-auto bg-brand-soft text-brand tabular-nums">{total}</Tag>}
				</div>
				<nav
					aria-label="Groups"
					className={cn(
						'mt-2 grid gap-px border-t border-line pt-3.5 transition-opacity',
						wide && 'opacity-50',
					)}
				>
					<div className="mt-0.75 mb-2 grid gap-px">
						{sections
							.filter((sec) => sec.custom || built(sec).length > 0)
							.map((sec) => {
								const Icon = sec.icon
								const n = built(sec).filter(changed).length
								return (
									<button
										key={sec.id}
										type="button"
										data-sec={sec.id}
										aria-current={!wide && on === sec.id ? 'true' : undefined}
										onClick={() =>
											document
												.getElementById(`s7-${sec.id}`)
												?.scrollIntoView?.({ behavior: 'smooth', block: 'start' })
										}
										className={cn(
											'flex h-7.25 items-center rounded-md px-2.5 text-left text-more text-ink-3 transition-colors hover:bg-fill hover:text-ink aria-current:bg-fill aria-current:font-medium aria-current:text-ink',
											sec.id === 'danger' && 'text-err-ink',
										)}
									>
										<Icon className="size-3.75" />
										<span className="ml-2 min-w-0 truncate">{sec.name}</span>
										{n > 0 && (
											<span
												role="img"
												aria-label={`${n} changed`}
												className="ml-auto size-1.5 rounded-dot bg-brand"
											/>
										)}
									</button>
								)
							})}
					</div>
				</nav>
			</aside>
			<div className="@container min-w-0 pb-tail">
				{intro}
				{groups.length === 0 ? (
					<p className="py-9 text-center text-ink-3">
						{only && !find
							? `Everything ${thing ? `in ${thing}` : 'here'} is still on its default.`
							: 'No setting called that.'}
						{find && assistant && (
							<>
								{' '}
								<button
									type="button"
									className="font-medium text-brand hover:underline"
									onClick={() =>
										assistant.shortcut(
											{ label: 'Settings', context: { kind: 'dock' } },
											`Is there a setting for "${q.trim()}"?`,
										)
									}
								>
									Ask the assistant
								</button>
							</>
						)}
					</p>
				) : (
					groups.map(({ sec, lines }) => (
						<section
							key={sec.id}
							id={`s7-${sec.id}`}
							data-sec={sec.id}
							aria-label={sec.name}
							className="s7-sec grid scroll-mt-4 grid-cols-1 gap-3 border-b border-line py-7.5 last:border-b-0 @sec:grid-cols-sec @sec:gap-12"
						>
							<div>
								<h2
									className={cn(
										'flex items-center gap-1.75 text-sec font-semibold tracking-h2',
										sec.id === 'danger' && 'text-err-ink',
									)}
								>
									{sec.name}
								</h2>
								{sec.tip && <p className="mt-1.25 max-w-75 text-more text-ink-3">{sec.tip}</p>}
							</div>
							<div
								className={cn(
									'min-w-0 rounded-card bg-bg px-5.5 py-0.5',
									sec.id === 'danger' ? 'shadow-danger' : 'ring-1 ring-line ring-inset',
								)}
							>
								{lines === null ? (
									<GroupNames.Provider value={[sec.name, ...(sec.alias ?? [])]}>
										{sec.custom}
									</GroupNames.Provider>
								) : (
									lines.map((l) => <SettingLine key={l.k} l={l} />)
								)}
							</div>
						</section>
					))
				)}
			</div>
		</div>
	)
}
