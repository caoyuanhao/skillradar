# Always-on collector

Runs the collection side of SkillRadar 24/7 on one small VM: Postgres, Redis, Redpanda, `ingestion`, `skill-extractor` and `trends-builder`. Everything else (web, core-api, analytics, development) stays on a laptop and reads the server's database through an SSH tunnel.

Two server profiles (compose override files), picked with `SERVER_PROFILE`:

| Profile | Machine | File |
|---|---|---|
| `azure-small` (default) | Azure Standard_B1ms: 1 vCPU, 2 GB, x86 (Azure for Students credit) | `compose.azure-small.yml` |
| `oracle` | Oracle Cloud Always Free Ampere A1: 2 OCPU, 12 GB, ARM | `compose.oracle.yml` |

Measured steady-state use is about 600 MB; the small profile trims Postgres, Redis and Redpanda memory, and `bootstrap.sh` adds a 2 GB swap file on machines under 4 GB.

## 1. Create the VM

Common to both: Ubuntu 24.04, SSH key login only, inbound **port 22 only** (never open 5432 or any other port).

```bash
ssh-keygen -t ed25519 -f ~/.ssh/skillradar_server   # upload the .pub when creating the VM
```

**Azure** (Portal → Virtual machines → Create): image Ubuntu Server 24.04 LTS x64 Gen2, size Standard_B1ms, username `azureuser`, Standard SSD OS disk, **auto-shutdown off**. Add a Cost Management budget with an e-mail alert. Rough monthly cost: VM ~$15 + public IP ~$3.6 + disk ~$2.4.

**Oracle**: shape VM.Standard.A1.Flex at no more than the Always Free allowance (exceeding it disables A1 instances), upgrade the account to Pay As You Go and add a budget alert.

## 2. Bootstrap the server (once)

```bash
scp -i ~/.ssh/skillradar_server deploy/server/bootstrap.sh <user>@<ip>:
ssh -i ~/.ssh/skillradar_server <user>@<ip> 'bash bootstrap.sh'
# log out and in once (docker group)
```

`bootstrap.sh` installs Docker from Docker's apt repository, adds swap on small machines, caps container log sizes, writes `~/skillradar.env` with a random database password, and schedules a daily `pg_dump` (03:30 UTC, newest 7 kept in `~/backups`).

## 3. Deploy and move the data

```bash
deploy/server/deploy.sh <user>@<ip>        # ships HEAD, builds on the server, starts the collector
deploy/server/migrate-db.sh <user>@<ip>    # stops local collectors, copies the database, restarts remotely
deploy/server/status.sh <user>@<ip>        # last sync, syncs in 24 h, open jobs, last trend build, backups
# Oracle: prefix with SERVER_PROFILE=oracle
```

After `migrate-db.sh` the server is the only collector. Re-run `deploy.sh` after committing changes (taxonomy, code); a taxonomy change re-extracts the corpus on the server. Moving between providers later is the same `migrate-db.sh` run from a machine that has the data.

## 4. Use the server's data locally

```bash
ssh -i ~/.ssh/skillradar_server -N -L 15432:localhost:5432 <user>@<ip>
# then e.g.  DATABASE_URL=postgres://skillradar:<password from ~/skillradar.env>@localhost:15432/skillradar
```

## Security notes

- All container ports bind to 127.0.0.1 (the profile files). Docker-published ports bypass the host firewall, so a `0.0.0.0` binding would be public even with the OS firewall on.
- Only HEAD is shipped (`git archive`): no `.env`, API keys or `data/private`. The collector needs no API key.
- `~/skillradar.env` is created with mode 600 and never leaves the server.
