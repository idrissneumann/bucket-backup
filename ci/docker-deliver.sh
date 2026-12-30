#!/usr/bin/env bash

BASE_DIR="$(dirname "$0")"
REPO_PATH="${BASE_DIR}/.."
ARCH="${1}"
IMAGE="${2}"

[[ $ARCH ]] || ARCH="x86"

tag_and_push() {
  docker tag "comworkio/${2}:latest" "comworkio/${2}:${1}" && docker push "comworkio/${2}:${1}" || exit 1
}

cd "${REPO_PATH}" && git pull origin main || :
VERSION="$(cat VERSION)"
git config --global user.email "${GIT_EMAIL}"
git config --global user.name "${GIT_EMAIL}"
sha="$(git rev-parse --short HEAD)"
echo '{"version":"'"${VERSION}"'", "sha":"'"${sha}"'", "arch":"'"${ARCH}"'"}' > manifest.json

echo "${DOCKER_ACCESS_TOKEN}" | docker login --username "${DOCKER_USERNAME}" --password-stdin

# a red job: the GitOps bump rules must not deploy an image which isn't there
COMPOSE_DOCKER_CLI_BUILD=1 DOCKER_BUILDKIT=1 docker compose -f "docker-compose-build-${ARCH}.yml" build "${IMAGE}" || exit 1

tag_and_push "latest" "${IMAGE}"
tag_and_push "${VERSION}" "${IMAGE}"
tag_and_push "${VERSION}-${CI_COMMIT_SHORT_SHA}" "${IMAGE}"

git checkout manifest.json || :

exit 0
