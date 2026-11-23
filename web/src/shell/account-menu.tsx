// You, at the foot of the sidebar (v6): who is signed in and their role; it
// opens guidance hints and Sign out. Light or dark is the top bar's button.
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { LightbulbIcon, LogOutIcon } from 'lucide-react'
import { toast } from 'sonner'
import { api } from '@/api/client'
import { isSignedOut, useMe } from '@/auth/session'
import {
	DropdownMenu,
	DropdownMenuContent,
	DropdownMenuGroup,
	DropdownMenuItem,
	DropdownMenuLabel,
	DropdownMenuSeparator,
	DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { usePrefs } from '@/lib/prefs'
import { cn } from '@/lib/utils'

/** The account menu; folded shows only the initial. */
export function AccountMenu({ folded = false, role }: { folded?: boolean; role?: string }) {
	const me = useMe()
	const qc = useQueryClient()
	const navigate = useNavigate()
	const signOut = useMutation({
		mutationFn: () => api('/api/v1/auth/logout', { method: 'POST' }),
		onSuccess: () => {
			qc.clear()
			navigate({ to: '/signin' })
		},
		// "Not signed in" means the session already ended: the cache handler
		// takes the person to sign in, so there is nothing to report.
		onError: (err) => {
			if (!isSignedOut(err)) toast.error(err.message)
		},
	})
	const email = me.data?.user.email ?? ''
	const { hints, setHints } = usePrefs()
	return (
		<DropdownMenu>
			<DropdownMenuTrigger
				render={
					<button
						type="button"
						className={cn(
							'flex w-full items-center gap-2.5 rounded-lg px-2 py-1.5 text-left hover:bg-fill-2',
							folded && 'justify-center px-0',
						)}
						aria-label={`Your account: ${email}`}
					/>
				}
			>
				<span className="grid size-7 shrink-0 place-items-center rounded-full bg-fill-2 text-tag font-semibold text-ink">
					{email.slice(0, 1).toUpperCase()}
				</span>
				{!folded && (
					<span className="grid min-w-0 flex-1 leading-tight">
						<b className="truncate text-ui font-medium">{email}</b>
						{role && <span className="truncate text-xs text-ink-3">{role}</span>}
					</span>
				)}
			</DropdownMenuTrigger>
			<DropdownMenuContent align="start" side="top" className="min-w-56">
				<DropdownMenuGroup>
					<DropdownMenuLabel>
						<span className="block truncate text-ui font-medium text-foreground">{email}</span>
						{me.data?.user.instanceAdmin && <span className="block text-xs font-normal">Instance admin</span>}
					</DropdownMenuLabel>
				</DropdownMenuGroup>
				<DropdownMenuSeparator />
				<DropdownMenuItem onClick={() => setHints(!hints)}>
					<LightbulbIcon />
					{hints ? 'Hide guidance hints' : 'Show guidance hints'}
				</DropdownMenuItem>
				<DropdownMenuSeparator />
				<DropdownMenuItem disabled={signOut.isPending} onClick={() => signOut.mutate()}>
					<LogOutIcon />
					Sign out
				</DropdownMenuItem>
			</DropdownMenuContent>
		</DropdownMenu>
	)
}
