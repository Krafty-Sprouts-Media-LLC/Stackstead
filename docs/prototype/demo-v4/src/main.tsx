// Demo v4 entry: state, tooltips and toasts around the shell and current page.
import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { Toaster } from '@/components/ui/sonner'
import { TooltipProvider } from '@/components/ui/tooltip'
import { authPage, CurrentPage } from './routes'
import { Shell } from './shell/shell'
import { AppProvider, useApp } from './state'
import './index.css'

/** A signed-out screen on its own, or the dashboard inside the shell. */
function Screen() {
	const { route } = useApp()
	const Auth = authPage(route.parts)
	if (Auth) return <Auth />
	return (
		<Shell>
			<CurrentPage />
		</Shell>
	)
}

const root = document.getElementById('root')
if (!root) throw new Error('index.html has no #root')
createRoot(root).render(
	<StrictMode>
		<AppProvider>
			<TooltipProvider>
				<Screen />
				<Toaster />
			</TooltipProvider>
		</AppProvider>
	</StrictMode>,
)
