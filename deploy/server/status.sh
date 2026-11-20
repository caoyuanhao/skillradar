#!/usr/bin/env bash
# Collector health at a glance. Run LOCALLY:  deploy/server/status.sh <user>@<server-ip>
set -euo pipefail
host=${1:?usage: status.sh user@host}
key=${SSH_KEY:-$HOME/.ssh/skillradar_server}
ssh -i "$key" -o StrictHostKeyChecking=accept-new "$host" '
    echo "deployed: $(cat ~/skillradar/DEPLOYED_REV 2>/dev/null || echo ?)   disk: $(df -h / | awk "NR==2{print \$3\"/\"\$2}")"
    docker ps --format "{{.Names}}\t{{.Status}}" | sort
    docker exec skillradar-postgres-1 psql -U skillradar -d skillradar -c "
        select (select max(finished_at) from ingestion.sync_runs)          as last_sync,
               (select count(*) from ingestion.sync_runs
                 where started_at > now() - interval '\''24 hours'\'')       as syncs_24h,
               (select count(*) from ingestion.jobs where status = '\''OPEN'\'') as open_jobs,
               (select max(built_at) from skills.trend_runs)               as last_trend_build,
               pg_size_pretty(pg_database_size('\''skillradar'\''))         as db_size"
    echo "backups:"; ls -1t ~/backups/*.dump 2>/dev/null | head -3'
