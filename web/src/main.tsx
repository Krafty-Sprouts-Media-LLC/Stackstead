// Dashboard entry point: data fetching (TanStack Query), routing (TanStack
// Router), light or dark (follows the system until you pick one),
// display preferences, tooltips and toasts.
import { QueryClientProvider } from '@tanstack/react-query'
import { RouterProvider } from '@tanstack/react-router'
import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { TipLayer } from '@/components/tip'
import { Toaster } from '@/components/ui/sonner'
import { TooltipProvider } from '@/components/ui/tooltip'
import { PRODUCT_NAME } from './brand'
import { PrefsProvider } from './lib/prefs'
import { applyTheme, savedTheme, ThemeProvider } from './lib/theme'
import { makeQueryClient, onSignedOutPage } from './query-client'
import { makeRouter } from './router'
import './styles.css'

document.title = PRODUCT_NAME
applyTheme(savedTheme())

// A session that ends while the dashboard is open (expired, signed out
// elsewhere, password changed) goes to sign in and comes back here after.
const queryClient = makeQueryClient((codeOwed) => {
	const loc = router.state.location
	if (onSignedOutPage(loc.pathname)) return
	queryClient.clear()
	router.navigate({ to: codeOwed ? '/signin/code' : '/signin', search: { redirect: loc.href } })
})

const router = makeRouter(queryClient)

const root = document.getElementById('root')
if (!root) throw new Error('index.html has no #root element')
createRoot(root).render(
	<StrictMode>
		<ThemeProvider>
			<PrefsProvider>
				<QueryClientProvider client={queryClient}>
					<TooltipProvider>
						<RouterProvider router={router} />
						<Toaster />
						<TipLayer />
					</TooltipProvider>
				</QueryClientProvider>
			</PrefsProvider>
		</ThemeProvider>
	</StrictMode>,
)
