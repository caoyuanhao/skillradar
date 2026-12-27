#!/usr/bin/env bash
# One-time move of the local database to the server, so collection continues
# where it stopped. Run LOCALLY after bootstrap.sh and a first deploy.sh:
#
#   deploy/server/migrate-db.sh <user>@<server-ip>
#
# Order keeps exactly one collector running at a time:
#   1. stop local ingestion / skill-extractor / trends-builder
#   2. dump the local database
#   3. on the server: stop the collectors, restore, start everything
# Local collectors stay stopped afterwards; the server is the collector now.
set -euo pipefail

host=${1:?usage: migrate-db.sh user@host}
key=${SSH_KEY:-$HOME/.ssh/skillradar_server}
profile=${SERVER_PROFILE:-azure-small}   # compose.<profile>.yml: azure-small | oracle
[ -f "$(git rev-parse --show-toplevel)/deploy/server/compose.$profile.yml" ] || { echo "unknown SERVER_PROFILE $profile" >&2; exit 1; }
ssh_cmd=(ssh -i "$key" -o StrictHostKeyChecking=accept-new "$host")
local_compose=(docker compose --env-file .env -f deploy/compose/docker-compose.yml --profile apps)
remote_compose="docker compose -f deploy/compose/docker-compose.yml -f deploy/server/compose.$profile.yml --env-file ~/skillradar.env --profile apps"

cd "$(git rev-parse --show-toplevel)"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

echo "1/4 stopping local collectors ..."
"${local_compose[@]}" stop ingestion skill-extractor trends-builder

echo "2/4 dumping local database ..."
docker exec skillradar-postgres-1 pg_dump -U skillradar -d skillradar -Fc -Z6 -f /tmp/migrate.dump
docker cp skillradar-postgres-1:/tmp/migrate.dump "$tmp/migrate.dump"
docker exec skillradar-postgres-1 rm -f /tmp/migrate.dump
ls -lh "$tmp/migrate.dump"

echo "3/4 uploading ..."
scp -i "$key" "$tmp/migrate.dump" "$host:~/migrate.dump"

echo "4/4 restoring on the server ..."
"${ssh_cmd[@]}" "set -e; cd ~/skillradar
    $remote_compose stop ingestion skill-extractor trends-builder
    docker cp ~/migrate.dump skillradar-postgres-1:/tmp/migrate.dump
    docker exec skillradar-postgres-1 pg_restore -U skillradar -d skillradar --clean --if-exists --no-owner --exit-on-error /tmp/migrate.dump
    docker exec skillradar-postgres-1 rm -f /tmp/migrate.dump
    rm -f ~/migrate.dump
    $remote_compose up -d postgres redis redpanda ingestion skill-extractor trends-builder
    docker exec skillradar-postgres-1 psql -U skillradar -d skillradar -tAc \"select count(*) from ingestion.jobs\""

echo "done: the server is now the collector. Local collectors stay stopped;"
echo "start them again only if you stop the server's."
