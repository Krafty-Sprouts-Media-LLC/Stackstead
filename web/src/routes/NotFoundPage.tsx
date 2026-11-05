// Shown for an address the dashboard does not have.
import { Link } from '@tanstack/react-router'
import { EmptyState, PageHeader } from '@/components/kit'
import { Button } from '@/components/ui/button'

/** The not-found page. */
export function NotFoundPage() {
	return (
		<>
			<PageHeader title="Page not found" />
			<EmptyState
				icon="ph-warning-circle"
				title="This page does not exist"
				text="The address may be mistyped, or the page was moved."
				action={
					<Button variant="outline" size="sm" nativeButton={false} render={<Link to="/" />}>
						Go to Home
					</Button>
				}
			/>
		</>
	)
}
