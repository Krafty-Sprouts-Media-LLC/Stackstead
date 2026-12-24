package agent

import "time"

// WALGS3 is walgS3.
var WALGS3 = walgS3

// HTTPGet is httpGet.
var HTTPGet = httpGet

// ParsePGArchive reads what PostgreSQL says about copying its changes.
var ParsePGArchive = parsePGArchive

// ResticJob is resticJob, for the tests.
var ResticJob = resticJob

// SetArchiveWatch sets how often a running base backup looks at the
// database's copying, and how many failing looks stop it.
func SetArchiveWatch(every time.Duration, strikes, failingStrikes int) (restore func()) {
	oe, os, of := archiveWatchEvery.Load(), archiveWatchStrikes.Load(), archiveWatchFailingStrikes.Load()
	archiveWatchEvery.Store(int64(every))
	archiveWatchStrikes.Store(int64(strikes))
	archiveWatchFailingStrikes.Store(int64(failingStrikes))
	return func() {
		archiveWatchEvery.Store(oe)
		archiveWatchStrikes.Store(os)
		archiveWatchFailingStrikes.Store(of)
	}
}

// SetCABundles sets where the server's certificate authorities are looked for.
func SetCABundles(files ...string) (restore func()) {
	old := caBundles
	caBundles = files
	return func() { caBundles = old }
}
