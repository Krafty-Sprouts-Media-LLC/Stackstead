// v6's confirmation box (redesign/v6 .dlg: a 17px title, the words in ink-2,
// Cancel and the action at the right) and a compact select, shared by about
// 30 screens.
// Confirm waits for the action: it shows a spinner, and the server's message
// if the action fails, instead of closing as if it had worked.
import { type ReactNode, useRef, useState } from 'react'
import { FormError } from '@/auth/layout'
import { copyQuietly } from '@/components/copy'
import { Glyph } from '@/components/glyph'
import {
	AlertDialog,
	AlertDialogCancel,
	AlertDialogContent,
	AlertDialogDescription,
	AlertDialogFooter,
	AlertDialogHeader,
	AlertDialogTitle,
} from '@/components/ui/alert-dialog'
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
		<AlertDialog open={open} onOpenChange={close}>
			<AlertDialogContent className="gap-0 rounded-2xl p-5.5 sm:max-w-md">
				<AlertDialogHeader className="gap-2 text-left sm:place-items-start">
					<AlertDialogTitle className="text-head font-semibold tracking-tight">{title}</AlertDialogTitle>
					<AlertDialogDescription className="text-ui text-ink-2">{desc}</AlertDialogDescription>
				</AlertDialogHeader>
				{body}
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
										? 'Could not copy. Select it and copy it yourself.'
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
				<AlertDialogFooter className="m-0 mt-5 border-0 bg-transparent p-0">
					<AlertDialogCancel variant="ghost">Cancel</AlertDialogCancel>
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
				</AlertDialogFooter>
			</AlertDialogContent>
		</AlertDialog>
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
