# Always-on collector on Oracle Cloud (Always Free)

Runs the collection side of SkillRadar 24/7 on one small VM: Postgres, Redis, Redpanda, `ingestion`, `skill-extractor` and `trends-builder`. Everything else (web, core-api, analytics, development) stays on a laptop and reads the server's database through an SSH tunnel.

## 1. Create the VM (Oracle Cloud console)

- Account: after sign-up, **upgrade to Pay As You Go**. Always Free resources stay free, and PAYG accounts are not subject to the idle-instance reclamation that applies to free-tier accounts (this collector's CPU and memory use is low enough to look idle). Add a small budget alert (for example $1) so any unexpected charge is emailed at once.
- Instance: shape `VM.Standard.A1.Flex` (ARM), 2 OCPU / 12 GB is plenty; image Ubuntu 24.04; boot volume 100 GB.
- Networking: public subnet. Leave the default security list as it is (only SSH, port 22). Do **not** open 5432 or any other port.
- SSH key: upload the public key, e.g. `~/.ssh/skillradar_oci.pub` (`ssh-keygen -t ed25519 -f ~/.ssh/skillradar_oci`).
- If the region reports "Out of capacity" for A1, retry later.

## 2. Bootstrap the server (once)

```bash
scp -i ~/.ssh/skillradar_oci deploy/oracle/bootstrap.sh ubuntu@<ip>:
ssh -i ~/.ssh/skillradar_oci ubuntu@<ip> 'bash bootstrap.sh'
# log out and in once (docker group), then:
```

`bootstrap.sh` installs Docker from Docker's apt repository, caps container log sizes, writes `~/skillradar.env` with a random database password, and schedules a daily `pg_dump` (03:30 UTC, newest 7 kept in `~/backups`).

## 3. Deploy and move the data

```bash
deploy/oracle/deploy.sh ubuntu@<ip>          # ships HEAD, builds on the server, starts the collector
deploy/oracle/migrate-db.sh ubuntu@<ip>      # stops local collectors, copies the database, restarts remotely
deploy/oracle/status.sh ubuntu@<ip>          # last sync, syncs in 24 h, open jobs, last trend build, backups
```

After `migrate-db.sh` the server is the only collector. Re-run `deploy.sh` after committing changes (taxonomy, code); a taxonomy change re-extracts the corpus on the server.

## 4. Use the server's data locally

```bash
ssh -i ~/.ssh/skillradar_oci -N -L 15432:localhost:5432 ubuntu@<ip>
# then e.g.  DATABASE_URL=postgres://skillradar:<password from ~/skillradar.env>@localhost:15432/skillradar
```

## Security notes

- All container ports bind to 127.0.0.1 (`compose.server.yml`). Docker-published ports bypass the host firewall, so a `0.0.0.0` binding would be public even with the OS firewall on.
- Only HEAD is shipped (`git archive`): no `.env`, API keys or `data/private`. The collector needs no API key.
- `~/skillradar.env` is created with mode 600 and never leaves the server.
