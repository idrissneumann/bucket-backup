#!/usr/bin/env bash

cd "$(dirname "$0")/.." || exit 1

compose="docker compose -p bucket-backup-linter -f docker-compose-local.yml"

${compose} build bucket-backup-linter && ${compose} run --rm --no-deps bucket-backup-linter
