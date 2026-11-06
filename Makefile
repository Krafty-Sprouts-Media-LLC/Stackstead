# Thin wrapper around the cross-platform task runner (tools/task).
.PHONY: test test-docker lint build web-check dev-db dev dev-agent release-agents release docs deploy
test test-docker lint build web-check dev-db dev dev-agent release-agents release docs deploy:
	go run ./tools/task $@
