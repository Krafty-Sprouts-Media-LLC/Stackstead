// Lets a part read, one by one, shared values a person limited to other parts
// (#1244). Joining the app's group never gives them by itself: each may be a
// secret, so each is a choice of its own.
import { useState } from 'react'
import { FormError } from '@/auth/layout'
import { Button } from '@/components/ui/button'
import { Spinner } from '@/components/ui/spinner'
import { shareWith } from '@/routes/apps/app-values'

/** One button per value: "Let <who> read NAME". */
export function LetRead({
	ws,
	serviceId,
	part,
	who,
	names,
}: {
	ws: string
	serviceId: string
	/** The part's name, for the words once it reads a value. */
	part: string
	/** How the button names the part: "it" or its name. */
	who: string
	names: string[]
}) {
	const [given, setGiven] = useState<string[]>([])
	const [busy, setBusy] = useState('')
	const [error, setError] = useState('')
	const give = async (n: string) => {
		setBusy(n)
		setError('')
		try {
			await shareWith(ws, serviceId, [n])
			setGiven((g) => [...g, n])
		} catch (e) {
			setError(e instanceof Error ? e.message : 'Nothing was changed. Try again.')
		} finally {
			setBusy('')
		}
	}
	return (
		<div className="flex flex-wrap items-center gap-2">
			{names.map((n) =>
				given.includes(n) ? (
					<span key={n} className="text-note">
						{part} reads {n} from its next deploy.
					</span>
				) : (
					<Button key={n} size="sm" variant="outline" disabled={busy !== ''} onClick={() => void give(n)}>
						{busy === n && <Spinner data-icon="inline-start" />}
						Let {who} read {n}
					</Button>
				),
			)}
			<FormError>{error}</FormError>
		</div>
	)
}
