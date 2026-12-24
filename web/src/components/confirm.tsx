// The question before an action (redesign/v10-refresh interiors.css .dlg, .decision82): an icon, red
// when something is lost, the title, the words, Cancel and the action at the right, in a 440px box
// over a dimmed page; and a compact select. Every question in the dashboard is this one.
// Confirm waits for the action: it shows a spinner, and the server's message if the action fails,
// instead of closing as if it had worked. Focus starts on Cancel.
import { AlertDialog } from '@base-ui/react/alert-dialog'
import { type ReactNode, useRef, useState } from 'react'
import { FormError } from '@/auth/layout'
import { copyQuietly } from '@/components/copy'
import { Glyph } from '@/components/glyph'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Spinner } from '@/components/ui/spinner'
import { cn } from '@/lib/utils'

/**
 * The last non-null value: a dialog keeps showing who or what it is about
 * while it animates closed, after the selection has been cleared.
 */
export function useLast<T>(value: T | null): T | null {
	const last = useRef<T | null>(value)
	if (value != null) last.current = value
	return last.current
}

/**
 * Asks before an action. typed, when set, must be typed exactly to enable it;
 * body goes under the words (lists, buttons); blocked keeps the action off
 * while something must be done first.
 */
export function Confirm({
	open,
	onOpenChange,
	title,
	desc,
	body,
	children,
	action,
	typed,
	blocked = false,
	destructive = true,
	onConfirm,
}: {
	open: boolean
	onOpenChange: (o: boolean) => void
	title: ReactNode
	desc: ReactNode
	body?: ReactNode
	/** The same place as body, for what is long. */
	children?: ReactNode
	action: string
	typed?: string
	blocked?: boolean
	destructive?: boolean
	/** Runs the action; a rejected promise keeps the dialog open with its message. */
	onConfirm: () => Promise<unknown>
}) {
	const [text, setText] = useState('')
	const [busy, setBusy] = useState(false)
	const [error, setError] = useState('')
	const ok = !typed || text.trim() === typed
	// What the click on the name did, shown briefly (#1615): the line says
	// so itself, once, and only as the copy went.
	const [copied, setCopied] = useState<'yes' | 'no' | ''>('')
	const copyName = async () => {
		if (!typed) return
		setCopied((await copyQuietly(typed)) ? 'yes' : 'no')
		setTimeout(() => setCopied(''), 1500)
	}
	const close = (o: boolean) => {
		if (!o) {
			setText('')
			setError('')
		}
		onOpenChange(o)
	}
	return (
		<AlertDialog.Root open={open} onOpenChange={close}>
			<AlertDialog.Portal>
				{/* On the layer every panel, list and tip shares, so what opens last, a list inside this box too, is on top.
				    A click beside the box is Cancel, unless a name is being typed. */}
				<AlertDialog.Backdrop
					data-match="veil"
					onClick={() => !busy && !typed && close(false)}
					className="fixed inset-0 z-50 animate-veil bg-veil motion-reduce:animate-none"
				/>
				<AlertDialog.Popup
					data-match="dlg"
					className="fixed top-1/2 left-1/2 z-50 max-h-dlg w-dlg -translate-x-1/2 -translate-y-1/2 animate-dlg overflow-auto rounded-card border border-line bg-surface p-6 tracking-body wrap-anywhere text-ink shadow-ask outline-none motion-reduce:animate-none max-page:rounded-13"
				>
					<span
						aria-hidden
						data-match="dlg-icon"
						className={cn(
							'mb-3.5 inline-grid size-10 place-items-center rounded-11',
							destructive ? 'bg-err-soft text-err-ink' : 'bg-brand-soft text-brand',
						)}
					>
						<Glyph name={destructive ? 'alert' : 'info'} />
					</span>
					<AlertDialog.Title data-match="dlg-h" className="text-ask font-panel tracking-ask">
						{title}
					</AlertDialog.Title>
					<AlertDialog.Description
						render={<div />}
						data-match="dlg-p"
						className="mt-2 leading-lost text-ink-2"
					>
						{desc}
					</AlertDialog.Description>
					{body}
					{children}
					{typed && (
						<div className="mt-4 grid gap-1.5">
							<div className="flex items-baseline gap-2">
								<label htmlFor="confirm-typed" className="text-ui">
									Type{' '}
									{/* A span, not a button: a button inside the label would take the
									    label's place as its control. Click, Enter and Space copy. */}
									{/* biome-ignore lint/a11y/useSemanticElements: see above. */}
									<span
										role="button"
										tabIndex={0}
										title="Copy"
										onClick={copyName}
										onKeyDown={(e) => {
											if (e.key === 'Enter' || e.key === ' ') {
												e.preventDefault()
												copyName()
											}
										}}
										className="group inline-flex cursor-pointer items-center gap-1 rounded-md font-mono font-medium hover:bg-fill focus-visible:outline-2 focus-visible:outline-brand"
									>
										{typed}
										<Glyph
											name="copy"
											size="sm"
											className="size-3 opacity-0 group-hover:opacity-100 group-focus-visible:opacity-100"
										/>
									</span>{' '}
									to confirm
								</label>
								<span
									role="status"
									className={cn('text-note', copied === 'no' ? 'text-warn-ink' : 'text-ok-ink')}
								>
									{copied === 'yes'
										? 'Copied'
										: copied === 'no'
											? 'Could not copy; select the name and copy it'
											: ''}
								</span>
							</div>
							<Input
								id="confirm-typed"
								value={text}
								onChange={(e) => setText(e.target.value)}
								autoComplete="off"
								className="font-mono"
							/>
						</div>
					)}
					<FormError>{error}</FormError>
					<div
						data-match="dlg-acts"
						className="mt-5 flex flex-wrap justify-end gap-2.25 border-t border-line pt-4"
					>
						<AlertDialog.Close render={<Button variant="ghost" />}>Cancel</AlertDialog.Close>
						<Button
							variant={destructive ? 'destructive' : 'default'}
							disabled={!ok || busy || blocked}
							onClick={async () => {
								setBusy(true)
								setError('')
								try {
									await onConfirm()
									close(false)
								} catch (err) {
									setError(err instanceof Error ? err.message : 'Something went wrong. Try again.')
								} finally {
									setBusy(false)
								}
							}}
						>
							{busy && <Spinner data-icon="inline-start" />}
							{action}
						</Button>
					</div>
				</AlertDialog.Popup>
			</AlertDialog.Portal>
		</AlertDialog.Root>
	)
}

/** A small select with an accessible label. */
export function Pick({
	value,
	onChange,
	options,
	label,
	className,
	disabled,
}: {
	value: string
	onChange: (v: string) => void
	options: [value: string, label: string][]
	label: string
	className?: string
	disabled?: boolean
}) {
	const items = options.map(([v, l]) => ({ value: v, label: l }))
	return (
		<Select
			items={items}
			value={value}
			onValueChange={(v) => v != null && onChange(String(v))}
			disabled={disabled}
		>
			<SelectTrigger size="sm" className={cn('text-ui', className)} aria-label={label}>
				<SelectValue />
			</SelectTrigger>
			<SelectContent>
				{items.map((i) => (
					<SelectItem key={i.value} value={i.value} className="text-ui">
						{i.label}
					</SelectItem>
				))}
			</SelectContent>
		</Select>
	)
}
