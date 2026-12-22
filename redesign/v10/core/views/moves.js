// Local migration fixtures for the V10 move list and report.
function movesData() {
	if (S.moves) return S.moves
	S.moves = [
		{
			id: 'happy', name: 'Happy', project: 'happy', from: 'dokploy.kraftysprouts.com', to: 'apps-02', step: 3, at: Date.now() - 3 * HOUR, by: S.me.name,
			fingerprint: 'SHA256:q3Vx…T8wE',
			report: [
				['moves', 'happy-web', 'Built from GitHub, iamkingsleyf/Happy, as Dokploy did'],
				['moves', 'happy-uploads', 'A volume, 2.4 GB, copied as it is'],
				['change', 'happy-worker', 'Dokploy built it with Nixpacks; it keeps Dokploy’s last build until its next push'],
				['change', 'happy-db', 'MariaDB 11 in a Compose stack becomes a part Stackstead runs, with the same names and password'],
				['you', 'nginx in front', 'Set a 40 MB upload limit; Stackstead’s proxy does it now, per address'],
				['behind', 'old-uploads', 'A volume nothing has used since August, 1.1 GB: left behind'],
				['behind', 'happy-cron', 'Stackstead handles the php artisan schedule:run job'],
			],
			copied: [['happy-db', '412 MB', '18 tables, 96,204 rows'], ['happy-uploads', '2.4 GB', '8,812 files']],
			services: [
				{ name: 'happy-web', domain: 'happy.ng', temp: 'happy-web.apps-02.kraftysprouts.app', state: 'switched', at: Date.now() - 40 * MIN },
				{ name: 'happy-api', data:true, domain: 'api.happy.ng', temp: 'happy-api.apps-02.kraftysprouts.app', state: 'ready' },
			],
		},
		{ id: 'biobele', name: 'biobele', project: 'biobele', from: 'dokploy.kraftysprouts.com', to: 'apps-02', step: 5, at: Date.now() - 8 * DAY, by: S.me.name },
	]
	return S.moves
}

