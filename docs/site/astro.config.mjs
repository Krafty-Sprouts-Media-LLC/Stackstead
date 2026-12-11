// The Stackstead documentation site. Starlight builds static HTML; the links
// validator fails the build on any broken internal link.
import starlight from '@astrojs/starlight'
import { defineConfig } from 'astro/config'
import starlightLinksValidator from 'starlight-links-validator'

export default defineConfig({
	integrations: [
		starlight({
			title: 'Stackstead',
			description:
				'Run apps and databases on your own servers, with backups, monitoring and plain-language explanations.',
			customCss: ['./src/styles/brand.css'],
			plugins: [starlightLinksValidator()],
			sidebar: [
				{ label: 'Start here', items: ['', 'install-control-server', 'add-a-server', 'people-and-roles', 'connect-an-ai', 'the-assistant'] },
				{ label: 'Run apps', items: ['make-your-app-ready', 'add-an-app', 'run-an-app', 'build-from-git', 'an-app-your-ci-builds', 'build-on-github', 'deploy-from-ci', 'databases', 'domains', 'terminals', 'compose', 'move-an-app', 'move-from-dokploy'] },
				{ label: 'Keep it running', items: ['alerts-and-uptime', 'notifications', 'mail', 'server-disk', 'own-logs'] },
				{ label: 'Keep data safe', items: ['backups', 'rebuild-control-server', 'prove-it'] },
				{ label: 'Help', items: ['troubleshooting'] },
			],
		}),
	],
})
