// Dashboard entry point: data fetching (TanStack Query), routing (TanStack
// Router), the product name in the tab title, and the light/dark theme.
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { RouterProvider } from '@tanstack/react-router'
import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { ApiError } from './api/client'
import { PRODUCT_NAME } from './brand'
import { router } from './router'
import './styles.css'

document.title = PRODUCT_NAME

// Follow the system light/dark setting, live.
const dark = window.matchMedia('(prefers-color-scheme: dark)')
const applyTheme = () => document.documentElement.classList.toggle('dark', dark.matches)
applyTheme()
dark.addEventListener('change', applyTheme)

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

const root = document.getElementById('root')
if (!root) throw new Error('index.html has no #root element')
createRoot(root).render(
	<StrictMode>
		<QueryClientProvider client={queryClient}>
			<RouterProvider router={router} />
		</QueryClientProvider>
	</StrictMode>,
)
