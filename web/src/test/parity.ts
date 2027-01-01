// The parity map: every route of the dashboard and the files that draw it. The
// drift test (src/test/drift.test.ts) fails when a route is missing here, when
// an entry names a route that no longer exists, or when a file it names is gone.
// Design: docs/superpowers/specs/2026-11-23-dashboard-v6-design.md, section 8.

/** One screen: its route as the router writes it, its name on screen, the files that draw it. */
export type Screen = { path: string; name: string; files: string[] }

export const PARITY: Screen[] = [
	{ path: '/', name: 'Sign-in landing', files: ['routes/auth/NoWorkspacePage.tsx'] },
	{ path: '/setup', name: 'Setup', files: ['routes/auth/SetupPage.tsx'] },
	{ path: '/signin', name: 'Sign in', files: ['routes/auth/SignInPage.tsx'] },
	{ path: '/signin/code', name: 'Two-step code', files: ['routes/auth/CodePage.tsx'] },
	{ path: '/connect-ai', name: 'An AI client wants to connect', files: ['routes/ai/ConnectAI.tsx'] },
	{ path: '/invite/$token', name: 'Invitation', files: ['routes/auth/InvitePage.tsx'] },
	{ path: '/forgot', name: 'Forgot your password', files: ['routes/auth/ForgotPage.tsx'] },
	{ path: '/reset/$token', name: 'Password reset', files: ['routes/auth/ResetPage.tsx'] },
	{ path: '/github', name: 'GitHub connected', files: ['routes/settings/GitHubLanding.tsx'] },
	{
		path: '/$ws',
		name: 'Home',
		files: ['routes/home/HomePage.tsx', 'routes/home/FirstRun.tsx', 'routes/home/attention.ts'],
	},
	{ path: '/$ws/new/app', name: 'Add an app', files: ['routes/apps/AddAppPage.tsx'] },
	{ path: '/$ws/new/server', name: 'Add a server', files: ['routes/servers/AddServerPage.tsx'] },
	{ path: '/$ws/apps', name: 'Apps', files: ['routes/apps/AppsPage.tsx'] },
	{
		path: '/$ws/apps/$id',
		name: 'One app',
		files: [
			'routes/apps/AppPage.tsx',
			'routes/apps/overview-how.tsx',
			'routes/apps/overview-blocks.tsx',
			'routes/apps/AppTop.tsx',
			'routes/apps/parts-map.tsx',
			'routes/apps/part-panel.tsx',
			'routes/apps/app-header.tsx',
			'routes/apps/part/database/Connect.tsx',
		],
	},
	{
		path: '/$ws/apps/$id/$section',
		name: "An app's section",
		files: [
			'routes/apps/AppSection.tsx',
			'routes/apps/AppAlerts.tsx',
			'routes/apps/AppTop.tsx',
			'routes/apps/AppDatabase.tsx',
			'routes/apps/AppDeployments.tsx',
			'routes/apps/AppEnvironments.tsx',
			'routes/apps/ProjectStandard.tsx',
			'routes/apps/env-switch.tsx',
			'routes/apps/AppSettings.tsx',
			'routes/apps/PartChoice.tsx',
			'routes/apps/AddEnvironment.tsx',
			'routes/apps/EnvironmentBranch.tsx',
			'routes/apps/part/StagedBar.tsx',
			'routes/apps/part/database/Settings.tsx',
		],
	},
	{
		path: '/$ws/deployments',
		name: 'Deployments',
		files: ['routes/deployments/DeploymentsPage.tsx'],
	},
	{
		path: '/$ws/deployments/$id',
		name: 'One deployment',
		files: [
			'routes/deployments/DeploymentPage.tsx',
			'routes/deployments/Steps.tsx',
			'routes/deployments/Banners.tsx',
			'routes/deployments/StepLog.tsx',
		],
	},
	{ path: '/$ws/servers', name: 'Servers', files: ['routes/servers/ServersPage.tsx'] },
	{ path: '/$ws/servers/$id', name: 'One server', files: ['routes/servers/ServerPage.tsx'] },
	{
		path: '/$ws/servers/$id/$section',
		name: "A server's section",
		files: [
			'routes/servers/ServerSection.tsx',
			'routes/servers/ServerSettings.tsx',
			'routes/servers/head.tsx',
			'routes/servers/OwnLogs.tsx',
		],
	},
	{ path: '/$ws/activity', name: 'Activity', files: ['routes/activity/ActivityPage.tsx'] },
	{
		path: '/$ws/settings',
		name: 'Settings',
		files: ['routes/settings/ws/WorkspaceSettings.tsx', 'routes/settings/engine.tsx'],
	},
	{
		path: '/$ws/settings/$section',
		name: 'A settings section',
		files: ['routes/settings/ws/WorkspaceSettings.tsx', 'routes/settings/engine.tsx'],
	},
	{
		path: '/$ws/control',
		name: 'The control server',
		files: ['routes/settings/ws/ControlPage.tsx'],
	},
	{
		path: '/$ws/control/$tab',
		name: "The control server's Logs and Settings",
		files: [
			'routes/settings/ws/ControlPage.tsx',
			'routes/settings/ws/ControlServerSettings.tsx',
			'routes/servers/OwnLogs.tsx',
		],
	},
	{
		path: '/$ws/backups',
		name: 'Backups',
		files: [
			'routes/backups/BackupsPage.tsx',
			'routes/backups/RestoreTestBox.tsx',
			'routes/backups/ServiceBackups.tsx',
			'routes/backups/Runs.tsx',
			'routes/apps/part/database/Snapshots.tsx',
		],
	},
	{
		path: '/$ws/backups/restores/$id',
		name: 'One restore',
		files: ['routes/backups/RestorePage.tsx'],
	},
	{ path: '/$ws/alerts', name: 'Alerts', files: ['routes/alerts/AlertsPage.tsx'] },
	{
		path: '/$ws/ai',
		name: 'AI: waiting for you',
		files: ['routes/ai/AIPage.tsx', 'routes/ai/request.tsx'],
	},
	{
		path: '/$ws/ai/$tab',
		name: 'AI: connect, what it may do, what it did',
		files: ['routes/ai/AIPage.tsx', 'routes/ai/Connect.tsx', 'routes/ai/access.tsx'],
	},
	{
		path: '/$ws/addresses',
		name: 'Addresses',
		files: ['routes/addresses/AddressesPage.tsx', 'routes/addresses/Checkins.tsx'],
	},
	{
		path: '/$ws/imports',
		name: 'Moving in from Dokploy',
		files: ['routes/imports/ImportsPage.tsx'],
	},
	{
		path: '/$ws/imports/$id',
		name: 'One move',
		files: [
			'routes/imports/ImportPage.tsx',
			'routes/imports/steps/Hosts.tsx',
			'routes/imports/steps/Report.tsx',
			'routes/imports/steps/Moving.tsx',
			'routes/imports/steps/Finish.tsx',
		],
	},
]
