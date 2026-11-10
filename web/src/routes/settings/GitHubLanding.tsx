// Where GitHub sends people back to (/github?step=...): after the app was
// created, after an account was added or asked for, or when it failed, in
// the control server's own words. Each says what happened and leads back to
// Settings, GitHub in the right workspace.
import { Link } from '@tanstack/react-router'
import { useMe } from '@/auth/session'
import { PageHeader, Panel } from '@/components/kit'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { buttonVariants } from '@/components/ui/button'

/** What GitHub's return says. */
export type GitHubReturn = { step?: string; ws?: string; message?: string }

const SAID: Record<string, [title: string, text: string]> = {
	created: [
		'GitHub is connected',
		'The GitHub app was created for this control server. Now add the accounts and organisations whose code your services build.',
	],
	installed: [
		'The account was added',
		"GitHub can now share its repositories with this workspace. Choose a repository in a service's Source settings.",
	],
	requested: [
		'Waiting for an owner on GitHub',
		'GitHub asked an owner of the organisation to approve the app. Once they do, the account shows here by itself.',
	],
}

/** The page GitHub returns to. */
export function GitHubLanding({ step, ws, message }: GitHubReturn) {
	const me = useMe()
	const target = ws ?? me.data?.workspaces[0]?.id
	const [title, text] = SAID[step ?? ''] ?? [
		'Connecting GitHub did not finish',
		message ?? 'GitHub did not say why. Try again from Settings, GitHub.',
	]
	return (
		<div className="mx-auto max-w-xl p-6">
			<PageHeader title="GitHub" />
			<Panel>
				<Alert variant={SAID[step ?? ''] ? 'default' : 'destructive'}>
					<AlertTitle>{title}</AlertTitle>
					<AlertDescription>{text}</AlertDescription>
				</Alert>
				{target && (
					<Link
						to="/w/$ws/settings"
						params={{ ws: target }}
						search={{ tab: 'github' }}
						className={`mt-3 ${buttonVariants({ size: 'sm' })}`}
					>
						Back to Settings, GitHub
					</Link>
				)}
			</Panel>
		</div>
	)
}
