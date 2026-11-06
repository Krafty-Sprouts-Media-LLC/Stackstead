// Signed-out screens: first-time setup, sign in, the two-step code, accepting
// an invite, and setting a password from a password link. Copy follows the
// real API's messages (internal/api), so the build reuses it word for word.
import { useState } from 'react'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { Field, FieldDescription, FieldError, FieldGroup, FieldLabel } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { InputOTP, InputOTPGroup, InputOTPSeparator, InputOTPSlot } from '@/components/ui/input-otp'
import { Spinner } from '@/components/ui/spinner'
import { EmptyState, Tag } from '../../components/kit'
import { useApp } from '../../state'
import { AuthLayout, PasswordHint, useDemoState } from './layout'

/** Waits a moment, as a real request would, then runs done. */
function useSubmit(done: () => void): [boolean, () => void] {
	const [busy, setBusy] = useState(false)
	return [
		busy,
		() => {
			setBusy(true)
			setTimeout(() => {
				setBusy(false)
				done()
			}, 700)
		},
	]
}

/* ---------- First-time setup ---------- */

export function SetupPage() {
	const { go } = useApp()
	const state = useDemoState<'ready' | 'used'>('ready')
	const [ws, setWs] = useState('')
	const [email, setEmail] = useState('')
	const [pw, setPw] = useState('')
	const [busy, submit] = useSubmit(() => {
		toast.success('Your account is ready. Welcome to Stackstead.')
		go('#/home')
	})
	const ok = ws.trim() !== '' && email.includes('@') && pw.length >= 12
	const states: [string, string][] = [
		['ready', 'Setup link'],
		['used', 'Link already used'],
	]
	if (state === 'used')
		return (
			<AuthLayout title="Setup is already done" states={states}>
				<EmptyState
					icon="ph-check-circle"
					title="This setup link was already used"
					text="First-time setup only happens once. Sign in with the account that was created."
					action={
						<Button nativeButton={false} render={<a href="#/signin" />}>
							Sign in
						</Button>
					}
				/>
			</AuthLayout>
		)
	return (
		<AuthLayout
			title="Set up Stackstead"
			desc="You are the first person here. Create the admin account and your first workspace."
			states={states}
			footer="This link works once. If you lose it, print it again on the control server: sudo sh -c 'set -a; . /etc/stackstead/brain.env; stackstead-brain setup-link'"
		>
			<form
				onSubmit={(e) => {
					e.preventDefault()
					if (ok) submit()
				}}
			>
				<FieldGroup className="gap-4">
					<Field>
						<FieldLabel htmlFor="ws">Workspace name</FieldLabel>
						<Input id="ws" value={ws} onChange={(e) => setWs(e.target.value)} placeholder="Harbour & Pine Studio" autoFocus />
						<FieldDescription>Your team or company. You can add workspaces for clients later.</FieldDescription>
					</Field>
					<Field>
						<FieldLabel htmlFor="email">Your email</FieldLabel>
						<Input id="email" type="email" autoComplete="email" value={email} onChange={(e) => setEmail(e.target.value)} placeholder="you@example.com" />
					</Field>
					<Field>
						<FieldLabel htmlFor="pw">Password</FieldLabel>
						<Input id="pw" type="password" autoComplete="new-password" value={pw} onChange={(e) => setPw(e.target.value)} />
						<FieldDescription>
							<PasswordHint value={pw} />
						</FieldDescription>
					</Field>
					<Button type="submit" disabled={!ok || busy} className="w-full">
						{busy && <Spinner data-icon="inline-start" />}
						Create account and open the dashboard
					</Button>
					<p className="text-[12px] text-muted-foreground">You become the instance admin and the workspace owner. Two-step sign-in is optional; you can turn it on afterwards.</p>
				</FieldGroup>
			</form>
		</AuthLayout>
	)
}

/* ---------- Sign in ---------- */

export function SignInPage() {
	const { go } = useApp()
	const state = useDemoState<'ready' | 'wrong' | 'locked'>('ready')
	const [email, setEmail] = useState(state === 'ready' ? '' : 'kingsley@harbourpine.example')
	const [pw, setPw] = useState('')
	const [busy, submit] = useSubmit(() => go('#/signin/code'))
	return (
		<AuthLayout
			title="Sign in"
			desc="To the Harbour & Pine control centre."
			states={[
				['ready', 'Sign in'],
				['wrong', 'Wrong password'],
				['locked', 'Too many attempts'],
			]}
			footer={
				<>
					Forgot your password? An instance admin can give you a password link from <span className="font-medium text-foreground">Settings, People</span>.
				</>
			}
		>
			<form
				onSubmit={(e) => {
					e.preventDefault()
					if (state === 'ready') submit()
				}}
			>
				<FieldGroup className="gap-4">
					<Field>
						<FieldLabel htmlFor="email">Email</FieldLabel>
						<Input id="email" type="email" autoComplete="username" value={email} onChange={(e) => setEmail(e.target.value)} autoFocus={state === 'ready'} />
					</Field>
					<Field data-invalid={state === 'wrong' || undefined}>
						<FieldLabel htmlFor="pw">Password</FieldLabel>
						<Input id="pw" type="password" autoComplete="current-password" value={pw} onChange={(e) => setPw(e.target.value)} aria-invalid={state === 'wrong' || undefined} autoFocus={state === 'wrong'} />
						{state === 'wrong' && (
							<FieldError>That email and password don't match. Check for typos, or ask your workspace owner to reset access.</FieldError>
						)}
					</Field>
					{state === 'locked' && (
						<p role="alert" className="text-[13px] text-destructive">
							Too many attempts. Wait 15 minutes, then try again.
						</p>
					)}
					<Button type="submit" disabled={busy || state === 'locked'} className="w-full">
						{busy && <Spinner data-icon="inline-start" />}
						Sign in
					</Button>
				</FieldGroup>
			</form>
		</AuthLayout>
	)
}

/* ---------- Two-step code ---------- */

export function CodePage() {
	const { go } = useApp()
	const state = useDemoState<'ready' | 'wrong'>('ready')
	const [code, setCode] = useState('')
	const [busy, submit] = useSubmit(() => {
		toast.success('Signed in.')
		go('#/home')
	})
	return (
		<AuthLayout
			title="Two-step sign-in"
			desc="Enter the 6-digit code from your authenticator app."
			states={[
				['ready', 'Enter code'],
				['wrong', 'Code did not match'],
			]}
			footer="Lost your phone? An instance admin can reset two-step sign-in for you from Settings, People."
		>
			<form
				onSubmit={(e) => {
					e.preventDefault()
					if (code.length === 6) submit()
				}}
				className="space-y-4"
			>
				<div className="flex justify-center">
					<InputOTP
						maxLength={6}
						value={code}
						onChange={(v: string) => {
							setCode(v)
							if (v.length === 6 && state === 'ready') submit()
						}}
						autoFocus
						aria-label="Six-digit code"
						aria-invalid={state === 'wrong' || undefined}
					>
						<InputOTPGroup>
							<InputOTPSlot index={0} />
							<InputOTPSlot index={1} />
							<InputOTPSlot index={2} />
						</InputOTPGroup>
						<InputOTPSeparator />
						<InputOTPGroup>
							<InputOTPSlot index={3} />
							<InputOTPSlot index={4} />
							<InputOTPSlot index={5} />
						</InputOTPGroup>
					</InputOTP>
				</div>
				{state === 'wrong' && (
					<p role="alert" className="text-center text-[13px] text-destructive">
						That code didn't match. Codes change every 30 seconds: use the one showing now.
					</p>
				)}
				<Button type="submit" disabled={code.length < 6 || busy} className="w-full">
					{busy && <Spinner data-icon="inline-start" />}
					Continue
				</Button>
				<p className="text-center text-[12px] text-muted-foreground">
					<a href="#/signin" className="underline underline-offset-2">
						Use a different account
					</a>
				</p>
			</form>
		</AuthLayout>
	)
}

/* ---------- Accept an invite ---------- */

const ROLE: Record<string, string> = {
	Owner: 'Everything, including removing servers and deleting the workspace.',
	Admin: 'Everything except removing owners, removing servers and deleting the workspace.',
	Developer: 'Deploy and change apps, read logs, use app terminals. No access to people, servers or integrations.',
	Viewer: 'See status, charts, uptime and backups. Cannot change anything, and cannot read logs or secret values.',
}

export function InvitePage() {
	const { go } = useApp()
	const state = useDemoState<'new' | 'existing' | 'other' | 'invalid'>('new')
	const [pw, setPw] = useState('')
	const [busy, submit] = useSubmit(() => {
		toast.success('You joined Okafor Bakeries.')
		go('#/home')
	})
	const states: [string, string][] = [
		['new', 'New person'],
		['existing', 'Has an account'],
		['other', 'Signed in as someone else'],
		['invalid', 'Used or expired'],
	]
	if (state === 'invalid')
		return (
			<AuthLayout title="This invite cannot be used" states={states}>
				<EmptyState
					icon="ph-warning-circle"
					title="This invite link was already used or has expired"
					text="Invite links work once and expire after 7 days. Ask whoever invited you for a new one."
				/>
			</AuthLayout>
		)
	const invite = (
		<div className="mb-5 rounded-lg border bg-muted/40 p-3 text-[13px]">
			<p>
				<span className="font-medium">chidi@okafor.example</span> is invited to <span className="font-medium">Okafor Bakeries</span> as
			</p>
			<p className="mt-2 flex items-start gap-2">
				<Tag>Owner</Tag>
				<span className="text-muted-foreground">{ROLE.Owner}</span>
			</p>
		</div>
	)
	return (
		<AuthLayout title="You're invited" desc="Kingsley invited you to a workspace on this control server." states={states}>
			{invite}
			{state === 'new' && (
				<form
					onSubmit={(e) => {
						e.preventDefault()
						if (pw.length >= 12) submit()
					}}
				>
					<FieldGroup className="gap-4">
						<Field>
							<FieldLabel htmlFor="pw">Choose a password</FieldLabel>
							<Input id="pw" type="password" autoComplete="new-password" value={pw} onChange={(e) => setPw(e.target.value)} autoFocus />
							<FieldDescription>
								<PasswordHint value={pw} />
							</FieldDescription>
						</Field>
						<Button type="submit" disabled={pw.length < 12 || busy} className="w-full">
							{busy && <Spinner data-icon="inline-start" />}
							Create account and join
						</Button>
					</FieldGroup>
				</form>
			)}
			{state === 'existing' && (
				<div className="space-y-3">
					<p className="text-[13px]">You already have an account with this email. Sign in, and the invite is accepted straight away.</p>
					<Button className="w-full" onClick={() => go('#/signin')}>
						Sign in to accept
					</Button>
				</div>
			)}
			{state === 'other' && (
				<div className="space-y-3">
					<p className="text-[13px]">
						You're signed in as <span className="font-medium">kingsley@harbourpine.example</span>. This invite is for{' '}
						<span className="font-medium">chidi@okafor.example</span>, so it cannot be accepted from this account.
					</p>
					<Button className="w-full" variant="outline" onClick={() => go('#/signin')}>
						Sign out and continue as chidi@okafor.example
					</Button>
				</div>
			)}
		</AuthLayout>
	)
}

/* ---------- Password link ---------- */

export function ResetPage() {
	const { go } = useApp()
	const state = useDemoState<'ready' | 'expired'>('ready')
	const [pw, setPw] = useState('')
	const [again, setAgain] = useState('')
	const [busy, submit] = useSubmit(() => {
		toast.success('Password changed. Sign in with your new password.')
		go('#/signin')
	})
	const states: [string, string][] = [
		['ready', 'Valid link'],
		['expired', 'Used or expired'],
	]
	if (state === 'expired')
		return (
			<AuthLayout title="This link cannot be used" states={states}>
				<EmptyState
					icon="ph-warning-circle"
					title="This password link was already used or has expired"
					text="Password links work once, within one hour. Ask an instance admin for a new one."
				/>
			</AuthLayout>
		)
	const mismatch = again.length > 0 && again !== pw
	return (
		<AuthLayout title="Set a new password" desc="For adaeze@harbourpine.example. This link works once, for one hour." states={states}>
			<form
				onSubmit={(e) => {
					e.preventDefault()
					if (pw.length >= 12 && pw === again) submit()
				}}
			>
				<FieldGroup className="gap-4">
					<Field>
						<FieldLabel htmlFor="pw">New password</FieldLabel>
						<Input id="pw" type="password" autoComplete="new-password" value={pw} onChange={(e) => setPw(e.target.value)} autoFocus />
						<FieldDescription>
							<PasswordHint value={pw} />
						</FieldDescription>
					</Field>
					<Field data-invalid={mismatch || undefined}>
						<FieldLabel htmlFor="again">Type it again</FieldLabel>
						<Input id="again" type="password" autoComplete="new-password" value={again} onChange={(e) => setAgain(e.target.value)} aria-invalid={mismatch || undefined} />
						{mismatch && <FieldError>The two passwords are different.</FieldError>}
					</Field>
					<Button type="submit" disabled={pw.length < 12 || pw !== again || busy} className="w-full">
						{busy && <Spinner data-icon="inline-start" />}
						Set password
					</Button>
					<p className="text-[12px] text-muted-foreground">Every place you are signed in now is signed out, so only the new password works.</p>
				</FieldGroup>
			</form>
		</AuthLayout>
	)
}
