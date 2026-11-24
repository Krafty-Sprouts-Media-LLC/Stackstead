// The parity map: every route of the dashboard and the files that draw it. The
// drift test (src/test/drift.test.ts) fails when a route is missing here, when
// an entry names a route that no longer exists, or when a file it names is gone.
// Design: docs/superpowers/specs/2026-11-23-dashboard-v6-design.md, section 8.

/** One screen: its route as the router writes it, its name on screen, the files that draw it. */
export type Screen = { path: string; name: string; files: string[] }

export const PARITY: Screen[] = [
	{ path: '/', name: 'Sign-in landing', files: ['screens/auth/NoWorkspacePage.tsx'] },
	{ path: '/setup', name: 'Setup', files: ['screens/auth/SetupPage.tsx'] },
	{ path: '/signin', name: 'Sign in', files: ['screens/auth/SignInPage.tsx'] },
	{ path: '/signin/code', name: 'Two-step code', files: ['screens/auth/CodePage.tsx'] },
	{ path: '/invite/$token', name: 'Invitation', files: ['screens/auth/InvitePage.tsx'] },
	{ path: '/reset/$token', name: 'Password reset', files: ['screens/auth/ResetPage.tsx'] },
	{ path: '/github', name: 'GitHub connected', files: ['screens/settings/GitHubLanding.tsx'] },
	{
		path: '/$ws',
		name: 'Home',
		files: ['screens/home/HomePage.tsx', 'screens/home/FirstRun.tsx', 'screens/home/attention.ts'],
	},
	{ path: '/$ws/new/app', name: 'Add an app', files: ['screens/apps/AddAppPage.tsx'] },
	{ path: '/$ws/new/server', name: 'Add a server', files: ['screens/servers/AddServerPage.tsx'] },
	{ path: '/$ws/apps', name: 'Apps', files: ['screens/apps/AppsPage.tsx'] },
	{
		path: '/$ws/apps/$id',
		name: 'One app',
		files: [
			'screens/apps/AppPage.tsx',
			'screens/apps/AppTop.tsx',
			'screens/app/parts-map.tsx',
			'screens/app/part-panel.tsx',
			'screens/app/app-header.tsx',
		],
	},
	{
		path: '/$ws/apps/$id/$section',
		name: "An app's section",
		files: [
			'screens/apps/AppSection.tsx',
			'screens/apps/AppTop.tsx',
			'screens/apps/AppDeployments.tsx',
			'screens/apps/AppEnvironments.tsx',
			'screens/apps/ProjectStandard.tsx',
			'screens/app/env-switch.tsx',
			'screens/apps/AppSettings.tsx',
			'screens/apps/PartChoice.tsx',
			'screens/apps/AddEnvironment.tsx',
			'screens/apps/SharedVariables.tsx',
			'screens/apps/EnvironmentBranch.tsx',
			'screens/part/StagedBar.tsx',
		],
	},
	{ path: '/$ws/databases', name: 'Databases', files: ['screens/databases/DatabasesPage.tsx'] },
	{
		path: '/$ws/databases/$id',
		name: 'A database part',
		files: ['screens/databases/DatabasePage.tsx'],
	},
	{
		path: '/$ws/databases/$id/$section',
		name: "A database part's section",
		files: ['screens/databases/DatabasePage.tsx'],
	},
	{
		path: '/$ws/deployments',
		name: 'Deployments',
		files: ['screens/deployments/DeploymentsPage.tsx'],
	},
	{
		path: '/$ws/deployments/$id',
		name: 'One deployment',
		files: [
			'screens/deployments/DeploymentPage.tsx',
			'screens/deployments/Timeline.tsx',
			'screens/deployments/StepLog.tsx',
		],
	},
	{ path: '/$ws/servers', name: 'Servers', files: ['screens/servers/ServersPage.tsx'] },
	{ path: '/$ws/servers/$id', name: 'One server', files: ['screens/servers/ServerPage.tsx'] },
	{
		path: '/$ws/servers/$id/$section',
		name: "A server's section",
		files: [
			'screens/servers/ServerSection.tsx',
			'screens/servers/ServerSettings.tsx',
			'screens/servers/head.tsx',
		],
	},
	{ path: '/$ws/activity', name: 'Activity', files: ['screens/activity/ActivityPage.tsx'] },
	{
		path: '/$ws/settings',
		name: 'Settings',
		files: ['screens/settings/ws/WorkspaceSettings.tsx', 'screens/settings/engine.tsx'],
	},
	{
		path: '/$ws/settings/$section',
		name: 'A settings section',
		files: ['screens/settings/ws/WorkspaceSettings.tsx', 'screens/settings/engine.tsx'],
	},
	{
		path: '/$ws/control',
		name: 'The control server',
		files: ['screens/settings/ws/ControlPage.tsx'],
	},
	{
		path: '/$ws/control/$tab',
		name: "The control server's Terminal and Settings",
		files: ['screens/settings/ws/ControlPage.tsx', 'screens/settings/ws/ControlServerSettings.tsx'],
	},
	{
		path: '/$ws/backups',
		name: 'Backups',
		files: [
			'screens/backups/BackupsPage.tsx',
			'screens/backups/ServiceBackups.tsx',
			'screens/backups/Runs.tsx',
		],
	},
	{
		path: '/$ws/backups/restores/$id',
		name: 'One restore',
		files: ['screens/backups/RestorePage.tsx'],
	},
	{ path: '/$ws/alerts', name: 'Alerts', files: ['screens/alerts/AlertsPage.tsx'] },
	{
		path: '/$ws/addresses',
		name: 'Addresses',
		files: ['screens/addresses/AddressesPage.tsx', 'screens/addresses/Checkins.tsx'],
	},
	{
		path: '/$ws/imports',
		name: 'Moving in from Dokploy',
		files: ['screens/imports/ImportsPage.tsx'],
	},
	{
		path: '/$ws/imports/$id',
		name: 'One move',
		files: [
			'screens/imports/ImportPage.tsx',
			'screens/imports/steps/Hosts.tsx',
			'screens/imports/steps/Report.tsx',
			'screens/imports/steps/Moving.tsx',
			'screens/imports/steps/Finish.tsx',
		],
	},
]
