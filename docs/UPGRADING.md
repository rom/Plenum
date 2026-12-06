# Upgrading and rolling back

How to move a Plenum installation to a new release, and back again if it goes wrong. Versions, the support policy and how to verify a download are in [RELEASES.md](RELEASES.md).

1. [Before every upgrade](#before-every-upgrade)
2. [Database migrations](#database-migrations)
3. [Backups](#backups)
4. [Binary and systemd](#binary-and-systemd)
5. [Docker](#docker)
6. [Helm and Kubernetes](#helm-and-kubernetes)
7. [Cluster mode: rolling upgrades](#cluster-mode-rolling-upgrades)
8. [Rolling back](#rolling-back)
9. [After the upgrade: checks](#after-the-upgrade-checks)

## Before every upgrade

1. **Read the release notes** in [CHANGELOG.md](CHANGELOG.md) for every version between yours and the target, especially **Breaking**, **Deprecated** and **Upgrade notes**. Upgrading across several minor versions in one step is supported: the migrations of all of them run in order.
2. **Verify the download** (signature, checksum, provenance): [RELEASES.md](RELEASES.md#verify-a-download).
3. **Check the configuration with the new binary** before switching: `plenum-new config check -config /etc/plenum/plenum.yaml`. Configuration is strict, so a removed or renamed key is reported here instead of at startup.
4. **Note what you run now**, for the rollback: `plenum version`, and the schema version (the Database tile in Admin → Overview shows `schema vN`; or `database.schema_version` in `GET /api/v1/admin/overview`).
5. **Back up** the database and the keys ([Backups](#backups)). Every release that changes the schema can only be rolled back by restoring this backup.
6. Pick a quiet time: during a restart live sessions pause, and participants reconnect automatically when the server is back (the state is saved). In cluster mode a rolling upgrade has no downtime.

## Database migrations

What happens to the database when a new release starts:

* **Automatic, at startup.** `plenum serve` (and `plenum migrate`, which only migrates and exits) applies every migration the database does not have yet, in order, before it serves anything.
* **Versioned.** The table `schema_migrations` holds one row per applied migration; the schema version is the highest `version`. The admin overview and `plenum migrate` show it.
* **Forward only.** There are no down migrations. To go back to an older schema, restore a backup.
* **One transaction per migration.** On PostgreSQL and SQLite a migration that fails is rolled back completely and Plenum refuses to start; fix the cause (usually permissions or disk space) and start again. **MySQL and MariaDB commit each DDL statement implicitly**, so a migration that fails half-way can leave part of it applied: restore the backup before you retry.
* **Safe with several nodes.** On PostgreSQL (advisory lock) and MySQL/MariaDB (`GET_LOCK`, up to 5 minutes) the nodes of a cluster that start at the same time take a lock first, so exactly one applies each migration and the others continue once it is done.
* **Older binaries refuse a newer schema.** A binary that finds a schema version higher than it knows does not start:

  ```text
  plenum: store: database schema is newer than this binary: the database is at schema version 10
  but this binary only knows versions up to 9; run the newer Plenum release or restore the backup
  taken before the upgrade (docs/UPGRADING.md)
  ```

  This is deliberate. An older binary does not know what the newer migrations mean; for example, a binary from before the audit hash chain would write audit entries without a chain link and so break the chain. A downgrade across a schema change is therefore always "restore the backup", never "start the old binary".
* **Additive changes.** So far every migration only adds tables, indexes and columns with defaults, and the rules for new migrations are:
  * patch releases never contain a migration;
  * a minor release may add tables, indexes and columns with defaults. Nodes of the previous minor version that are **already running** keep working against the new schema during a rolling upgrade (the version check only runs at startup);
  * a change that removes or renames anything, or that the previous version cannot run alongside, is listed under **Breaking** and **Upgrade notes**, with the procedure (usually: stop all nodes, then start the new version).

## Backups

Back up before every upgrade, and keep the backup until you are sure you will not roll back.

The version history of presentations (`presentation_versions`, migration 29) is in the database like everything else, so a database backup includes it; it can grow to `versions.max_bytes` per presentation, which is worth knowing when you size backups. Exported presentation files (YAML, JSON, Markdown) contain only the current deck, not its versions.

**Also back up the keys and the configuration.** They are not in the database:

* `/etc/plenum/plenum.yaml` and any `*_file` secrets it references;
* the master key: `auth.secret_key` / `secret_key_file`, or `<hardening.data_dir>/secret.key` when Plenum generated it (`/var/lib/plenum/secret.key` in the container image and the Helm chart). Without it, participant tokens and pending sign-ins become invalid; in cluster mode every node needs the same key;
* the audit signing key (`compliance.audit.signing_key_file` and its `.pub`). Keep it apart from database backups (see [SECURITY.md](SECURITY.md#audit-integrity)).

Media (uploaded images) and all presentation data are in the database.

### SQLite

The database uses WAL mode, so a plain file copy of a **running** server can be inconsistent. Use one of:

```sh
# Online, while Plenum runs (needs the sqlite3 command-line tool):
sqlite3 /var/lib/plenum/plenum.db ".backup '/var/backups/plenum/plenum-$(date +%F-%H%M).db'"
# or, the same with plain SQL:
sqlite3 /var/lib/plenum/plenum.db "VACUUM INTO '/var/backups/plenum/plenum-$(date +%F-%H%M).db'"

# Offline: stop Plenum, then copy the database with its -wal and -shm files.
systemctl stop plenum
cp -a /var/lib/plenum/plenum.db* /var/backups/plenum/
```

Check a backup with `sqlite3 backup.db "PRAGMA integrity_check"` (prints `ok`).

**Restore:** stop Plenum, remove `plenum.db`, `plenum.db-wal` and `plenum.db-shm`, copy the backup to `plenum.db` (owner `plenum`, mode `0600`), start the matching binary.

### PostgreSQL

```sh
# Online, consistent snapshot, custom format (compressed, selective restore):
pg_dump --format=custom --no-owner --file=plenum-$(date +%F-%H%M).dump "$PLENUM_DATABASE_DSN"
```

**Restore** into an empty database (stop all Plenum nodes first):

```sh
dropdb plenum && createdb -O plenum plenum
pg_restore --no-owner --role=plenum --dbname=plenum plenum-2026-12-03-1000.dump
```

### MySQL and MariaDB

```sh
# Online, consistent for InnoDB:
mysqldump --single-transaction --quick --routines --triggers --hex-blob \
  --default-character-set=utf8mb4 -u plenum -p plenum > plenum-$(date +%F-%H%M).sql
# MariaDB: mariadb-dump with the same options.
```

**Restore** (stop all Plenum nodes first):

```sh
mysql -u root -p -e 'DROP DATABASE plenum; CREATE DATABASE plenum CHARACTER SET utf8mb4 COLLATE utf8mb4_bin;'
mysql -u plenum -p plenum < plenum-2026-12-03-1000.sql
```

Managed databases (RDS, Cloud SQL, Azure) can use a snapshot instead; take it right before the upgrade.

## Binary and systemd

With the unit from [`deploy/systemd`](../deploy/systemd/README.md) and the binary at `/usr/local/bin/plenum`:

```sh
V=v0.7.0
# 1. Download and verify (see RELEASES.md), then check the configuration with it.
install -m 0755 plenum_${V}_linux_amd64 /usr/local/bin/plenum.new
/usr/local/bin/plenum.new version
sudo -u plenum /usr/local/bin/plenum.new config check -config /etc/plenum/plenum.yaml

# 2. Back up (see above), keeping the old binary for a rollback.
cp -a /usr/local/bin/plenum /usr/local/bin/plenum.prev

# 3. Switch and restart. The new binary migrates the database at startup.
mv /usr/local/bin/plenum.new /usr/local/bin/plenum
systemctl restart plenum
journalctl -u plenum -n 50 --no-pager     # "plenum listening", no errors
```

SELinux: `restorecon -v /usr/local/bin/plenum` after replacing the file, so it keeps its label (see [`deploy/selinux`](../deploy/selinux/README.md)). On a large database the first start after a migration can take longer than usual; `systemctl status plenum` shows `activating` until the migrations are done.

**Roll back:** if the release did not change the schema, `mv /usr/local/bin/plenum.prev /usr/local/bin/plenum && systemctl restart plenum`. Otherwise restore the database backup first ([Rolling back](#rolling-back)).

## Docker

The data directory is the volume at `/var/lib/plenum` (SQLite database and generated keys). Pin images by digest.

```sh
docker pull ghcr.io/rom/plenum:v0.7.0
# Verify it (RELEASES.md), then note the digest:
docker buildx imagetools inspect ghcr.io/rom/plenum:v0.7.0 --format '{{json .Manifest.Digest}}'

# Check the configuration with the new image:
docker run --rm -v /etc/plenum:/etc/plenum:ro ghcr.io/rom/plenum@sha256:<digest> config check

# Back up a SQLite volume while the old container runs (the image has no shell):
docker run --rm --volumes-from plenum -v "$PWD":/backup alpine:3 \
  sh -c 'apk add --no-cache sqlite >/dev/null && sqlite3 /var/lib/plenum/plenum.db ".backup /backup/plenum.db"'

# Replace the container:
docker stop plenum && docker rename plenum plenum-prev
docker run -d --name plenum --restart unless-stopped -p 8080:8080 \
  -v plenum-data:/var/lib/plenum -v /etc/plenum:/etc/plenum:ro \
  ghcr.io/rom/plenum@sha256:<digest>
docker logs -f plenum
docker rm plenum-prev     # once the checks below pass
```

With Docker Compose: change `image:` to the new digest, then `docker compose pull && docker compose up -d`. The container's health check calls `plenum healthcheck` against `/healthz`.

**Roll back:** without a schema change, start the previous image again on the same volume. With one, restore the backup into the volume first (stop the container, copy `plenum.db` into the volume, remove the `-wal` and `-shm` files).

## Helm and Kubernetes

See [KUBERNETES.md](KUBERNETES.md) for the chart. Pin the image by digest in your values:

```yaml
image:
  repository: ghcr.io/rom/plenum
  digest: sha256:<digest>   # verified with cosign; used instead of the tag
```

**Single node with SQLite** (`database.driver: sqlite`, the default): the Deployment uses the `Recreate` strategy, because only one pod may open the SQLite file on the `ReadWriteOnce` volume. The upgrade stops the old pod, then starts the new one, so expect a short interruption.

The image is distroless (no shell, no `tar`), so `kubectl cp` does not work. Back up the volume with a `VolumeSnapshot` of the PVC if your storage class supports it, or stop the pod and copy the file with a helper pod:

```sh
kubectl exec deploy/plenum -n plenum -- plenum version          # note the running version
kubectl scale deploy/plenum -n plenum --replicas=0
kubectl run plenum-backup -n plenum --rm -i --restart=Never --image=alpine:3 \
  --overrides='{"spec":{"volumes":[{"name":"d","persistentVolumeClaim":{"claimName":"plenum"}}],
    "containers":[{"name":"b","image":"alpine:3","stdin":true,"volumeMounts":[{"name":"d","mountPath":"/d"}],
    "command":["sh","-c","tar -C /d -cf - plenum.db plenum.db-wal plenum.db-shm secret.key 2>/dev/null"]}]}}' \
  > plenum-backup-$(date +%F).tar
kubectl scale deploy/plenum -n plenum --replicas=1   # or go straight on with the upgrade

helm upgrade plenum deploy/helm/plenum -n plenum -f my-values.yaml --set image.digest=sha256:<digest>
kubectl rollout status deploy/plenum -n plenum
helm test plenum -n plenum
```

**PostgreSQL or MySQL** (single replica or cluster mode): back up with `pg_dump` / `mysqldump` from outside the cluster or a one-off Job. The Deployment uses `RollingUpdate` with `maxSurge: 1` and `maxUnavailable: 0`; see the next section for cluster mode.

To run the migrations as a separate step before the rollout (useful when a migration may take long on a big database), run the new image once with `plenum migrate`, for example as a Job with the same configuration and secrets as the Deployment: `args: ["migrate"]`. It prints `database schema is at version N` and exits. The rollout then finds nothing left to migrate.

**Roll back:** `helm rollback plenum <revision>` is safe only if the new release did not change the schema (check the changelog, or compare the schema version before and after). Otherwise scale to zero, restore the database, then roll back:

```sh
kubectl scale deploy/plenum -n plenum --replicas=0
# restore the database (see Backups)
helm rollback plenum <previous-revision> -n plenum
```

## Cluster mode: rolling upgrades

In cluster mode (`cluster.enabled`, PostgreSQL or MySQL/MariaDB and a Redis or NATS bus; see [ARCHITECTURE.md](ARCHITECTURE.md#scale-out)) the nodes are replaced one at a time and service continues. During the rollout old and new versions run side by side, so this is what is guaranteed between **adjacent minor versions** (for example 0.7.x and 0.8.x) and within a minor version:

| Part | Versioned how | During a mixed rollout |
|------|---------------|------------------------|
| Database schema | `schema_migrations`; the first new node migrates under a lock | Additive only, so old nodes keep working. An old node that **restarts** during the rollout refuses to start (newer schema); it comes back as soon as it is replaced by a new one. |
| Bus messages (frames, heartbeats, interest) | Wire version in every envelope (`PB1`), HMAC key label `plenum-cluster-bus-v1` | Same wire version: exchanged normally. Message kinds a node does not know are ignored and counted. A future incompatible format gets a new wire version; nodes drop messages they cannot read (`plenum_cluster_bus_bad_mac_total` rises) and the release notes then require a full restart instead. |
| Forwarded requests between nodes | `X-Plenum-Forwarded: v1:…`, key label `plenum-cluster-forward-v1` | Accepted between versions that share `v1`. A request for an API added in the new version that is proxied to an owner still on the old version gets `404` until the owner is upgraded. |
| Live session frames to browsers | JSON; clients ignore fields they do not know | A participant may get frames from an owner of the other version for a few minutes; no action needed. |
| Session leases | Database rows with fencing epoch | Unchanged; a draining node hands its sessions to the others. |

Procedure:

1. Back up the database.
2. Read the release notes: if they say the release cannot run alongside the previous one, scale to zero, upgrade, then scale up instead of rolling.
3. Roll out one node at a time. With Helm or the kustomize overlay this is the default (`maxSurge: 1`, `maxUnavailable: 0`, a PodDisruptionBudget). Each old pod gets SIGTERM, drains (its `/readyz` turns `503`, sessions are saved and their leases released, streams close with "reconnect"), and its sessions move to other nodes within seconds.
4. Watch the rollout: `kubectl rollout status deploy/plenum`, and in Prometheus `count by (version) (plenum_build_info)` shows how many nodes run which version. `plenum_cluster_bus_bad_mac_total` and `plenum_cluster_forward_rejected_total` should not rise; if they do, the versions cannot talk to each other: finish the rollout quickly, or roll back.
5. Do not change `auth.secret_key` in the same rollout: old and new nodes must share it to verify each other's messages.

With systemd on several hosts, upgrade one host at a time: `systemctl restart plenum` drains gracefully, and the load balancer stops sending traffic while `/readyz` is `503`. Wait for `/readyz` to return `200` on the upgraded host before the next.

## Rolling back

Decide by whether the schema changed (the release notes say so, and the schema version in the admin overview differs from the one you noted):

* **No schema change** (always the case for patch releases): install the previous binary or image and restart. Nothing else is needed.
* **Schema changed:** the previous binary will refuse to start against the new schema. Either
  * **roll forward**, with a fix or a configuration change, which keeps all data; or
  * **restore**: stop every node, restore the database backup taken before the upgrade, then start the previous version. Everything written since the upgrade (answers, edits, audit entries) is lost. Restore the keys from the same time if they changed.

After a restore, the audit chain continues from the restored head; check it as below.

Never edit `schema_migrations` by hand to make an older binary start: the old code would run against tables it does not understand.

## After the upgrade: checks

```sh
plenum version                                    # on the host or: kubectl exec deploy/plenum -- plenum version
curl -fsS https://plenum.example.org/healthz      # {"status":"ok"}
curl -fsS https://plenum.example.org/readyz       # {"status":"ready","database":"up"...}; cluster: "bus":"up"
curl -fsS -H "Authorization: Bearer $METRICS_TOKEN" https://plenum.example.org/metrics \
  | grep -E '^plenum_(build_info|uptime_seconds|live_writes_failed_total|db_open_connections)'
```

* **Version:** `plenum_build_info` and `plenum version` show the new version and commit on every node.
* **Schema:** Admin → Overview shows the new schema version, or run `plenum migrate` (it prints the version and exits; there is nothing left to apply).
* **Logs:** no `migration`, `audit chain` or sandbox errors at startup; with `hardening` the sandbox summary is logged as before.
* **Audit chain:** Admin → Audit integrity (or `GET /api/v1/admin/audit/verify` as an admin) reports the chain intact. For an offline check, export the signed audit log and run `plenum audit verify export.zip -pubkey audit.pub`.
* **Function:** sign in, open a presentation, start it and join from a phone; in cluster mode join through a node that does not own the session.
* **Metrics over the next hour:** `plenum_live_writes_failed_total` and the HTTP `5xx` rate stay flat; in cluster mode also `plenum_cluster_bus_*_errors_total` and `plenum_cluster_leases_lost_total`.
