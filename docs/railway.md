# Railway setup

The existing Railway service deploys from `main`. The repository's `railway.toml` builds the Dockerfile and gates readiness on `/healthz`. A successful local build is not proof of a hosted deployment.

## Service and variables

- Connect the repository's `main` branch to a Railway service when staging is approved.
- `PORT`: Railway injects this. Leave it unset in service variables unless you deliberately configure a fixed port. The Go process already reads it (local fallback: `8080`).
- `RAILWAY_VOLUME_MOUNT_PATH` and `RAILWAY_VOLUME_NAME`: Railway injects these after attaching a volume. Do not set them yourself. The loader uses `$RAILWAY_VOLUME_MOUNT_PATH/catalog.json`.
- `CATALOG_SEED_PATH` and `CATALOG_SEED_SHA256`: the image supplies these defaults for its bundled seed at `/app/catalog.json`. Leave these unset in the Railway service settings to use the image defaults. Do not point them at a file inside `/data`. See [startup and recovery](catalog.md#startup-and-recovery).
- No X API keys are needed. X sharing opens a composer link. The optional private Redis reference and the one server signing key kept on the existing volume are documented in the [season queue runbook](season-queue.md). Do not add any public Redis access.

## Volume and readiness

1. In the Railway project canvas, add a Volume, select the **17-0** service, and mount it at **`/data`**. See [Using Volumes](https://docs.railway.com/volumes).
2. The image bundles the audited derived catalog outside `/data`. At runtime, reuse a valid compatible **`/data/catalog.json`** without rewriting it. If it is missing or invalid, validate the bundled seed and publish it with an atomic rename in `/data`. Normal startup does not require manual upload or live data fetching. The operator-only upload alternative is documented in [Railway's volume CLI reference](https://docs.railway.com/cli/volume).
3. With a mount configured, **`/healthz`** returns `503` if startup cannot load or seed a valid catalog. Leave the service Start Command unset to use the Dockerfile entrypoint. The image uses UID 0 to write to [Railway's root-owned volume](https://docs.railway.com/volumes#permissions); don't override the runtime UID with an unprivileged user unless the mounted directory has appropriate permissions.
4. Verify readiness and volume retention by redeploying staging before launch. Railway mounts the volume at runtime, not at build or pre-deploy time; volume-backed deploys may briefly interrupt traffic.

## Refresh the release seed

Build and audit the catalog offline as described in [the catalog guide](catalog.md). Compress the derived JSON with `gzip -n -c` into `release/catalog.json.gz`, and update the uncompressed SHA-256 in both the Dockerfile build check and runtime environment. A new seed does not replace a valid mounted snapshot automatically. Do not add raw season files, user drafts, or results to the volume.
