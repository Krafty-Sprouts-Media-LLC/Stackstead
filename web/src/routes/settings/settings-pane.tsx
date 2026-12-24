// Settings, v10 (redesign/v10 preferences.js preferences82, interiors.css .pref82): the same page for
// the workspace, an app and each of its parts, a server and the control server. One group a page: the
// groups are in the frame's column (components/settings-menu.tsx), the group open is a card, and
// beside it are the things it belongs to. The search looks through every group at once, Changed only
// shows what differs from its default, and each result opens its own group.
// A line the server cannot do yet is not drawn (no "Coming soon").
// Tokens only: src/test/drift.test.ts holds this file to it.
import { type ReactNode, useEffect, useState } from 'react'
import { useOptionalAssistant } from '@/assistant/useAssistant'
import { type FrameSettings, type SettingsPartLink, useFrameSettings } from '@/components/frame-sections'
import { Glyph, type GlyphName } from '@/components/glyph'
import { Amount, Jump } from '@/components/panel'
import { GroupNames } from '@/components/section'
import { SettingsMenu } from '@/components/settings-menu'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { cn } from '@/lib/utils'
import { changed, type Line, putLine, RowBleed, SettingLine, type SettingsSection } from './engine'

/** The lines a group really has: what is not built is left out. */
const built = (s: SettingsSection) => (s.lines ?? []).filter((l) => !l.soon)
const shows = (s: SettingsSection) => !!s.custom || built(s).length > 0

/** What the groups on screen belong to. */
export interface SettingsOf {
	/** The page's heading: "App settings", "Web settings". */
	title: string
	/** Its name, for Danger zone's caution and an empty Changed only. */
	name: string
	/** Over the groups in the column: "App settings", or the part's name. */
	heading: string
	back: { name: string; href: string }
	up?: { name: string; href: string }
	/** Whose the groups are, in the column's box: an app and its parts (#2196). */
	own?: FrameSettings['own']
}

/** The page: `current` is the group the address names, else the first. */
export function SettingsPane({
	of,
	sections,
	current,
	hrefFor,
	parts,
	everywhere,
	switcher,
	notice,
	aside,
	more,
}: {
	of: SettingsOf
	sections: SettingsSection[]
	current?: string
	/** The address of one of `sections`. */
	hrefFor: (id: string) => string
	/** An app's parts, each with settings of its own. */
	parts?: SettingsPartLink[]
	/** What the search looks through when it is more than `sections`: every part's groups, with their addresses. */
	everywhere?: (SettingsSection & { href: string })[]
	/** Beside the heading: which copy of the app. */
	switcher?: ReactNode
	/** Over the card: what could not be read. */
	notice?: ReactNode
	/** Beside the card: what these settings belong to. */
	aside?: ReactNode
	/** Under the first group's card, such as an app's parts. */
	more?: ReactNode
}) {
	const [q, setQ] = useState('')
	const [only, setOnly] = useState(false)
	const assistant = useOptionalAssistant()
	const open = sections.filter(shows)
	const active = open.find((s) => s.id === current) ?? open[0]
	const find = q.trim().toLowerCase()
	const wide = !!find || only
	const reach = everywhere ?? open.map((s) => ({ ...s, href: hrefFor(s.id) }))
	const total = reach.reduce((n, s) => n + built(s).filter(changed).length, 0)
	const clear = () => {
		setQ('')
		setOnly(false)
	}

	const menu = {
		back: of.back,
		heading: of.heading,
		up: of.up,
		own: of.own,
		groups: open.map((s) => ({
			id: s.id,
			name: s.name,
			href: hrefFor(s.id),
			icon: s.glyph ?? ('gear' as GlyphName),
			current: !wide && s === active,
			changed: built(s).some(changed),
			danger: s.danger,
		})),
		parts,
	}
	const { listed, picks } = useFrameSettings(menu)
	// Opening a group ends the search, from the column, a result or the browser's Back.
	const at = `${of.title}/${active?.id}/${picks}`
	// biome-ignore lint/correctness/useExhaustiveDependencies: only when another group opens or a link in the column is pressed.
	useEffect(clear, [at])

	const groups = wide
		? reach
				.map((sec) => {
					const lines = built(sec).filter(
						(l) =>
							(!find ||
								`${l.label} ${l.tip ?? ''} ${typeof l.hint === 'string' ? l.hint : ''} ${sec.name} ${sec.whose ?? ''} ${sec.alias?.join(' ') ?? ''}`
									.toLowerCase()
									.includes(find)) &&
							(!only || changed(l)),
					)
					// A group drawn by its own page (People) is found by its name and its line.
					const whole =
						lines.length === 0 &&
						!!sec.custom &&
						!only &&
						!!find &&
						[sec.name, sec.tip, sec.whose, ...(sec.alias ?? [])].join(' ').toLowerCase().includes(find)
					return { sec, lines, whole }
				})
				.filter((g) => g.lines.length > 0 || g.whole)
		: []

	return (
		<div data-match="pref" className="@container/page min-w-0 pb-3 tracking-body">
			<header
				data-match="prefhead"
				className="mb-6 flex flex-wrap items-center justify-between gap-3.5 @max-tool/page:mb-4"
			>
				<div className="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1">
					<h1 data-match="h1" className="min-w-0 text-page font-hello tracking-title8 wrap-anywhere">
						{!wide && active?.page ? active.name : of.title}
					</h1>
					{switcher}
				</div>
				<div data-match="query" className="flex min-w-0 flex-wrap items-center gap-2 @max-tool/page:w-full">
					<label
						data-match="query-box"
						className="flex h-9.5 w-query min-w-0 items-center gap-2 rounded-9 border border-line-strong bg-surface px-2.75 text-more font-row text-ink shadow-panel transition-edge focus-within:border-brand focus-within:shadow-focus hover:border-brand @max-tool/page:w-auto @max-tool/page:min-w-34 @max-tool/page:flex-1"
					>
						<Glyph name="search" size="sm" className="shrink-0 text-ink-3" />
						<input
							type="search"
							aria-label="Search all settings"
							placeholder="Search all settings"
							value={q}
							onChange={(e) => setQ(e.target.value)}
							className="w-full min-w-0 flex-1 bg-transparent outline-none placeholder:text-ink-3"
						/>
					</label>
					<Button
						variant="outline"
						size="sm"
						data-match="query-only"
						aria-pressed={only}
						onClick={() => setOnly(!only)}
						className="h-9.5 shrink-0 px-3 aria-pressed:bg-brand-soft aria-pressed:text-brand @max-tool/page:px-2 @max-tool/page:text-fine"
					>
						<Glyph name="sliders" size="sm" />
						Changed only
						{total > 0 && <Amount>{total}</Amount>}
					</Button>
					{wide && (
						<button
							type="button"
							onClick={clear}
							className="shrink-0 text-more font-medium text-brand hover:underline"
						>
							Clear
						</button>
					)}
				</div>
			</header>

			{/* Narrow, the groups are in the menu that slides in; this names the open one and opens it. */}
			{listed && active && (
				<Button
					variant="outline"
					data-match="mobileprefs"
					onClick={() => document.getElementById('menu-button')?.click()}
					className="mb-3.5 flex w-full justify-between side:hidden"
				>
					<Glyph name="sidebar" size="sm" />
					{wide ? 'All groups' : active.name}
					<Glyph name="down" size="sm" />
				</Button>
			)}
			{!listed && (
				<nav aria-label="Settings menu" className="mb-3.5">
					<SettingsMenu menu={menu} onPick={clear} />
				</nav>
			)}
			{notice}

			<div
				data-match="prefgrid"
				className={cn(
					'grid min-w-0 grid-cols-1 items-start gap-5 max-page:gap-3.75',
					aside && !wide && !active?.danger && !active?.page && '@min-charts-4/page:grid-cols-pref',
				)}
			>
				<div className="grid min-w-0 grid-cols-1 content-start gap-5 max-page:gap-3.75">
					{!wide && active?.page && active.custom}
					{!wide && active && !active.page && (
						<GroupCard sec={active} of={of}>
							{active.custom ? (
								<GroupNames.Provider value={[active.name, ...(active.alias ?? [])]}>
									{active.custom}
								</GroupNames.Provider>
							) : active.form ? (
								<FormLines key={of.name} lines={built(active)} />
							) : (
								built(active).map((l) => <SettingLine key={l.k} l={l} />)
							)}
							{!active.custom && active.details}
						</GroupCard>
					)}
					{!wide && active === open[0] && more}
					{wide &&
						groups.map(({ sec, lines, whole }) => (
							<GroupCard key={sec.id} sec={sec} of={of} href={sec.href}>
								{whole
									? sec.tip && <p className="py-4.5 text-note text-ink-3">{sec.tip}</p>
									: lines.map((l) => <SettingLine key={l.k} l={l} />)}
							</GroupCard>
						))}
					{wide && groups.length === 0 && (
						<div className="rounded-card border border-line bg-surface px-5.5 py-9 text-center text-ink-3 shadow-panel">
							<p>
								{only && !find
									? `Everything in ${of.name} is still on its default.`
									: 'No setting called that.'}
							</p>
							<p className="mt-2 flex flex-wrap justify-center gap-x-4 gap-y-1">
								<button type="button" className="font-medium text-brand hover:underline" onClick={clear}>
									Clear the search
								</button>
								{find && assistant && (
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
								)}
							</p>
						</div>
					)}
				</div>
				{!wide && !active?.danger && !active?.page && aside}
			</div>
		</div>
	)
}

/** One group on its card (redesign/v10 .groupcard82); a result names whose it is and opens it. */
function GroupCard({
	sec,
	of,
	href,
	children,
}: {
	sec: SettingsSection
	of: SettingsOf
	href?: string
	children: ReactNode
}) {
	return (
		<section
			id={`s7-${sec.id}`}
			data-sec={sec.id}
			data-match="groupcard"
			aria-label={href && sec.whose ? `${sec.whose} · ${sec.name}` : sec.name}
			className={cn(
				'@container min-w-0 rounded-card border bg-surface shadow-panel max-page:rounded-13',
				sec.danger ? 'max-w-245 border-err-line' : 'border-line',
			)}
		>
			<header
				data-match="groupcard-head"
				className="flex min-h-15.25 flex-wrap items-center justify-between gap-2 border-b border-line px-5.5 py-3.75 max-page:px-4"
			>
				<h2
					className={cn(
						'flex min-w-0 items-center gap-2.25 text-h2 font-panel tracking-panel',
						sec.danger && 'text-err-ink',
					)}
				>
					<Glyph
						name={(!href && sec.headGlyph) || (sec.glyph ?? 'gear')}
						className={cn('size-4.5 shrink-0', sec.danger ? 'text-err-ink' : 'text-brand')}
					/>
					<span className="min-w-0 wrap-anywhere">
						{href ? `${sec.whose ? `${sec.whose} / ` : ''}${sec.name}` : (sec.heading ?? sec.name)}
					</span>
				</h2>
				{href && <Jump href={href}>Open</Jump>}
			</header>
			{sec.danger && (
				<p
					data-match="caution"
					className="bg-err-soft px-5.5 py-3.5 text-more leading-normal text-err-ink max-page:px-4"
				>
					{sec.caution ??
						`Review changes to ${sec.whose ?? of.name} carefully. Check your backups before deleting data.`}
				</p>
			)}
			<RowBleed.Provider value={true}>
				<div data-match="groupcard-body" className="min-w-0 px-5.5 max-page:px-4">
					{children}
				</div>
			</RowBleed.Provider>
		</section>
	)
}

/**
 * A group whose text lines are one form with one Save (redesign/v10 edit82: an app's name and
 * description); its other lines follow under it.
 */
function FormLines({ lines }: { lines: Line[] }) {
	const fields = lines.filter((l) => l.type === 'text' && l.save && !l.readonly)
	const rest = lines.filter((l) => !fields.includes(l))
	const [drafts, setDrafts] = useState<Record<string, string>>({})
	const [busy, setBusy] = useState(false)
	const value = (l: Line) => drafts[l.k] ?? String(l.value ?? '')
	const edited = fields.filter((l) => value(l).trim() !== String(l.value ?? ''))
	const missing = fields.some((l) => l.required && !value(l).trim())
	return (
		<>
			{fields.length > 0 && (
				<form
					data-match="edit"
					className="-mx-5.5 grid gap-4.25 px-5.5 pt-5 max-page:-mx-4 max-page:px-4"
					onSubmit={async (e) => {
						e.preventDefault()
						if (edited.length === 0 || missing) return
						setBusy(true)
						for (const l of edited) {
							// A field that was refused keeps what was typed.
							if (await putLine(l, value(l).trim()))
								setDrafts((d) => Object.fromEntries(Object.entries(d).filter(([k]) => k !== l.k)))
						}
						setBusy(false)
					}}
				>
					{fields.map((l) => (
						<div key={l.k} id={`set-${l.k}`} className="grid gap-1.75">
							<label htmlFor={`field-${l.k}`} className="text-more leading-4.5 font-medium">
								{l.label}
							</label>
							<Input
								id={`field-${l.k}`}
								required={l.required}
								value={value(l)}
								placeholder={l.empty}
								aria-describedby={l.tip ? `help-${l.k}` : undefined}
								onChange={(e) => setDrafts((d) => ({ ...d, [l.k]: e.target.value }))}
								className="h-9.5 w-full"
							/>
							{l.tip && (
								<small id={`help-${l.k}`} className="text-fine leading-4.5 text-ink-3">
									{l.tip}
								</small>
							)}
						</div>
					))}
					<footer
						data-match="edit-foot"
						className="-mx-5.5 mt-1 flex items-center justify-end gap-2 border-t border-line px-5.5 py-3.5 max-page:-mx-4 max-page:px-4"
					>
						<Button
							type="button"
							variant="ghost"
							disabled={edited.length === 0 || busy}
							onClick={() => setDrafts({})}
						>
							Discard
						</Button>
						<Button type="submit" disabled={edited.length === 0 || missing || busy}>
							Save changes
						</Button>
					</footer>
				</form>
			)}
			{rest.map((l) => (
				<SettingLine key={l.k} l={l} first={fields.length === 0 && l === rest[0]} />
			))}
		</>
	)
}
