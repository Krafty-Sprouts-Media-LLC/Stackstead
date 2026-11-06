# Thin wrapper around the cross-platform task runner (tools/task).
.PHONY: test lint build web-check dev-db dev dev-agent release-agents release docs deploy
test lint build web-check dev-db dev dev-agent release-agents release docs deploy:
	go run ./tools/task $@
