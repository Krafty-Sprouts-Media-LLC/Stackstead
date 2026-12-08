// A secret value's field: dots until the eye shows it, and kept out of
// password managers, so a saved login is never offered or filled there
// without anyone seeing it (#1616).
import { type ComponentProps, useState } from 'react'
import { Glyph } from '@/components/glyph'
import { Input } from '@/components/ui/input'
import { cn } from '@/lib/utils'

/**
 * Attributes that tell browsers and password managers (1Password, LastPass,
 * Bitwarden, Dashlane) this is not a sign-in field: nothing saved is
 * offered or filled. For every plain field near a secret one too: a
 * manager that takes the page for a sign-in form fills the nearest text
 * field with the account's email.
 */
export const noAutofill = {
	autoComplete: 'off',
	'data-1p-ignore': 'true',
	'data-lpignore': 'true',
	'data-bwignore': 'true',
	'data-form-type': 'other',
} as const

/** A secret value: dots, an eye to show and hide it, never autofilled. */
export function SecretInput({ className, ...props }: Omit<ComponentProps<'input'>, 'type'>) {
	const [shown, setShown] = useState(false)
	return (
		<span className="relative block">
			<Input
				{...props}
				{...noAutofill}
				// "new-password": browsers never fill a saved login here.
				autoComplete="new-password"
				type={shown ? 'text' : 'password'}
				className={cn(className, 'pr-9')}
			/>
			<button
				type="button"
				onClick={() => setShown((s) => !s)}
				aria-label={shown ? 'Hide the value' : 'Show the value'}
				aria-pressed={shown}
				className="absolute inset-y-0 right-0 flex w-9 items-center justify-center text-ink-3 hover:text-ink"
			>
				<Glyph name={shown ? 'eyeoff' : 'eye'} size="sm" />
			</button>
		</span>
	)
}
