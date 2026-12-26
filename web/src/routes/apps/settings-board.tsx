// An app's Settings (redesign/app-settings, #2463), one page for the app or one of its parts: the
// part is chosen at the top (part-bar.tsx); under it what people come to do, then every setting of
// what was chosen, in groups, the ones for experts folded. The search looks through the app and
// every part at once and opens what it finds; Only what I changed shows what differs from its
// default. The lines are AppSettings.tsx's, in the words of settings-words.ts.
// Tokens only: src/test/drift.test.ts holds this file to it.
import { type ReactNode, useEffect, useState } from 'react'
import { useOptionalAssistant } from '@/assistant/useAssistant'
import { Glyph, type GlyphName } from '@/components/glyph'
import { Go } from '@/components/link'
import { Amount } from '@/components/panel'
import { GroupNames } from '@/components/section'
import { Button } from '@/components/ui/button'
import { cn } from '@/lib/utils'
import { changed, type Line, RowBleed, SettingLine, type SettingsSection } from '@/routes/settings/engine'

/** Something people come to do: it opens a page that has it, or does it here. */
export interface Task {
	icon: GlyphName
	name: string
	says: string
	href?: string
	run?: () => void
	disabled?: boolean
}

/** A group a search may find, with its address and whose it is. */
export type Found = SettingsSection & { href: string }

const built = (s: SettingsSection) => (s.lines ?? []).filter((l) => !l.soon)
const shows = (s: SettingsSection) => !!s.custom || built(s).length > 0
const words = (s: SettingsSection, l?: Line) =>
	[
		l?.label,
		l?.also,
		l?.tip,
		typeof l?.hint === 'string' ? l.hint : '',
		s.name,
		s.tip,
		s.whose,
		...(s.alias ?? []),
	]
		.join(' ')
		.toLowerCase()

const TASK =
	'flex min-w-0 items-start gap-3 rounded-12 border border-line bg-surface p-3.5 text-left transition-colors hover:border-brand disabled:opacity-60 max-sm:flex-col max-sm:gap-2 max-sm:p-3'

function Tasks({ tasks }: { tasks: Task[] }) {
	return (
		<section
			aria-label="What do you want to do?"
			data-match="tasks"
			className="mb-5 grid grid-cols-tasks gap-2.5 max-sm:grid-cols-2 max-sm:gap-2"
		>
			{tasks.map((t) => {
				const inside = (
					<>
						<Glyph name={t.icon} className="mt-0.5 shrink-0 text-brand" />
						<span className="min-w-0">
							<b className="block text-ui font-name text-ink">{t.name}</b>
							<small className="block text-fine text-ink-3">{t.says}</small>
						</span>
					</>
				)
				return t.href ? (
					<Go key={t.name} href={t.href} data-match="task" className={TASK}>
						{inside}
					</Go>
				) : (
					<button
						key={t.name}
						type="button"
						disabled={t.disabled}
						onClick={t.run}
						data-match="task"
						className={TASK}
					>
						{inside}
					</button>
				)
			})}
		</section>
	)
}

/** One group: its everyday lines, then the ones for experts behind a line that opens them. */
function Group({ sec, open, at }: { sec: SettingsSection; open: boolean; at?: string }) {
	const lines = built(sec)
	const first = lines.filter((l) => !l.expert)
	const expert = lines.filter((l) => l.expert)
	const [more, setMore] = useState(false)
	const shown = more || open || expert.some((l) => l.k === at)
	return (
		<section
			id={`s7-${sec.id}`}
			data-sec={sec.id}
			data-match="group"
			aria-label={sec.name}
			className={cn(
				'@container min-w-0 scroll-mt-5 rounded-card border bg-surface shadow-panel max-page:rounded-13',
				sec.danger ? 'border-err-line' : 'border-line',
			)}
		>
			<header className="flex min-h-15.25 flex-wrap items-center gap-2 border-b border-line px-5.5 py-3.75 max-page:px-4">
				<h2
					className={cn(
						'flex min-w-0 items-center gap-2.25 text-h2 font-panel tracking-panel',
						sec.danger && 'text-err-ink',
					)}
				>
					<Glyph
						name={sec.glyph ?? 'gear'}
						className={cn('size-4.5 shrink-0', sec.danger ? 'text-err-ink' : 'text-brand')}
					/>
					<span className="min-w-0 wrap-anywhere">{sec.name}</span>
				</h2>
			</header>
			{sec.danger && sec.caution && (
				<p className="bg-err-soft px-5.5 py-3.5 text-more leading-normal text-err-ink max-page:px-4">
					{sec.caution}
				</p>
			)}
			<RowBleed.Provider value={true}>
				<div className="min-w-0 px-5.5 max-page:px-4">
					{sec.custom ? (
						<GroupNames.Provider value={[sec.name, ...(sec.alias ?? [])]}>{sec.custom}</GroupNames.Provider>
					) : (
						first.map((l) => <SettingLine key={l.k} l={l} />)
					)}
					{expert.length > 0 && !sec.custom && (
						<>
							{!open && (
								<button
									type="button"
									aria-expanded={shown}
									onClick={() => setMore(!shown)}
									className={cn(
										'-mx-5.5 flex w-full items-center gap-2 px-5.5 py-3 text-left text-note font-medium text-ink-3 hover:text-brand max-page:-mx-4 max-page:px-4',
										first.length > 0 && 'border-t border-line',
									)}
								>
									<Glyph
										name="down"
										size="sm"
										className={cn('transition-transform', shown && 'rotate-180')}
									/>
									{shown ? 'Hide' : 'Show'} {expert.length} {first.length > 0 && 'more, '}for experts
								</button>
							)}
							{shown && expert.map((l) => <SettingLine key={l.k} l={withName(l)} />)}
						</>
					)}
					{!sec.custom && sec.details}
				</div>
			</RowBleed.Provider>
		</section>
	)
}

/** An expert's line says what developers call it too. */
const withName = (l: Line): Line =>
	l.also && (l.hint == null || typeof l.hint === 'string')
		? { ...l, hint: `${l.hint ? `${l.hint} ` : ''}Also called: ${l.also}.` }
		: l

/** The page. */
export function SettingsBoard({
	name,
	bar,
	switcher,
	notice,
	tasks,
	sections,
	everywhere,
	current,
	line,
}: {
	/** The app or the part, for an empty Only what I changed. */
	name: string
	/** The part switcher. */
	bar: ReactNode
	/** Beside the heading: which copy of the app. */
	switcher?: ReactNode
	/** Over the settings: what could not be read. */
	notice?: ReactNode
	tasks: Task[]
	sections: SettingsSection[]
	everywhere: Found[]
	/** The group the address names: brought into view, its expert lines open. */
	current?: string
	/** The setting the address names. */
	line?: string
}) {
	const [q, setQ] = useState('')
	const [only, setOnly] = useState(false)
	const assistant = useOptionalAssistant()
	const find = q.trim().toLowerCase()
	const parts = find.split(/\s+/).filter(Boolean)
	const wide = !!find || only
	const total = everywhere.reduce((n, s) => n + built(s).filter(changed).length, 0)
	const clear = () => {
		setQ('')
		setOnly(false)
	}
	const at = `${name}/${current ?? ''}/${line ?? ''}`
	// biome-ignore lint/correctness/useExhaustiveDependencies: only when the address asks for something else.
	useEffect(() => {
		clear()
		const el = document.getElementById(line ? `set-${line}` : `s7-${current}`)
		if (line || current) el?.scrollIntoView?.({ block: line ? 'center' : 'start' })
	}, [at])

	const hits = wide
		? everywhere.flatMap((sec) => {
				const lines = built(sec).filter(
					(l) => parts.every((w) => words(sec, l).includes(w)) && (!only || changed(l)),
				)
				// A group that draws itself (who uses a database) is found by its name and its line.
				const whole =
					!!sec.custom && !only && lines.length === 0 && parts.every((w) => words(sec).includes(w))
				return lines.length || whole ? [{ sec, lines, whole }] : []
			})
		: []

	return (
		<div data-match="board" className="@container/page min-w-0 pb-3 tracking-body">
			<header className="mb-5 flex flex-wrap items-center justify-between gap-3.5">
				<div className="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1">
					<h1 className="min-w-0 text-page font-hello tracking-title8 wrap-anywhere">Settings</h1>
					{switcher}
				</div>
				<div className="flex min-w-0 flex-wrap items-center gap-2 max-sm:w-full">
					<label className="flex h-9.5 w-query min-w-0 items-center gap-2 rounded-9 border border-line-strong bg-surface px-2.75 text-more font-row text-ink shadow-panel transition-edge focus-within:border-brand focus-within:shadow-focus hover:border-brand max-sm:w-full">
						<Glyph name="search" size="sm" className="shrink-0 text-ink-3" />
						<input
							type="search"
							aria-label="What do you want to change?"
							placeholder="What do you want to change?"
							value={q}
							onChange={(e) => setQ(e.target.value)}
							className="w-full min-w-0 flex-1 bg-transparent outline-none placeholder:text-ink-3"
						/>
					</label>
					<Button
						variant="outline"
						size="sm"
						aria-pressed={only}
						onClick={() => setOnly(!only)}
						className="h-9.5 shrink-0 px-3 aria-pressed:bg-brand-soft aria-pressed:text-brand"
					>
						<Glyph name="sliders" size="sm" />
						Only what I changed
						{total > 0 && <Amount>{total}</Amount>}
					</Button>
					{wide && (
						<button
							type="button"
							onClick={clear}
							className="text-more font-medium text-brand hover:underline"
						>
							Clear
						</button>
					)}
				</div>
			</header>
			{bar}
			{notice}
			{!wide && <Tasks tasks={tasks} />}
			<div className="grid min-w-0 grid-cols-1 gap-4.5">
				{!wide &&
					sections
						.filter(shows)
						.map((s) => (
							<Group key={`${name}/${s.id}`} sec={s} open={false} at={s.id === current ? line : undefined} />
						))}
				{hits.map(({ sec, lines, whole }) => (
					<section
						key={sec.id}
						aria-label={`${sec.whose} · ${sec.name}`}
						className="@container min-w-0 rounded-card border border-line bg-surface shadow-panel max-page:rounded-13"
					>
						<header className="flex min-h-15.25 flex-wrap items-center justify-between gap-2 border-b border-line px-5.5 py-3.75 max-page:px-4">
							<h2 className="min-w-0 text-h2 font-panel tracking-panel wrap-anywhere">
								<span className="text-ink-3">{sec.whose} · </span>
								{sec.name}
							</h2>
							<Go href={sec.href} className="text-more font-medium text-brand hover:underline">
								Open
							</Go>
						</header>
						<RowBleed.Provider value={true}>
							<div className="min-w-0 px-5.5 max-page:px-4">
								{whole
									? sec.tip && <p className="py-4.5 text-note text-ink-3">{sec.tip}</p>
									: lines.map((l) => <SettingLine key={l.k} l={l.expert ? withName(l) : l} />)}
							</div>
						</RowBleed.Provider>
					</section>
				))}
				{wide && hits.length === 0 && (
					<div className="rounded-card border border-line bg-surface px-5.5 py-9 text-center text-ink-3 shadow-panel">
						<p>
							{only && !find
								? 'Every setting is as it was when the app was added.'
								: 'Nothing found. Try another word, such as memory, address or password.'}
						</p>
						{find && assistant && (
							<button
								type="button"
								className="mt-2 font-medium text-brand hover:underline"
								onClick={() =>
									assistant.shortcut(
										{ label: 'Settings', context: { kind: 'dock' } },
										`Is there a setting for "${q.trim()}"?`,
									)
								}
							>
								Ask the assistant
							</button>
						)}
					</div>
				)}
			</div>
		</div>
	)
}
