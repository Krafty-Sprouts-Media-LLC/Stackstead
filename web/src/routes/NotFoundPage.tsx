// Shown for an address the dashboard does not have.
import { Link } from '@tanstack/react-router'
import { Empty } from '../ui/Empty'

/** The not-found page. */
export function NotFoundPage() {
	return (
		<Empty
			title="This page does not exist"
			text="The address may be mistyped, or the page was moved."
			action={
				<Link to="/" className="mt-2 text-[13px] font-medium underline underline-offset-2">
					Go to the start page
				</Link>
			}
		/>
	)
}
