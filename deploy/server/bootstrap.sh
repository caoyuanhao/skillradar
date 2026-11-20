#!/usr/bin/env bash
# One-time server setup (Ubuntu 24.04, ARM or x86; Azure or Oracle). Run ON THE SERVER:
#
#   bash bootstrap.sh
#
# Installs Docker Engine + Compose from Docker's apt repository, creates
# ~/skillradar.env with a random database password, adds swap on small
# machines, and installs a daily
# database backup (03:30 UTC, last 7 kept in ~/backups).
set -euo pipefail

if ! command -v docker >/dev/null; then
    sudo apt-get update
    sudo apt-get install -y ca-certificates curl
    sudo install -m 0755 -d /etc/apt/keyrings
    sudo curl -fsSL https://download.docker.com/linux/ubuntu/gpg -o /etc/apt/keyrings/docker.asc
    sudo chmod a+r /etc/apt/keyrings/docker.asc
    . /etc/os-release
    echo "deb [arch=$(dpkg --print-architecture) signed-by=/etc/apt/keyrings/docker.asc] https://download.docker.com/linux/ubuntu ${VERSION_CODENAME} stable" \
        | sudo tee /etc/apt/sources.list.d/docker.list >/dev/null
    sudo apt-get update
    sudo apt-get install -y docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin
    sudo systemctl enable --now docker
    sudo usermod -aG docker "$USER"
    echo "Docker installed. Log out and back in once so the docker group applies."
fi

# Small machines (< 4 GB, e.g. Azure B1ms): add a 2 GB swap file as a safety
# margin for bursts (full re-extraction, trend builds); low swappiness keeps
# steady-state work in RAM.
mem_kb=$(awk '/MemTotal/ {print $2}' /proc/meminfo)
if [ "$mem_kb" -lt 4000000 ] && ! swapon --show | grep -q /swapfile; then
    sudo fallocate -l 2G /swapfile
    sudo chmod 600 /swapfile
    sudo mkswap /swapfile >/dev/null
    sudo swapon /swapfile
    grep -q '^/swapfile ' /etc/fstab || echo '/swapfile none swap sw 0 0' | sudo tee -a /etc/fstab >/dev/null
    echo 'vm.swappiness=10' | sudo tee /etc/sysctl.d/99-skillradar.conf >/dev/null
    sudo sysctl -q -p /etc/sysctl.d/99-skillradar.conf
    echo "Added a 2 GB swap file."
fi

# Container logs: cap size so a long-running collector cannot fill the disk.
if [ ! -f /etc/docker/daemon.json ]; then
    echo '{"log-driver": "json-file", "log-opts": {"max-size": "20m", "max-file": "3"}}' \
        | sudo tee /etc/docker/daemon.json >/dev/null
    sudo systemctl restart docker
fi

if [ ! -f ~/skillradar.env ]; then
    umask 077
    pw=$(openssl rand -hex 24)
    printf 'POSTGRES_USER=skillradar\nPOSTGRES_PASSWORD=%s\nPOSTGRES_DB=skillradar\n' "$pw" > ~/skillradar.env
    echo "Wrote ~/skillradar.env with a random database password."
fi

mkdir -p ~/backups
cat > ~/backup.sh <<'EOF'
#!/usr/bin/env bash
# Daily logical backup of the SkillRadar database; keeps the newest 7.
set -euo pipefail
f=~/backups/skillradar-$(date -u +%Y%m%d).dump
docker exec skillradar-postgres-1 pg_dump -U skillradar -d skillradar -Fc -Z6 -f /tmp/backup.dump
docker cp skillradar-postgres-1:/tmp/backup.dump "$f"
docker exec skillradar-postgres-1 rm -f /tmp/backup.dump
ls -1t ~/backups/skillradar-*.dump | tail -n +8 | xargs -r rm -f
EOF
chmod +x ~/backup.sh
( crontab -l 2>/dev/null | grep -v 'backup.sh' ; echo "30 3 * * * $HOME/backup.sh >> $HOME/backups/backup.log 2>&1" ) | crontab -
echo "Daily backup scheduled (03:30 UTC)."
