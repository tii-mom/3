#!/usr/bin/env bash

set -Eeuo pipefail

DEPLOY_DIR=${DEPLOY_DIR:-/opt/sub2api-deploy}
COMPOSE_FILE=${COMPOSE_FILE:-$DEPLOY_DIR/docker-compose.local.yml}
IMAGE_REPOSITORY=${IMAGE_REPOSITORY:-ghcr.io/tii-mom/3}
IMAGE_REF=${1:-}
# The old in-place path is unsafe across the A9 invoice migration.
# Only a current, independently verified compatible digest can be restored.
COMPATIBLE_REF=${2:-}
if [[ $# != 2 || ! "$IMAGE_REF" =~ ^sha256:[0-9a-f]{64}$ ||
      ! "$COMPATIBLE_REF" =~ ^sha256:[0-9a-f]{64}$ || "$IMAGE_REF" == "$COMPATIBLE_REF" ]]; then
  printf 'Two distinct approved image digests are required.\n' >&2
  exit 2
fi
TARGET_IMAGE="$IMAGE_REPOSITORY@$IMAGE_REF"
COMPATIBLE_IMAGE="$IMAGE_REPOSITORY@$COMPATIBLE_REF"
HEALTH_TIMEOUT=${HEALTH_TIMEOUT:-120}

cd "$DEPLOY_DIR"

validate_env_permissions() {
  if [[ ! -f .env || -L .env ]]; then
    printf 'Refusing deployment: %s/.env must be a regular, non-symlink file.\n' "$DEPLOY_DIR" >&2
    exit 1
  fi

  local mode owner current_uid
  mode=$(stat -c '%a' .env)
  owner=$(stat -c '%u' .env)
  current_uid=$(id -u)
  if (( (8#$mode & 8#077) != 0 )); then
    printf 'Refusing deployment: .env permissions are %s; require 600 or stricter.\n' "$mode" >&2
    exit 1
  fi
  if [[ "$current_uid" != "0" && "$owner" != "$current_uid" ]]; then
    printf 'Refusing deployment: .env must be owned by the deployment user.\n' >&2
    exit 1
  fi
}

validate_env_permissions

persist_image() {
  local image=$1
  if grep -q '^SUB2API_IMAGE=' .env; then
    sed -i "s|^SUB2API_IMAGE=.*|SUB2API_IMAGE=$image|" .env
  else
    printf '\nSUB2API_IMAGE=%s\n' "$image" >> .env
  fi
}

require_compatible_current() {
  local current
  current=$(docker inspect sub2api --format '{{.Config.Image}}')
  if [[ "$current" != "$COMPATIBLE_IMAGE" ]]; then
    printf 'Current image has no matching compatibility approval. Deployment blocked.\n' >&2
    exit 1
  fi
}

require_compatible_current
export SUB2API_IMAGE="$TARGET_IMAGE"
docker pull "$TARGET_IMAGE"
require_compatible_current

start_healthy() {
  local deadline status current
  docker compose -f "$COMPOSE_FILE" up -d --no-deps --force-recreate sub2api || return 1
  deadline=$((SECONDS + HEALTH_TIMEOUT))
  while (( SECONDS < deadline )); do
    current=$(docker inspect sub2api --format '{{.Config.Image}}') || return 1
    [[ "$current" == "$SUB2API_IMAGE" ]] || return 1
    status=$(docker inspect sub2api --format '{{if .State.Health}}{{.State.Health.Status}}{{else}}{{.State.Status}}{{end}}') || return 1
    case "$status" in
      healthy) return 0 ;;
      unhealthy|exited|dead) return 1 ;;
    esac
    sleep 3
  done
  return 1
}

if start_healthy; then
  persist_image "$TARGET_IMAGE"
  printf 'Deployed %s successfully.\n' "$TARGET_IMAGE"
  exit 0
fi
printf 'Deployment failed. Checking current image before recovery.\n' >&2
current=$(docker inspect sub2api --format '{{.Config.Image}}')
if [[ "$current" != "$TARGET_IMAGE" ]]; then
  printf 'Unexpected image. Stop for operator review.\n' >&2
  exit 1
fi
export SUB2API_IMAGE="$COMPATIBLE_IMAGE"
if start_healthy; then
  persist_image "$COMPATIBLE_IMAGE"
  printf 'Recovered verified compatible image. Deployment still failed.\n' >&2
else
  printf 'Recovery failed. Operator intervention required.\n' >&2
fi
exit 1
