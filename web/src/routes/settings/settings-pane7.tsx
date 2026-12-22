// V7's Settings (redesign/v7 views/settings7.js settingsPane7): a rail of groups,
// every group on one page, each a heading and one line on the left and its rows on
// a card on the right, so a wide screen is used. The rail finds a setting, shows only
// what was changed, and follows the scroll. A line the server cannot do yet is not
// drawn (no "Coming soon"). Built on the same lines as the settings engine.
import { type ReactNode, useEffect, useRef, useState } from 'react'
import { useOptionalAssistant } from '@/assistant/useAssistant'
import { FindBox } from '@/components/find-box'
import { Glyph } from '@/components/glyph'
import { Go } from '@/components/link'
import { GroupNames } from '@/components/section'
import { Tag } from '@/components/tag'
import { cn } from '@/lib/utils'
import { changed, SettingLine, type SettingsSection } from '@/routes/settings/engine'

/** The lines a group really has: what is not built is left out. */
const built = (s: SettingsSection) => (s.lines ?? []).filter((l) => !l.soon)

/** One thing the rail lists (an app's Settings: the app, then each part), opening its own groups. */
export type RailThing = {
	id: string
	label: string
	/** Its dot or tile, before the name. */
	mark: ReactNode
	href: string
	/** How many of its settings were changed. */
	changed: number
}

/** The page: `current` is the group the address names, scrolled to once. */
export function SettingsPane7({
	sections,
	current,
	intro,
	thing,
	things,
	open,
	everywhere,
}: {
	sections: SettingsSection[]
	current?: string
	/** A line over the groups (the page's own heading block). */
	intro?: ReactNode
	/** What the settings belong to, named when nothing is changed: "Everything in Harbour is still on its default." */
	thing?: string
	/**
	 * An app's rail (redesign/v7 settings7.js .s7-things): the app first, then "Its parts", the open
	 * one with its groups under it. Without it the rail lists the groups alone (the workspace's).
	 */
	things?: RailThing[]
	/** The thing open, by id. */
	open?: string
	/** Finding and Only what I changed look here, every thing's groups named for whose they are. */
	everywhere?: SettingsSection[]
}) {
	const [q, setQ] = useState('')
	const [only, setOnly] = useState(false)
	const [on, setOn] = useState<string | undefined>(current ?? sections[0]?.id)
	const assistant = useOptionalAssistant()
	const find = q.trim().toLowerCase()
	const wide = !!find || only
	const total = sections.reduce((n, s) => n + built(s).filter(changed).length, 0)
	const root = useRef<HTMLDivElement>(null)

	// Another thing opened: its first group is the one marked until the page scrolls.
	// biome-ignore lint/correctness/useExhaustiveDependencies: only when another thing opens, not on every new list.
	useEffect(() => {
		if (open !== undefined) setOn(current ?? sections[0]?.id)
	}, [open])

	// Scroll to the group the address names, once per address.
	useEffect(() => {
		if (!current) return
		document.getElementById(`s7-${current}`)?.scrollIntoView?.({ block: 'start' })
	}, [current])

	// The rail follows the scroll: the group whose heading is nearest the top is marked,
	// and the last one once the page reaches its end (redesign/v7 settings7.js s7Spy), since a
	// short last group never scrolls up that far.
	useEffect(() => {
		const spy = (e: Event) => {
			const secs = [...(root.current?.querySelectorAll<HTMLElement>('[data-sec]') ?? [])].filter((e) =>
				e.classList.contains('s7-sec'),
			)
			if (!secs.length) return
			let cur = secs[0]
			for (const s of secs) if (s.getBoundingClientRect().top < window.innerHeight * 0.35) cur = s
			const sc = e.target instanceof HTMLElement ? e.target : document.scrollingElement
			// Only the page's own scroll counts: the rail scrolls too, on a short screen.
			const page = sc && root.current && sc.contains(root.current)
			if (page && sc.scrollHeight > sc.clientHeight && sc.scrollTop + sc.clientHeight >= sc.scrollHeight - 4)
				cur = secs[secs.length - 1]
			setOn(cur.dataset.sec)
		}
		document.addEventListener('scroll', spy, true)
		return () => document.removeEventListener('scroll', spy, true)
	}, [])

	const groups = (wide && everywhere ? everywhere : sections)
		.map((sec) => {
			if (sec.custom) return wide ? null : { sec, lines: null }
			let ls = built(sec)
			if (find)
				ls = ls.filter((l) =>
					`${l.label} ${l.tip ?? ''} ${sec.name} ${sec.whose ?? ''}`.toLowerCase().includes(find),
				)
			if (only) ls = ls.filter(changed)
			return ls.length ? { sec, lines: ls } : null
		})
		.filter((g): g is NonNullable<typeof g> => g !== null)

	return (
		<div ref={root} data-v7="s7" className="mt-6.5 grid grid-cols-1 gap-x-14 gap-y-0 lg:grid-cols-settings">
			<aside
				aria-label="Settings"
				data-v7="s7-rail"
				className="sticky top-5 grid max-h-rail gap-2.5 self-start overflow-y-auto p-0.5 max-lg:static max-lg:max-h-none max-lg:grid-cols-fold max-lg:items-center"
			>
				<FindBox label="Find a setting" value={q} onChange={setQ} className="w-full" />
				<button
					type="button"
					data-v7="s7-only"
					aria-pressed={only}
					onClick={() => setOnly(!only)}
					className="group/only flex h-7.5 items-center gap-2.25 text-more text-ink-2"
				>
					<span
						aria-hidden="true"
						data-v7="s7-sw"
						className="relative h-5.25 w-9 flex-none rounded-pill bg-line-strong transition-sw group-aria-pressed/only:bg-brand"
					>
						<span className="sw-knob absolute size-4 rounded-pill bg-knob shadow-xs group-aria-pressed/only:translate-x-3.75" />
					</span>
					<span data-v7="s7-only-label">Only what I changed</span>
					{total > 0 && <Tag className="ml-auto bg-brand-soft text-brand tabular-nums">{total}</Tag>}
				</button>
				{things ? (
					<nav
						aria-label="The app and its parts"
						data-v7="s7-things"
						className={cn(
							'mt-2 grid gap-px border-t border-line pt-3.5 transition-opacity duration-200 max-lg:col-span-full max-lg:flex max-lg:flex-wrap max-lg:gap-1',
							wide && 'opacity-50',
						)}
					>
						{things.map((t, i) => {
							const isOpen = t.id === open && !wide
							return (
								<div key={t.id} className="contents">
									{i === 1 && (
										<p
											data-v7="s7-cap"
											className="mx-2.5 mt-4 mb-1.5 text-tag leading-normal font-medium tracking-cap text-ink-3 max-lg:hidden"
										>
											Its parts
										</p>
									)}
									<Go
										href={t.href}
										data-v7="s7-t"
										aria-current={isOpen ? 'page' : undefined}
										data-on={isOpen || undefined}
										className="flex h-8.5 items-center gap-2.5 rounded-9 px-2.5 text-ui text-ink-2 transition-tint hover:bg-fill hover:text-ink data-on:bg-fill data-on:font-semibold data-on:text-ink"
									>
										{t.mark}
										<span className="min-w-0 flex-1 truncate">{t.label}</span>
										{t.changed > 0 && (
											<Tag
												className="bg-brand-soft text-brand tabular-nums"
												data-tip={`${t.changed} changed`}
											>
												{t.changed}
											</Tag>
										)}
									</Go>
									{isOpen && (
										// biome-ignore lint/a11y/useSemanticElements: a fieldset does not lay its buttons out as a grid.
										<div
											role="group"
											data-v7="s7-gs"
											aria-label="Groups"
											className="mt-0.75 mb-2 ml-4.75 grid gap-px border-l border-line pl-3 max-lg:hidden"
										>
											{sections
												.filter((sec) => sec.custom || built(sec).length > 0)
												.map((sec) => {
													const n = built(sec).filter(changed).length
													return (
														<button
															key={sec.id}
															type="button"
															data-v7="s7-g"
															data-sec={sec.id}
															aria-current={on === sec.id ? 'true' : undefined}
															onClick={() =>
																document
																	.getElementById(`s7-${sec.id}`)
																	?.scrollIntoView?.({ behavior: 'smooth', block: 'start' })
															}
															className={cn(
																'relative flex h-7.25 items-center rounded-7 px-2.5 text-left text-more text-ink-3 transition-tint hover:bg-fill hover:text-ink aria-current:font-medium aria-current:text-ink aria-current:before:absolute aria-current:before:inset-y-1.75 aria-current:before:-left-3.25 aria-current:before:w-0.5 aria-current:before:rounded-dot aria-current:before:bg-brand',
																sec.id === 'danger' && 'text-err-ink',
															)}
														>
															{sec.name}
															{n > 0 && (
																<span
																	role="img"
																	aria-label="changed"
																	className="ml-auto size-1.5 rounded-dot bg-brand"
																/>
															)}
														</button>
													)
												})}
										</div>
									)}
								</div>
							)
						})}
					</nav>
				) : (
					<nav
						aria-label="Groups"
						data-v7="s7-things"
						className={cn(
							// Narrow, the groups go (redesign/v7 .s7-gs under 1100px; #1508 item 2): the page scrolls through them.
							'mt-2 grid gap-px border-t border-line pt-3.5 transition-opacity duration-200 max-lg:hidden',
							wide && 'opacity-50',
						)}
					>
						<div data-v7="s7-gs" className="mt-0.75 mb-2 grid gap-px">
							{sections
								.filter((sec) => sec.custom || built(sec).length > 0)
								.map((sec) => {
									const Icon = sec.icon
									const n = built(sec).filter(changed).length
									return (
										<button
											key={sec.id}
											type="button"
											data-v7="s7-g"
											data-sec={sec.id}
											aria-current={!wide && on === sec.id ? 'true' : undefined}
											onClick={() =>
												document
													.getElementById(`s7-${sec.id}`)
													?.scrollIntoView?.({ behavior: 'smooth', block: 'start' })
											}
											className={cn(
												'relative flex h-7.25 items-center rounded-7 px-2.5 text-left text-more text-ink-3 transition-tint hover:bg-fill hover:text-ink aria-current:bg-fill aria-current:font-medium aria-current:text-ink',
												sec.id === 'danger' && 'text-err-ink',
											)}
										>
											{sec.glyph ? <Glyph name={sec.glyph} size="sm" /> : <Icon className="size-3.75" />}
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
				)}
			</aside>
			<div data-v7="s7-main" className="@container min-w-0 pb-tail">
				{wide && everywhere && thing ? (
					<header data-v7="s7-top" className="mb-2 border-b border-line pb-5.5">
						<h2 data-v7="s7-title" className="flex items-center gap-2.5 text-s7 font-semibold tracking-lead">
							{find ? `Settings matching “${q.trim()}”` : 'What you changed'}
						</h2>
						<p data-v7="s7-sub" className="mt-1.25 max-w-180 text-ink-2">
							In {thing} and all its parts.
						</p>
					</header>
				) : (
					intro
				)}
				{groups.length === 0 ? (
					<p data-v7="s7-empty" className="py-9 text-center text-ink-3">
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
							data-v7="s7-sec"
							aria-label={wide && sec.whose ? `${sec.whose} · ${sec.name}` : sec.name}
							className="s7-sec grid scroll-mt-4 grid-cols-1 gap-3 border-b border-line py-7.5 last:border-b-0 @sec:grid-cols-sec @sec:gap-12"
						>
							<div data-v7="s7-head">
								<h2
									className={cn(
										'flex items-center gap-1.75 text-sec font-semibold tracking-h2',
										sec.id === 'danger' && 'text-err-ink',
									)}
								>
									<span>
										{wide && sec.whose && <span className="text-ink-3">{sec.whose} · </span>}
										{sec.name}
									</span>
								</h2>
								{sec.tip && !(wide && sec.whose) && (
									<p className="mt-1.25 max-w-75 text-more text-ink-3">{sec.tip}</p>
								)}
							</div>
							<div
								data-v7="s7-card"
								className={cn(
									'min-w-0 rounded-card bg-surface px-5.5 py-0.5',
									sec.id === 'danger' ? 'shadow-danger' : 'shadow-line',
								)}
							>
								{lines === null ? (
									<GroupNames.Provider value={[sec.name, ...(sec.alias ?? [])]}>
										{sec.custom}
									</GroupNames.Provider>
								) : (
									<>
										{lines.map((l) => (
											<SettingLine key={l.k} l={l} />
										))}
										{!wide && sec.details}
									</>
								)}
							</div>
						</section>
					))
				)}
			</div>
		</div>
	)
}
