// First-time setup: the person who installed the control server opens the
// one-time link the installer printed (/setup?token=...) and creates the
// first account and workspace.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link, useNavigate } from '@tanstack/react-router'
import { useState } from 'react'
import { toast } from 'sonner'
import { ApiError, api } from '@/api/client'
import {
	AuthField,
	AuthGo,
	AuthLayout,
	AuthText,
	FormError,
	MIN_PASSWORD,
	Notice,
	PasswordHint,
} from '@/auth/layout'
import { meQuery, setupStatusQuery } from '@/auth/session'
import { PRODUCT_NAME } from '@/brand'
import { Loading } from '@/routes/auth/Loading'

/** Prints the setup link again (the installer's settings must be loaded first). */
export const SETUP_LINK_COMMAND =
	"sudo sh -c 'set -a; . /etc/stackstead/brain.env; stackstead-brain setup-link'"

type SetupInput = { token: string; email: string; password: string; workspaceName: string }

/** The setup screen. token comes from the link's ?token=. */
export function SetupPage({ token }: { token?: string }) {
	const qc = useQueryClient()
	const navigate = useNavigate()
	const status = useQuery(setupStatusQuery)
	const [ws, setWs] = useState('')
	const [email, setEmail] = useState('')
	const [pw, setPw] = useState('')
	const setup = useMutation({
		mutationFn: (body: SetupInput) => api('/api/v1/setup', { method: 'POST', body }),
		onSuccess: async () => {
			qc.setQueryData(setupStatusQuery.queryKey, { needed: false })
			await qc.invalidateQueries({ queryKey: meQuery.queryKey })
			toast.success(`Your account is ready. Welcome to ${PRODUCT_NAME}.`)
			navigate({ to: '/' })
		},
		onError: (err) => {
			if (err instanceof ApiError && err.code === 'setup_done')
				qc.setQueryData(setupStatusQuery.queryKey, { needed: false })
		},
	})

	if (status.isPending) return <Loading />
	if (status.data && !status.data.needed)
		return (
			<AuthLayout icon="okc" title="Setup is already done">
				<Notice
					title="This setup link was already used"
					text="First-time setup only happens once. Sign in with the account that was created."
					action={
						<AuthGo nativeButton={false} render={<Link to="/signin" />}>
							Sign in
						</AuthGo>
					}
				/>
			</AuthLayout>
		)
	if (!token)
		return (
			<AuthLayout icon="rocket" title={`Set up ${PRODUCT_NAME}`}>
				<Notice
					title="Open the full setup link"
					text="The installer printed a link that ends in ?token=…. Open that link: this page cannot finish setup without it."
				/>
			</AuthLayout>
		)

	const ok = ws.trim() !== '' && email.includes('@') && pw.length >= MIN_PASSWORD
	return (
		<AuthLayout
			icon="rocket"
			title={`Set up ${PRODUCT_NAME}`}
			desc="You are the first person here. Create the admin account and your first workspace."
		>
			<form
				className="grid gap-4"
				onSubmit={(e) => {
					e.preventDefault()
					if (ok) setup.mutate({ token, email: email.trim(), password: pw, workspaceName: ws.trim() })
				}}
			>
				<AuthField
					label="Workspace name"
					id="ws"
					value={ws}
					onChange={(e) => setWs(e.target.value)}
					placeholder="Harbour & Pine Studio"
					autoFocus
					hint="Your team or company. You can add workspaces for clients later."
				/>
				<AuthField
					label="Your email"
					id="email"
					type="email"
					autoComplete="email"
					value={email}
					onChange={(e) => setEmail(e.target.value)}
					placeholder="you@example.com"
				/>
				<AuthField
					label="Password"
					id="pw"
					type="password"
					autoComplete="new-password"
					value={pw}
					onChange={(e) => setPw(e.target.value)}
					hint={<PasswordHint value={pw} />}
				/>
				<FormError>{setup.error?.message}</FormError>
				<AuthGo type="submit" disabled={!ok} busy={setup.isPending}>
					Create and sign in
				</AuthGo>
				<AuthText>
					You become the instance admin and the workspace owner. Next, Home walks you through adding a server
					and your first app.
				</AuthText>

				<details className="text-more">
					<summary className="w-fit cursor-pointer font-medium text-brand">Lost this link?</summary>
					<p className="mt-2.25 mb-1.75 text-ink-3">It works once. Print it again on the control server:</p>
					<code className="block rounded-8 bg-fill px-3 py-2.5 font-mono text-fine leading-relaxed select-all">
						{SETUP_LINK_COMMAND}
					</code>
				</details>
			</form>
		</AuthLayout>
	)
}
