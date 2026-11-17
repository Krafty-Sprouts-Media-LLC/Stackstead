// The avatar menu at the top right: who is signed in, light or dark,
// guidance hints, and Sign out. In the new frame the theme and the hints
// moved here from the sidebar's foot.
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { LightbulbIcon, LogOutIcon, MoonIcon, SunIcon } from 'lucide-react'
import { toast } from 'sonner'
import { api } from '@/api/client'
import { isSignedOut, useMe } from '@/auth/session'
import { Avatar, AvatarFallback } from '@/components/ui/avatar'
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
import { useTheme } from '@/lib/theme'

/** The account menu. */
export function AccountMenu() {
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
	const { resolvedTheme, setTheme } = useTheme()
	const dark = resolvedTheme === 'dark'
	return (
		<DropdownMenu>
			<DropdownMenuTrigger
				render={
					<button type="button" className="ml-auto rounded-full" aria-label={`Your account: ${email}`} />
				}
			>
				<Avatar size="sm">
					<AvatarFallback>{email.slice(0, 1).toUpperCase()}</AvatarFallback>
				</Avatar>
			</DropdownMenuTrigger>
			<DropdownMenuContent align="end" className="min-w-56">
				<DropdownMenuGroup>
					<DropdownMenuLabel>
						<span className="block truncate text-[13px] font-medium text-foreground">{email}</span>
						{me.data?.user.instanceAdmin && (
							<span className="block text-[12px] font-normal">Instance admin</span>
						)}
					</DropdownMenuLabel>
				</DropdownMenuGroup>
				<DropdownMenuSeparator />
				<DropdownMenuItem onClick={() => setTheme(dark ? 'light' : 'dark')}>
					{dark ? <SunIcon /> : <MoonIcon />}
					{dark ? 'Light' : 'Dark'} mode
				</DropdownMenuItem>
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
