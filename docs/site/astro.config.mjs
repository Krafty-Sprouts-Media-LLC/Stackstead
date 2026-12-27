// The Stackstead documentation site. Starlight builds static HTML; the links
// validator fails the build on any broken internal link.
import { satteri } from '@astrojs/markdown-satteri'
import starlight from '@astrojs/starlight'
import { defineConfig } from 'astro/config'
import starlightLinksValidator from 'starlight-links-validator'
import { guideLinks } from './src/guide-links.mjs'

// Where GitHub Pages serves the guides (.github/workflows/guides.yml).
const site = 'https://krafty-sprouts-media-llc.github.io'
const base = '/Stackstead'

export default defineConfig({
	site,
	base,
	markdown: { processor: satteri({ mdastPlugins: [guideLinks(base)] }) },
	integrations: [
		starlight({
			title: 'Stackstead',
			description:
				'Run apps and databases on your own servers, with backups, monitoring and plain-language explanations.',
			social: [{ icon: 'github', label: 'GitHub', href: 'https://github.com/Krafty-Sprouts-Media-LLC/Stackstead' }],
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
