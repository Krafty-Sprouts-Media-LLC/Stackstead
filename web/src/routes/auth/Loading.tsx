// What a signed-out screen shows while its first request is in flight.
import { Spinner } from '@/components/ui/spinner'

/** A centred spinner with a label for screen readers. */
export function Loading() {
	return (
		<div className="grid min-h-dvh place-items-center bg-muted/40" role="status">
			<Spinner className="size-5 text-muted-foreground" />
			<span className="sr-only">Loading</span>
		</div>
	)
}
