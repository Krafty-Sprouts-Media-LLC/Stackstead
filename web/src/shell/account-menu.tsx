// The avatar menu at the top right: who is signed in, and Sign out.
// "Your account" and "Password and two-step sign-in" join it with their
// settings screens (#14).
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { LogOutIcon } from 'lucide-react'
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
				<DropdownMenuItem disabled={signOut.isPending} onClick={() => signOut.mutate()}>
					<LogOutIcon />
					Sign out
				</DropdownMenuItem>
			</DropdownMenuContent>
		</DropdownMenu>
	)
}
