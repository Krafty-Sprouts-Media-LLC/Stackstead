# Thin wrapper around the cross-platform task runner (tools/task).
.PHONY: test lint build web-check dev-db dev dev-agent release-agents
test lint build web-check dev-db dev dev-agent release-agents:
	go run ./tools/task $@
