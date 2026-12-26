// The pieces of an app's Variables list, one row for each name (redesign/variables, #2478, #2479): the
// row with its values, the block a row stands in, the panel that changes a value and asks which parts get
// it, and the panel that puts the value for every part back where a part's empty one hides it.
import { type FormEvent, Fragment, type ReactNode, useId, useState } from 'react'
import { FormError } from '@/auth/layout'
import { Confirm } from '@/components/confirm'
import { Glyph } from '@/components/glyph'
import { noAutofill } from '@/components/secret-input'
import { SidePanel } from '@/components/side-panel'
import { Button, buttonVariants } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Switch } from '@/components/ui/switch'
import { cn } from '@/lib/utils'
import { emptyOn, type NameGroup } from '@/routes/apps/variable-names'
import type { VarEntry } from '@/routes/services/queries'

/** The input of the drawing (.input): a white box with a hairline, the brand ring on focus. */
export const INPUT =
	'h-9 w-full min-w-0 rounded-9 bg-surface px-2.75 text-ink shadow-edge transition-input outline-none placeholder:text-ink-3 focus:shadow-focus disabled:opacity-60'

const HIDDEN = '••••••••••••'

/** A value as a row shows it: hidden when it is a secret nobody opened, and said in words when it is empty. */
export function Shown({ empty, secret, text }: { empty?: boolean; secret?: boolean; text?: string }) {
	if (empty) return <span className="font-sans text-ink-3 italic">Empty</span>
	return <>{secret && text == null ? HIDDEN : (text ?? '')}</>
}

/** A warning under a row, across its columns. */
export function WarnLine({ children, act }: { children: ReactNode; act?: ReactNode }) {
	return (
		<div
			data-match="var-warn"
			className="flex flex-wrap items-center gap-2.5 rounded-10 bg-warn-soft px-3 py-2.5 text-more"
		>
			<Glyph name="alert" size="sm" className="flex-none text-warn-ink" />
			<span className="min-w-0 flex-1 basis-55">{children}</span>
			{act}
		</div>
	)
}

/** One value of a name that has several. */
export type RowValue = { key: string; who: string; value: ReactNode; onChange?: () => void }

/** One name of the list: its value, or how many it has, who reads it, and its buttons. */
export function NameRow({
	name,
	secret,
	staged,
	gone,
	notes = [],
	later,
	previews,
	value,
	values,
	where,
	whereTitle,
	acts,
	warns = [],
}: {
	name: string
	/** A dot before the name: the value is kept secret. */
	secret?: boolean
	staged?: boolean
	gone?: boolean
	notes?: ReactNode[]
	/** When a part takes a change of this value (an address: at its next deploy), after the notes. */
	later?: ReactNode
	/** A secret previews may use: said under its name. */
	previews?: boolean
	/** Its one value. */
	value?: ReactNode
	/** Its values, when parts read different ones: a button opens them. */
	values?: RowValue[]
	where: ReactNode
	/** Every part by name, where the words name only the first. */
	whereTitle?: string
	acts: ReactNode
	/** Lines under it, each with a key. */
	warns?: { key: string; text: ReactNode; act?: ReactNode }[]
}) {
	const [open, setOpen] = useState(false)
	const list = useId()
	const said = notes.filter(Boolean)
	return (
		<li
			data-match="var-row"
			data-name={name}
			className={cn(
				'group/row relative border-t border-line',
				staged &&
					'before:absolute before:top-2 before:bottom-2 before:left-0 before:w-0.75 before:rounded-r-xs before:bg-warn',
			)}
		>
			<div
				data-match="var-line"
				className="grid min-h-13.5 grid-cols-vars items-center gap-x-4.5 gap-y-1.5 px-5.5 py-2.75 transition-bg hover:bg-fill @max-fold:grid-cols-fold @max-fold:px-4"
			>
				<div className="min-w-0">
					<p
						data-match="var-nm"
						className={cn('font-mono text-more font-medium wrap-anywhere', gone && 'text-ink-3 line-through')}
					>
						{secret && (
							<i
								role="img"
								aria-label="Secret"
								data-match="var-secret"
								className="mr-2 mb-0.5 inline-block size-1.5 rounded-full bg-brand"
							/>
						)}
						{name}
					</p>
					{(said.length > 0 || later || staged) && (
						<span
							data-match="var-note"
							className={cn('mt-0.5 block text-note text-ink-3', staged && 'text-warn-ink')}
						>
							{said.map((n, i) => (
								// biome-ignore lint/suspicious/noArrayIndexKey: notes are a fixed short list per row.
								<Fragment key={i}>
									{i > 0 && ' · '}
									{n}
								</Fragment>
							))}
							{later && (
								<span data-match="var-note-later">
									{said.length > 0 && ' · '}
									{later}
								</span>
							)}
						</span>
					)}
					{previews && (
						<span className="mt-1 inline-flex rounded-full bg-brand-soft px-2 py-px text-fine font-medium text-brand">
							In previews
						</span>
					)}
				</div>
				<div
					data-row
					data-match="var-v"
					className={cn(
						'min-w-0 truncate font-mono text-more text-ink @max-fold:col-span-full',
						gone && 'text-ink-3 line-through',
					)}
				>
					{values ? (
						<button
							type="button"
							data-match="var-more"
							aria-expanded={open}
							aria-controls={list}
							aria-label={`${values.length} values of ${name}`}
							className="inline-flex items-center gap-1.25 font-sans text-more font-name text-brand"
							onClick={() => setOpen(!open)}
						>
							{values.length} values
							<Glyph name="down" size="sm" className={cn('transition-transform', open && 'rotate-180')} />
						</button>
					) : (
						value
					)}
				</div>
				<div
					data-match="var-w"
					title={whereTitle}
					className={cn('min-w-0 text-more text-ink-2 @max-fold:col-span-full', values && 'text-ink-3')}
				>
					{where}
				</div>
				<div
					data-match="var-a"
					className="flex items-center justify-end gap-0.5 @max-fold:col-start-2 @max-fold:row-start-1"
				>
					{acts}
				</div>
			</div>
			{values && open && (
				<ul
					id={list}
					data-match="var-values"
					className="mx-5.5 mb-3.25 overflow-hidden rounded-10 border border-line @max-fold:mx-4"
				>
					{values.map((v) => (
						<li
							key={v.key}
							data-match="var-value"
							className="grid min-h-11 grid-cols-var-values items-center gap-x-3.5 gap-y-1 border-t border-line py-2 pr-2 pl-3.5 text-more first:border-t-0 @max-fold:grid-cols-fold"
						>
							<span className="min-w-0 text-ink-2 wrap-anywhere @max-fold:col-span-full">{v.who}</span>
							<span className="min-w-0 truncate font-mono">{v.value}</span>
							{v.onChange && (
								<Button
									variant="ghost"
									size="sm"
									aria-label={`Change ${name} for ${v.who}`}
									onClick={v.onChange}
								>
									Change
								</Button>
							)}
						</li>
					))}
				</ul>
			)}
			{warns.length > 0 && (
				<div className="mx-5.5 mb-3.25 grid gap-1.5 @max-fold:mx-4">
					{warns.map((w) => (
						<WarnLine key={w.key} act={w.act}>
							{w.text}
						</WarnLine>
					))}
				</div>
			)}
		</li>
	)
}

/** A block of rows under its name and count, with a short note beside them. */
export function NameBlock({
	title,
	n,
	note,
	children,
}: {
	title: string
	n: number
	note?: string
	children: ReactNode
}) {
	if (n === 0) return null
	return (
		<section aria-label={title}>
			<div
				data-match="var-group"
				className="flex flex-wrap items-baseline gap-x-2 gap-y-0.5 border-t border-line bg-fill px-5.5 py-2.75 text-more text-ink-3 @max-fold:px-4"
			>
				<b className="font-semibold text-ink">{title}</b>
				<span className="tabular-nums">{n}</span>
				{note && <span className="ml-1 text-note">{note}</span>}
			</div>
			<ul>{children}</ul>
		</section>
	)
}

type Part = { id: string; name: string }

/** The lines of a list with a box before each: a name, and a few words at the right. */
function Pick({
	checked,
	onChange,
	name,
	mono,
	said,
}: {
	checked: boolean
	onChange: (on: boolean) => void
	name: string
	mono?: boolean
	said: string
}) {
	const id = useId()
	return (
		<li className="flex items-center gap-2.5 border-b border-line py-2.25 text-more">
			<Checkbox id={id} aria-label={name} checked={checked} onCheckedChange={(on) => onChange(on === true)} />
			<label
				htmlFor={id}
				className={cn('min-w-0 flex-1 cursor-pointer wrap-anywhere', mono && 'font-mono font-medium')}
			>
				{name}
			</label>
			<span className="text-note text-ink-3">{said}</span>
		</li>
	)
}

/**
 * Whether previews may use a secret (redesign/v10-refresh previews-secret.js, #2199, decision 0019): off until
 * an owner or admin lets it in, which is asked first; anyone who may change variables can take it out again.
 * Production's secrets never reach a preview, and the line says so in place of the switch.
 */
export function InPreviews({
	name,
	on: isOn,
	production,
	admin,
	onSet,
}: {
	name: string
	on: boolean
	production: boolean
	admin: boolean
	onSet: (on: boolean) => Promise<void>
}) {
	const [asking, setAsking] = useState(false)
	const [busy, setBusy] = useState(false)
	const id = useId()
	return (
		<div
			data-match="var-previews"
			className="mt-3 flex items-start gap-3 rounded-11 leading-normal border border-line bg-surface px-3.5 py-3"
		>
			<div className="min-w-0 flex-1">
				<p id={id} className="text-ui font-name">
					{production ? 'Never in previews' : 'Use in previews'}
				</p>
				<p className="mt-0.5 text-note text-ink-3">
					{production
						? 'Production’s secrets never reach a preview. Set this one on another copy to let previews use it.'
						: `Previews of your own pull requests get this value. Pull requests from outside never do.${
								admin || isOn ? '' : ' An owner or admin can turn it on.'
							}`}
				</p>
			</div>
			{!production && (
				<Switch
					aria-labelledby={id}
					checked={isOn}
					disabled={busy || (!admin && !isOn)}
					onCheckedChange={async (on) => {
						if (on) return setAsking(true)
						setBusy(true)
						await onSet(false)
						setBusy(false)
					}}
				/>
			)}
			<Confirm
				open={asking}
				onOpenChange={setAsking}
				destructive={false}
				title={`Let previews use ${name}?`}
				desc="Anyone who can open a pull request in your own repository could then read it in a preview. Pull requests from outside never get it. This is recorded in Activity."
				action="Let previews use it"
				onConfirm={() => onSet(true)}
			/>
		</div>
	)
}

/** What the panel changes: a name, the value it starts from, the parts it is for, and the rows Remove takes. */
export type Editing = { group: NameGroup; row?: VarEntry; parts: string[]; rows: VarEntry[] }

/** Changing a value: for which parts is asked in the same panel, so one press can change all of them. */
export function VariablePanel({
	app,
	editing,
	parts,
	previews,
	onSave,
	onRemove,
	onClose,
}: {
	app: string
	editing: Editing
	/** The app's parts that read variables. */
	parts: Part[]
	previews?: ReactNode
	onSave: (value: string, parts: string[]) => Promise<void>
	onRemove: () => void
	onClose: () => void
}) {
	const { group: g, row } = editing
	const [value, setValue] = useState(g.secret ? '' : (row?.value ?? ''))
	const [chosen, setChosen] = useState(editing.parts)
	const [error, setError] = useState('')
	const [busy, setBusy] = useState(false)
	const form = useId()
	const submit = async (e: FormEvent) => {
		e.preventDefault()
		if (!chosen.length) return setError('Choose at least one part.')
		if (g.secret && !value) return setError('Paste the new value.')
		setBusy(true)
		setError('')
		try {
			await onSave(value, chosen)
		} catch (x) {
			setError(x instanceof Error ? x.message : 'The variable was not saved. Try again.')
			setBusy(false)
		}
	}
	/** What a part has of this name now. */
	const has = (id: string) => {
		const v = g.values.find((x) => x.parts.includes(id))
		if (!v) return 'Has none'
		if (v.empty) return 'Empty now'
		return g.values.length === 1 ? '' : 'Has a value'
	}
	const box = {
		...noAutofill,
		'aria-label': `New value for ${g.name}`,
		placeholder: g.secret ? 'Paste the new value' : '',
		value,
		spellCheck: false,
	}
	// A file, or a value of several lines, needs a box that keeps its lines.
	const lines = !!row?.asFile || !!row?.value?.includes('\n')
	return (
		<SidePanel
			open
			onOpenChange={(o) => !o && onClose()}
			icon="braces"
			context={app}
			title={g.name}
			footer={
				<>
					<Button type="submit" form={form} disabled={busy}>
						Save
					</Button>
					<Button variant="outline" onClick={onClose}>
						Cancel
					</Button>
					{editing.rows.length > 0 && (
						<Button variant="ghost" className="ml-auto text-err-ink" onClick={onRemove}>
							Remove it
						</Button>
					)}
				</>
			}
		>
			<form id={form} onSubmit={submit} data-match="var-edit">
				<p className="mb-1.75 font-medium">New value</p>
				{lines ? (
					<textarea
						{...box}
						rows={8}
						className={cn(INPUT, 'h-auto resize-y py-2 font-mono text-more', g.secret && 'secret-dots')}
						onChange={(e) => setValue(e.target.value)}
					/>
				) : (
					<input
						{...box}
						autoComplete="off"
						className={cn(INPUT, 'font-mono text-more', g.secret && 'secret-dots')}
						onChange={(e) => setValue(e.target.value)}
						onKeyDown={(e) => {
							// Save stands outside the form, at the panel's foot.
							if (e.key !== 'Enter') return
							e.preventDefault()
							e.currentTarget.form?.requestSubmit()
						}}
					/>
				)}
				{parts.length > 1 && (
					<fieldset className="mt-4.5">
						<legend className="mb-1.75 font-medium">Which parts get it</legend>
						<ul>
							{parts.map((p) => (
								<Pick
									key={p.id}
									name={p.name}
									checked={chosen.includes(p.id)}
									said={has(p.id)}
									onChange={(on) => setChosen((c) => (on ? [...c, p.id] : c.filter((x) => x !== p.id)))}
								/>
							))}
						</ul>
						<p className="mt-2.5 text-note text-ink-3">Parts you leave out keep what they have.</p>
					</fieldset>
				)}
				<FormError>{error}</FormError>
			</form>
			{previews}
		</SidePanel>
	)
}

/** Above the list, when more than one value set for every part is hidden by empty ones. */
export function UnusedBanner({
	groups,
	canChange,
	onUse,
}: {
	groups: NameGroup[]
	canChange: boolean
	onUse: () => void
}) {
	if (groups.length < 2) return null
	return (
		<section
			data-match="var-unused"
			aria-label="Values not used"
			className="flex flex-wrap items-center gap-3.5 rounded-card max-page:rounded-13 bg-warn-soft px-5 py-3.75"
		>
			<Glyph name="alert" className="flex-none text-warn-ink" />
			<div className="min-w-0 flex-1 basis-60">
				<p className="font-semibold">{groups.length} values you set are not used</p>
				<p className="mt-0.75 text-more text-ink-2 wrap-anywhere">
					{groups.map((g) => g.name).join(', ')} are empty on some parts, and an empty value of a part’s own
					comes first.
				</p>
			</div>
			{canChange && <Button onClick={onUse}>Use the values for every part</Button>}
		</section>
	)
}

/** Shows the names first, each with where it is empty, and takes only the empty values away. */
export function UseSharedPanel({
	app,
	groups,
	parts,
	onUse,
	onClose,
}: {
	app: string
	groups: NameGroup[]
	parts: Part[]
	onUse: (groups: NameGroup[]) => Promise<void>
	onClose: () => void
}) {
	const [left, setLeft] = useState<string[]>([])
	const [error, setError] = useState('')
	const [busy, setBusy] = useState(false)
	const chosen = groups.filter((g) => !left.includes(g.name))
	return (
		<SidePanel
			open
			onOpenChange={(o) => !o && onClose()}
			icon="braces"
			context={app}
			title="Use the values for every part"
			footer={
				<>
					<Button
						disabled={busy || chosen.length === 0}
						onClick={async () => {
							setBusy(true)
							setError('')
							try {
								await onUse(chosen)
							} catch (e) {
								setError(e instanceof Error ? e.message : 'Nothing was changed. Try again.')
								setBusy(false)
							}
						}}
					>
						Use them
					</Button>
					<Button variant="outline" onClick={onClose}>
						Cancel
					</Button>
				</>
			}
		>
			<p>
				These are empty on some parts. The empty ones go, and those parts read the value you set for every
				part.
			</p>
			<ul className="my-3.5">
				{groups.map((g) => (
					<Pick
						key={g.name}
						name={g.name}
						mono
						checked={!left.includes(g.name)}
						said={`Empty on ${emptyOn(
							g.unused.map((u) => u.part),
							parts,
						)}`}
						onChange={(on) => setLeft((l) => (on ? l.filter((x) => x !== g.name) : [...l, g.name]))}
					/>
				))}
			</ul>
			<p>Leave one out if a part must really have it empty. Nothing runs differently until you deploy.</p>
			<FormError>{error}</FormError>
		</SidePanel>
	)
}

/** A small icon button at the end of a row. */
export function RowAct({
	icon,
	tip,
	label,
	brand,
	onClick,
}: {
	icon: 'eye' | 'eyeoff' | 'copy' | 'pencil'
	tip: string
	label: string
	brand?: boolean
	onClick: () => void
}) {
	return (
		<button
			type="button"
			className={cn(buttonVariants({ variant: 'ghost', size: 'icon-sm' }), brand && 'text-brand')}
			data-tip={tip}
			aria-label={label}
			onClick={onClick}
		>
			<Glyph name={icon} size={icon === 'eye' || icon === 'eyeoff' ? undefined : 'sm'} />
		</button>
	)
}
