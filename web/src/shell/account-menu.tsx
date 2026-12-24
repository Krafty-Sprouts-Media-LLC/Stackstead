// You, at the foot of the menu (v6; v10's dark menu, redesign/v10 global82 .person8): who is
// signed in and their role; it opens Sign out. Light or dark is the top bar's button.
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { LogOutIcon } from 'lucide-react'
import { toast } from 'sonner'
import { api } from '@/api/client'
import { isSignedOut, useMe } from '@/auth/session'
import { Glyph } from '@/components/glyph'
import {
	DropdownMenu,
	DropdownMenuContent,
	DropdownMenuGroup,
	DropdownMenuItem,
	DropdownMenuLabel,
	DropdownMenuSeparator,
	DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { cn } from '@/lib/utils'

/** The account menu; folded shows only the initial; rail draws it on the dark workspace menu. */
export function AccountMenu({
	folded = false,
	role,
	rail = false,
}: {
	folded?: boolean
	role?: string
	rail?: boolean
}) {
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
					<button
						type="button"
						className={cn(
							'flex w-full items-center gap-2.5 rounded-lg px-2 py-1.5 text-left',
							rail
								? 'gap-3.5 rounded-none border-t border-rail-line px-1.25 py-3.5 text-more font-person whitespace-nowrap text-rail-text hover:bg-rail-hover short:py-3 shorter:py-2.25'
								: 'hover:bg-fill-2',
							folded && !rail && 'justify-center px-0',
							folded && rail && 'w-10',
						)}
						aria-label={`Your account: ${email}`}
						data-tip={rail && folded ? 'Your account' : undefined}
						data-tip-side="right"
						data-match={rail ? 'person' : undefined}
					/>
				}
			>
				<span
					className={cn(
						'grid shrink-0 place-items-center rounded-full font-semibold',
						rail
							? 'size-7.5 bg-rail-avatar text-xs font-bold text-rail-avatar-ink'
							: 'size-7 bg-fill-2 text-tag text-ink',
					)}
				>
					{email.slice(0, 1).toUpperCase()}
				</span>
				{!folded && (
					<span className="grid min-w-0 flex-1 leading-tight">
						<b className={cn('truncate font-medium', rail ? 'text-more text-rail-text' : 'text-ui')}>
							{email}
						</b>
						{role && (
							<span className={cn('truncate', rail ? 'text-tag text-rail-label' : 'text-xs text-ink-3')}>
								{role}
							</span>
						)}
					</span>
				)}
				{!folded && rail && <Glyph name="right" className="size-3.75 shrink-0 text-rail-label" />}
			</DropdownMenuTrigger>
			<DropdownMenuContent align="start" side="top" className="min-w-56">
				<DropdownMenuGroup>
					<DropdownMenuLabel>
						<span className="block truncate text-ui font-medium text-foreground">{email}</span>
						{me.data?.user.instanceAdmin && <span className="block text-xs font-normal">Instance admin</span>}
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
