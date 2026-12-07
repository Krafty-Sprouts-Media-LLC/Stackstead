// Shown for an address the dashboard does not have, as drawn
// (redesign/v7 views/more.js VIEWS.notfound; #1508 item 6).
import { Link } from '@tanstack/react-router'
import { Button } from '@/components/ui/button'

/** The not-found page. */
export function NotFoundPage() {
	return (
		<div className="pt-20 text-center text-ink-3">
			<h1 className="text-h2 font-semibold tracking-h2">Nothing lives at this address</h1>
			<p className="mt-2">It may have been removed, or the link was mistyped.</p>
			<p className="mt-4">
				<Button variant="outline" nativeButton={false} render={<Link to="/" />}>
					Back to Home
				</Button>
			</p>
		</div>
	)
}
