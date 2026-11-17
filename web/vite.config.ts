// Vite builds the dashboard into web/dist, which the control server embeds.
// In development, /api and the install routes go to a local `brain serve`.
import { fileURLToPath, URL } from 'node:url'
import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import { defineConfig } from 'vitest/config'

// 127.0.0.1, not localhost: the dev command has the control server listen on
// the loopback address only, and localhost may resolve to ::1 first.
const brain = 'http://127.0.0.1:8080'

export default defineConfig({
	plugins: [react(), tailwindcss()],
	resolve: { alias: { '@': fileURLToPath(new URL('./src', import.meta.url)) } },
	server: {
		proxy: {
			'/api': brain,
			'/install.sh': brain,
			'/ca.pem': brain,
			'/downloads': brain,
		},
	},
	build: {
		outDir: 'dist',
		// Keep web/dist/.keep so the Go embed always has a directory to embed.
		emptyOutDir: false,
	},
	test: {
		environment: 'jsdom',
		setupFiles: ['./src/test/setup.ts'],
		css: false,
	},
})
