// The dashboard's query cache. Every query and mutation error passes through
// one place, so a session that ended (signed out elsewhere, a password link
// used, two-step sign-in reset, or simply expired) sends the person to sign
// in instead of leaving them on a page where everything says "Please sign in".
import { MutationCache, QueryCache, QueryClient } from '@tanstack/react-query'
import { ApiError } from './api/client'
import { isSignedOut, owesCode } from './auth/session'

/**
 * Builds the cache. onSignedOut runs whenever the API answers "not signed in";
 * codeOwed is true when the password step passed and only the two-step code
 * is missing, so the person goes to the code step rather than the password (#33).
 */
export function makeQueryClient(onSignedOut: (codeOwed: boolean) => void, opts: { retry?: boolean } = {}) {
	const handle = (err: unknown) => {
		if (isSignedOut(err)) onSignedOut(owesCode(err))
	}
	return new QueryClient({
		queryCache: new QueryCache({ onError: handle }),
		mutationCache: new MutationCache({ onError: handle }),
		defaultOptions: {
			queries: {
				// Retry network trouble, never a definite answer such as "not signed in".
				retry:
					opts.retry === false
						? false
						: (count, err) =>
								count < 2 && (!(err instanceof ApiError) || err.status === 0 || err.status >= 500),
				refetchOnWindowFocus: true,
			},
		},
	})
}

/** Addresses where "not signed in" is expected and handled by the page itself. */
const SIGNED_OUT = ['/setup', '/signin', '/invite', '/reset']

/** True for the signed-out screens (setup, sign in and its code, invites, password links). */
export function onSignedOutPage(pathname: string): boolean {
	return SIGNED_OUT.some((p) => pathname === p || pathname.startsWith(`${p}/`))
}
