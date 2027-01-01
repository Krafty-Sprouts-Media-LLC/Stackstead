package alerts

// The words of a resolved alert: what came back and how long it took. Each
// alert's opening words come from the rule that raised it.

import "time"

// Recovery returns the subject line and the three fields of the message that
// says an alert of kind about name resolved after lasted.
func Recovery(kind, name string, lasted time.Duration) (title, what, matters, todo string) {
	after := Lasted(lasted)
	switch kind {
	case KindBackupGroup:
		return "Backups working again: " + name,
			"The backups that failed on " + name + " work again, back after " + after + ".",
			"Their newest restore points are fresh, in every storage.",
			"Nothing to do."
	case KindBackupFailing, KindBackupLate:
		return "Backups working again: " + name,
			"The backups of " + name + " work again, back after " + after + ".",
			"Its newest restore point is fresh, in every storage.",
			"Nothing to do."
	case KindBackupKeyWaiting:
		return "Backup key given: " + name,
			name + " holds the backup key now, back after " + after + ".",
			"Its backups start within a minute.",
			"Nothing to do."
	case KindWALStopped:
		return "Changes sent again: " + name,
			"The changes of " + name + " reach its storage again, back after " + after + ".",
			"It can go back to any second from now on, as its window grows again.",
			"Nothing to do."
	case KindRestoreTestFailed, KindRestoreTestNone:
		return "Restore tests working again: " + name,
			"A restore test of " + name + " passed, back after " + after + ".",
			"Its newest backup opens and matches what was saved.",
			"Nothing to do."
	case KindRestoreTestSkipped:
		return "Restore test ran: " + name,
			"A restore test of " + name + " ran, back after " + after + ".",
			"The skip no longer stands.",
			"Nothing to do."
	case KindPlatformBackup:
		return "Backups working again: Stackstead itself",
			"The control server's own backup works again, back after " + after + ".",
			"Its newest restore point is fresh.",
			"Nothing to do."
	case KindStorageFull:
		return "Storage has room again: " + name,
			"The storage " + name + " has room again, back after " + after + ".",
			"New backups to it can be kept.",
			"Nothing to do."
	case KindDiskFilling, KindDiskFull:
		return "Disk has room again: " + name,
			"The disk of " + name + " has room again, back after " + after + ".",
			"Apps on it can write again.",
			"Nothing to do."
	case KindDeployFailed:
		return "Deploying works again: " + name,
			"A deploy of " + name + " succeeded, back after " + after + ".",
			"The version you meant to run is running.",
			"Nothing to do."
	case KindVisitorsStopped:
		return "Visitors are coming again: " + name,
			"Visitors are coming to " + name + " again, back after " + after + ".",
			"Its requests are back to at least half of what is usual at this hour.",
			"Nothing to do."
	case KindUnreachable:
		return "Visitors reach " + name + " again",
			"Visitors reach " + name + " on ports 80 and 443 again, back after " + after + ".",
			"Its apps' addresses open, and https certificates can be issued.",
			"Nothing to do."
	case KindOOMKill:
		return "Memory enough again: " + name,
			name + " has lost no process to the out-of-memory killer for 30 minutes, back after " + after + ".",
			"Its processes finish what they start.",
			"Nothing to do."
	case KindMemoryGrowing:
		return "Memory steady again: " + name,
			"The copy of " + name + " that kept growing has stopped growing, or was restarted, after " + after + ".",
			"It is no longer heading for its limit.",
			"Nothing to do."
	case KindDiskOutside:
		return "No longer writing outside its volumes: " + name,
			"What " + name + " wrote outside its volumes is gone or small again, after " + after + ".",
			"It no longer fills the server's disk.",
			"Nothing to do."
	case KindServerOOM:
		return "Memory enough again: " + name,
			name + " has not run out of memory for 30 minutes, back after " + after + ".",
			"Its apps have the memory they need again.",
			"Nothing to do."
	case KindDeployWaiting:
		return "No longer waiting: " + name,
			"The deploy of " + name + " that waited for your choice went on or ended, after " + after + ".",
			"Once that deploy has ended, deploys of " + name + " and the automatic update run again.",
			"Nothing to do."
	case KindAIRequest:
		return "Decided: " + name,
			"The request “" + name + "” no longer waits, after " + after + ".",
			"It was approved or declined, taken back, or it waited too long.",
			"Nothing to do."
	case KindServerMemoryShort:
		return "Memory enough again: " + name,
			name + "'s memory is back at or under 85% in use, after " + after + ".",
			"Its apps have room to grow again.",
			"Nothing to do."
	case KindDockerDown:
		return "Docker answers again: " + name,
			name + "'s Docker answers again, back after " + after + ".",
			"Its apps start again as Stackstead puts back what should run.",
			"Nothing to do."
	case KindSitesDown:
		return "Sites answer again: " + name,
			"The sites on " + name + " answer again, back after " + after + ".",
			"Visitors can use its apps again; each site's own alert closes as it answers.",
			"Nothing to do."
	case KindLimit:
		return "Back under your limit: " + name,
			name + " is back under your limit, after " + after + ".",
			"It stayed under for at least 5 minutes.",
			"Nothing to do."
	case KindDatabaseSignIn:
		return "Signs in to its database again: " + name,
			name + " signs in to its database again, back after " + after + ".",
			"It can read and write its data.",
			"Nothing to do."
	case KindAssistantCap:
		return "Assistant working again",
			"The assistant can answer questions again, back after " + after + ".",
			"The cap was raised, or a new month began, so there is room to spend again.",
			"Nothing to do."
	case KindMailStopped:
		return "Mail filled again: " + name,
			name + " gets the workspace's mail again at its last deploy, back after " + after + ".",
			"Mail it sends goes through the workspace's mail service.",
			"Nothing to do."
	case KindMoveChoose:
		return "Copy kept: " + name,
			"The copy of " + name + " on the new server was kept, after " + after + ".",
			name + " runs again from it; the copy on the old server is kept until you remove it.",
			"Nothing to do."
	case KindCertExpiring:
		return "Certificate renewed: " + name,
			"The certificate of " + name + " was renewed, back after " + after + ".",
			"Visitors keep a secure connection.",
			"Nothing to do."
	}
	return "Back: " + name,
		name + " is back after " + after + ".",
		"It works as it should again.",
		"Nothing to do. Its charts and logs show what happened."
}
