#!/usr/bin/env bash
# Ship the committed code to the server and (re)start the collector. Run
# LOCALLY from the repo (Git Bash on Windows works):
#
#   deploy/server/deploy.sh <user>@<server-ip>
#
# Ships `git archive HEAD` (committed files only: no .env, no data/private),
# builds the images on the server and starts only the collection services.
# Volumes persist across deploys (project name "skillradar").
set -euo pipefail

host=${1:?usage: deploy.sh user@host}
key=${SSH_KEY:-$HOME/.ssh/skillradar_server}
profile=${SERVER_PROFILE:-azure-small}   # compose.<profile>.yml: azure-small | oracle
[ -f "$(git rev-parse --show-toplevel)/deploy/server/compose.$profile.yml" ] || { echo "unknown SERVER_PROFILE $profile" >&2; exit 1; }
ssh_cmd=(ssh -i "$key" -o StrictHostKeyChecking=accept-new "$host")

cd "$(git rev-parse --show-toplevel)"
if ! git diff --quiet HEAD --; then
    echo "warning: uncommitted changes are NOT deployed (only HEAD is shipped)" >&2
fi
rev=$(git rev-parse --short HEAD)

echo "shipping $rev ..."
git archive --format=tar HEAD | "${ssh_cmd[@]}" '
    set -e
    rm -rf ~/skillradar.new && mkdir -p ~/skillradar.new
    tar -x -C ~/skillradar.new
    rm -rf ~/skillradar.old
    if [ -d ~/skillradar ]; then mv ~/skillradar ~/skillradar.old; fi
    mv ~/skillradar.new ~/skillradar'

echo "building and starting ..."
"${ssh_cmd[@]}" "cd ~/skillradar && echo $rev > DEPLOYED_REV && \
    docker compose -f deploy/compose/docker-compose.yml -f deploy/server/compose.$profile.yml \
        --env-file ~/skillradar.env --profile apps \
        up -d --build --remove-orphans ${SERVICES:-postgres redis redpanda ingestion skill-extractor trends-builder}"
"${ssh_cmd[@]}" 'docker ps --format "{{.Names}}\t{{.Status}}" | sort'
