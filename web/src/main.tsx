// Dashboard entry point: data fetching (TanStack Query), routing (TanStack
// Router), light or dark (follows the system until you pick one),
// display preferences, tooltips and toasts.
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { RouterProvider } from '@tanstack/react-router'
import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { Toaster } from '@/components/ui/sonner'
import { TooltipProvider } from '@/components/ui/tooltip'
import { ApiError } from './api/client'
import { PRODUCT_NAME } from './brand'
import { PrefsProvider } from './lib/prefs'
import { applyTheme, savedTheme, ThemeProvider } from './lib/theme'
import { makeRouter } from './router'
import './styles.css'

document.title = PRODUCT_NAME
applyTheme(savedTheme())

const queryClient = new QueryClient({
	defaultOptions: {
		queries: {
			// Retry network trouble, never a definite answer such as "not signed in".
			retry: (count, err) =>
				count < 2 && (!(err instanceof ApiError) || err.status === 0 || err.status >= 500),
			refetchOnWindowFocus: true,
		},
	},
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
					</TooltipProvider>
				</QueryClientProvider>
			</PrefsProvider>
		</ThemeProvider>
	</StrictMode>,
)
