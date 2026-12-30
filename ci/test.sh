#!/usr/bin/env bash

cd "$(dirname "$0")/.." || exit 1

compose="docker compose -p bucket-backup-tests -f docker-compose-local.yml"
trap '${compose} down -v --remove-orphans' EXIT

${compose} build bucket-backup-tests && ${compose} run --rm bucket-backup-tests
