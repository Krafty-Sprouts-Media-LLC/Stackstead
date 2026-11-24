// Shown for an address the dashboard does not have.
import { Link } from '@tanstack/react-router'
import { Empty } from '@/components/empty'
import { Button } from '@/components/ui/button'

/** The not-found page. */
export function NotFoundPage() {
	return (
		<div className="mx-auto max-w-270 py-3">
			<h1 className="text-title font-semibold tracking-tight">Page not found</h1>
			<div className="mt-7">
				<Empty
					title="This page does not exist"
					text="The address may be mistyped, or the page was moved."
					action={
						<Button variant="outline" size="sm" nativeButton={false} render={<Link to="/" />}>
							Go to Home
						</Button>
					}
				/>
			</div>
		</div>
	)
}
