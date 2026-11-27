# Railway setup

This is the deployment configuration to prepare. The catalog loader and container packaging are not yet verified on Railway; do not treat the current Go skeleton as a launch build.

## Service and variables

- Connect the repository's `main` branch to a Railway service when staging is approved.
- `PORT`: Railway injects this. Leave it unset in service variables unless you deliberately configure a fixed port. The Go process already reads it (local fallback: `8080`).
- `RAILWAY_VOLUME_MOUNT_PATH` and `RAILWAY_VOLUME_NAME`: Railway injects these after attaching a volume. Do not set them yourself. The loader uses `$RAILWAY_VOLUME_MOUNT_PATH/catalog.json`.
- `CATALOG_SEED_PATH` and `CATALOG_SEED_SHA256`: release packaging must supply the path outside the mount and the trusted SHA-256 of the bundled seed. Do not point these at a file inside `/data`. See [startup and recovery](catalog.md#startup-and-recovery).
- No database URL or X API keys are planned. X sharing opens a composer link, and the volume holds only derived NFL data.

## Volume and readiness

1. In the Railway project canvas, add a Volume, select the **17-0** service, and mount it at **`/data`**. See [Using Volumes](https://docs.railway.com/volumes).
2. Planned release behavior: build and validate the catalog offline, then bundle the seed outside `/data`. At runtime, reuse a valid compatible **`/data/catalog.json`** without rewriting it. If it is missing or invalid, validate the bundled seed and publish it with an atomic rename in `/data`. Normal startup does not require manual upload or live data fetching. The operator-only upload alternative is documented in [Railway's volume CLI reference](https://docs.railway.com/cli/volume).
3. Configure **`/healthz`** in the service's healthcheck settings once the release seed is packaged. With a mount configured, the loader returns `503` until startup has loaded a valid catalog. An empty volume without a bundled seed is not ready. See [Railway Healthchecks](https://docs.railway.com/deployments/healthchecks).
4. Verify readiness and volume retention by redeploying staging before launch. Railway mounts the volume at runtime, not at build or pre-deploy time; volume-backed deploys may briefly interrupt traffic.

Packaging still needs to verify runtime file permissions and catalog seed/refresh/rollback behavior. Do not add raw season files, user drafts, or results to the volume.
