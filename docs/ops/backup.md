# Backup and restore

Everything the app keeps is in its data directory (the `data` volume, `/data` in the container):

| File | What |
|---|---|
| `<slug>.db` (plus `-wal`, `-shm` while running) | the SQLite database |
| `secret.key` | the key that seals values in the database and derives the CSRF key |

Back up both. Without `secret.key` sealed values cannot be read: sessions end and agents must authorize again.
Settings and secrets of the deployment are in `.env` and `secrets/`; keep a copy of those too (offline).

## Backup

The `backup` command writes a consistent copy while the app runs (`VACUUM INTO`, then `PRAGMA integrity_check`
on the copy). The target file must not exist:

```sh
docker compose -f deploy/compose.yaml exec app /app/<slug> backup /data/backup-$(date +%F).db
docker compose -f deploy/compose.yaml cp app:/data/backup-2026-12-14.db ./backups/
docker compose -f deploy/compose.yaml cp app:/data/secret.key ./backups/
```

Copying the database file itself while the app runs is not a backup: the WAL may hold recent changes.

## Restore

Restore with the app stopped. The app image has no shell, so copy the files with a small helper container on
the same volume (the volume is `<project>_data`; `docker volume ls` shows it). The files must belong to the
app's user (65532):

```sh
docker compose -f deploy/compose.yaml stop app
docker run --rm -v <project>_data:/data -v "$PWD/backups:/backups:ro" busybox@sha256:<pinned digest> \
  sh -c 'rm -f /data/<slug>.db /data/<slug>.db-wal /data/<slug>.db-shm && cp /backups/backup.db /data/<slug>.db && cp /backups/secret.key /data/secret.key && chown 65532:65532 /data/*'
docker compose -f deploy/compose.yaml start app
```

Use a helper image you have approved and pinned by digest. On start the app checks that the database belongs to it
(application id) and is not from a newer version; `check-config` reports the same without starting. A database
from an older version is migrated forward on start.