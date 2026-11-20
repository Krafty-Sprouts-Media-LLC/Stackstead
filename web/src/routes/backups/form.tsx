// Small form parts the backups dialogs share: a labelled input and a
// labelled select. Labels are tied to their controls for screen readers.
import { type ReactNode, useId } from 'react'
import { Input } from '@/components/ui/input'

/** A labelled text input. */
export function Field({
	label,
	hint,
	value,
	onChange,
	type = 'text',
	placeholder,
	required,
	autoComplete = 'off',
}: {
	label: string
	hint?: ReactNode
	value: string
	onChange: (v: string) => void
	type?: string
	placeholder?: string
	required?: boolean
	autoComplete?: string
}) {
	const id = useId()
	return (
		<div className="grid content-start gap-1.5">
			<label htmlFor={id} className="text-[13px] font-medium">
				{label}
			</label>
			<Input
				id={id}
				type={type}
				value={value}
				placeholder={placeholder}
				required={required}
				autoComplete={autoComplete}
				onChange={(e) => onChange(e.target.value)}
			/>
			{hint && <p className="text-[12px] text-ink-3">{hint}</p>}
		</div>
	)
}

/** A labelled select. */
export function Choice({
	label,
	value,
	onChange,
	options,
}: {
	label: string
	value: string
	onChange: (v: string) => void
	options: [value: string, label: string][]
}) {
	const id = useId()
	return (
		<div className="grid content-start gap-1.5">
			<label htmlFor={id} className="text-[13px] font-medium">
				{label}
			</label>
			<select
				id={id}
				value={value}
				onChange={(e) => onChange(e.target.value)}
				className="h-8 rounded-lg border bg-surface px-2 text-[13px]"
			>
				{options.map(([v, l]) => (
					<option key={v} value={v}>
						{l}
					</option>
				))}
			</select>
		</div>
	)
}
