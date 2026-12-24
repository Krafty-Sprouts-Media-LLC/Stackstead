// Small pieces the service page's tabs share: a health check, DNS state and
// certificate state in plain words, and a label-and-control settings row.
import type { ReactNode } from 'react'

/** A settings row: label and help on the left, the control on the right. */
export function Field({
	label,
	help,
	htmlFor,
	children,
}: {
	label: string
	help?: ReactNode
	htmlFor?: string
	children: ReactNode
}) {
	return (
		<div className="flex flex-col gap-1.5 py-3 first:pt-0 last:pb-0 sm:flex-row sm:gap-4">
			<div className="sm:w-55 sm:shrink-0">
				<label htmlFor={htmlFor} className="text-ui font-medium">
					{label}
				</label>
				{help && <p className="mt-0.5 text-note text-ink-3">{help}</p>}
			</div>
			<div className="min-w-0 flex-1">{children}</div>
		</div>
	)
}

/** Rows of Fields with lines between them. */
export function Rows({ children }: { children: ReactNode }) {
	return <div className="divide-y divide-line divide-line">{children}</div>
}

/** A setting with its label and help above the control, for a narrow side panel where a row would squeeze the control. */
export function Labelled({
	label,
	help,
	htmlFor,
	children,
}: {
	label: string
	help?: ReactNode
	htmlFor?: string
	children: ReactNode
}) {
	return (
		<div className="grid gap-1.5">
			<label htmlFor={htmlFor} className="text-ui font-medium">
				{label}
			</label>
			{help && <p className="text-note text-ink-3">{help}</p>}
			{children}
		</div>
	)
}
