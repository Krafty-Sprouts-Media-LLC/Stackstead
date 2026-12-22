# Thin wrapper around the cross-platform task runner (tools/task).
#
# Plain `make` only lists the tasks. GitHub's CodeQL scan runs plain `make` before it reads the Go
# code, so a first target that runs the tests makes every scan about 25 minutes longer.
.PHONY: help test test-docker lint build web-check dev-db dev dev-agent release-agents release docs deploy
help:
	@echo "make <task>: test test-docker lint build web-check dev-db dev dev-agent release-agents release docs deploy"
test test-docker lint build web-check dev-db dev dev-agent release-agents release docs deploy:
	go run ./tools/task $@
