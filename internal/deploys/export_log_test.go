package deploys

// LogLine says one line through a deploy's own log, as a running deploy does, for a test (#1792).
func LogLine(e *Engine, d Deployment, line string) {
	r := &deployRun{e: e, d: d}
	r.log("%s", line)
}
