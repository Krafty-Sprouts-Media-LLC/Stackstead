// V7's question before an action (redesign/v7 app.js confirmBox, .dlg and
// .veil in app.css): a title, the words, Cancel and the action at the right,
// in a 440px box over a dimmed page. Like Confirm, it waits for the action:
// a spinner while it runs, and the server's words if it fails, instead of
// closing as if it had worked. Clicking the dimmed page is Cancel, as drawn;
// focus starts on Cancel (safer than the drawing's none).
import { AlertDialog } from '@base-ui/react/alert-dialog'
import { type ReactNode, useState } from 'react'
import { FormError } from '@/auth/layout'
import { Button } from '@/components/ui/button'
import { Spinner } from '@/components/ui/spinner'

export function Confirm7({
	open,
	onOpenChange,
	title,
	desc,
	action,
	onConfirm,
	children,
}: {
	open: boolean
	onOpenChange: (o: boolean) => void
	title: string
	desc: ReactNode
	action: string
	/** Runs the action; a rejected promise keeps the box open with its message. */
	onConfirm: () => Promise<unknown>
	/** What comes under the words and is not a sentence: a list of what the action changes. */
	children?: ReactNode
}) {
	const [busy, setBusy] = useState(false)
	const [error, setError] = useState('')
	const close = (o: boolean) => {
		if (!o) setError('')
		onOpenChange(o)
	}
	return (
		<AlertDialog.Root open={open} onOpenChange={close}>
			<AlertDialog.Portal>
				<AlertDialog.Backdrop
					data-v7="veil"
					onClick={() => !busy && close(false)}
					className="fixed inset-0 z-70 animate-veil bg-veil motion-reduce:animate-none"
				/>
				<AlertDialog.Popup
					data-v7="dlg"
					className="fixed top-1/2 left-1/2 z-71 w-dlg -translate-x-1/2 -translate-y-1/2 animate-dlg rounded-card bg-surface p-5.5 text-ink shadow-float outline-none motion-reduce:animate-none"
				>
					<AlertDialog.Title data-v7="dlg-h" className="text-head font-semibold tracking-lead">
						{title}
					</AlertDialog.Title>
					<AlertDialog.Description render={<div />} data-v7="dlg-p" className="mt-2 text-ink-2">
						{desc}
					</AlertDialog.Description>
					{children}
					<FormError>{error}</FormError>
					<div data-v7="dlg-acts" className="mt-5 flex justify-end gap-2">
						<AlertDialog.Close render={<Button variant="ghost" />}>Cancel</AlertDialog.Close>
						<Button
							disabled={busy}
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
