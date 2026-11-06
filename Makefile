# Thin wrapper around the cross-platform task runner (tools/task).
.PHONY: test lint build web-check dev-db dev dev-agent release-agents release docs
test lint build web-check dev-db dev dev-agent release-agents release docs:
	go run ./tools/task $@
