# Railway setup

This is the deployment configuration to prepare. The catalog loader and container packaging are not yet verified on Railway; do not treat the current Go skeleton as a launch build.

## Service and variables

- Connect the repository's `main` branch to a Railway service when staging is approved.
- `PORT`: Railway injects this. Leave it unset in service variables unless you deliberately configure a fixed port. The Go process already reads it (local fallback: `8080`).
- `RAILWAY_VOLUME_MOUNT_PATH` and `RAILWAY_VOLUME_NAME`: Railway injects these after attaching a volume. Do not set them yourself. The planned loader will use `$RAILWAY_VOLUME_MOUNT_PATH/catalog.json` on Railway; no custom catalog variable is needed in the normal deployment.
- No database URL or X API keys are planned. X sharing opens a composer link, and the volume holds only derived NFL data.

## Volume and readiness

1. In the Railway project canvas, add a Volume, select the **17-0** service, and mount it at **`/data`**. See [Using Volumes](https://docs.railway.com/volumes).
2. Once the catalog builder is available, build and validate `catalog.json` offline. Seed the attached volume with the generated file at **`/data/catalog.json`**. With a Railway CLI linked to the correct service and environment, use `railway volume files upload ./catalog.json /catalog.json` and verify it with `railway volume files list /`. CLI paths are relative to the volume root. See [Railway's volume CLI reference](https://docs.railway.com/cli/volume).
3. Configure **`/healthz`** in the service's healthcheck settings for the release build. That endpoint currently checks only the HTTP process; the loader milestone must make it check catalog readiness before launch. See [Railway Healthchecks](https://docs.railway.com/deployments/healthchecks).
4. Verify readiness and volume retention by redeploying staging before launch. Railway mounts the volume at runtime, not at build or pre-deploy time; volume-backed deploys may briefly interrupt traffic.

Packaging still needs to verify runtime file permissions and catalog seed/refresh/rollback behavior. Do not add raw season files, user drafts, or results to the volume.
