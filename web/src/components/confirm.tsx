// A confirmation dialog for actions that change who can do what, and a
// compact select, both from the approved design (demo v4 pages/observe/ui.tsx).
// Confirm waits for the action: it shows a spinner, and the server's message
// if the action fails, instead of closing as if it had worked.
import { type ReactNode, useRef, useState } from 'react'
import { FormError } from '@/auth/layout'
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

/** Asks before an action. typed, when set, must be typed exactly to enable it. */
export function Confirm({
	open,
	onOpenChange,
	title,
	desc,
	action,
	typed,
	destructive = true,
	onConfirm,
}: {
	open: boolean
	onOpenChange: (o: boolean) => void
	title: ReactNode
	desc: ReactNode
	action: string
	typed?: string
	destructive?: boolean
	/** Runs the action; a rejected promise keeps the dialog open with its message. */
	onConfirm: () => Promise<unknown>
}) {
	const [text, setText] = useState('')
	const [busy, setBusy] = useState(false)
	const [error, setError] = useState('')
	const ok = !typed || text.trim() === typed
	const close = (o: boolean) => {
		if (!o) {
			setText('')
			setError('')
		}
		onOpenChange(o)
	}
	return (
		<AlertDialog open={open} onOpenChange={close}>
			<AlertDialogContent>
				<AlertDialogHeader>
					<AlertDialogTitle>{title}</AlertDialogTitle>
					<AlertDialogDescription>{desc}</AlertDialogDescription>
				</AlertDialogHeader>
				{typed && (
					<div className="grid gap-1.5">
						<label htmlFor="confirm-typed" className="text-[13px]">
							Type <span className="font-mono font-medium">{typed}</span> to confirm
						</label>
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
				<AlertDialogFooter>
					<AlertDialogCancel>Cancel</AlertDialogCancel>
					<Button
						variant={destructive ? 'destructive' : 'default'}
						disabled={!ok || busy}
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
			<SelectTrigger size="sm" className={cn('text-[13px]', className)} aria-label={label}>
				<SelectValue />
			</SelectTrigger>
			<SelectContent>
				{items.map((i) => (
					<SelectItem key={i.value} value={i.value} className="text-[13px]">
						{i.label}
					</SelectItem>
				))}
			</SelectContent>
		</Select>
	)
}
