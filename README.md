# 17-0

An NFL historical draft game. Fill seven roster slots from randomly drawn teams and seasons, starting in 2000.

## Run locally

With Go 1.26 or later:

```sh
go run ./cmd/17-0
curl http://localhost:8080/healthz
```

Set `PORT` to override `8080`. Without catalog settings, the service runs in catalog-free development mode. See [catalog startup and recovery](docs/catalog.md#startup-and-recovery) to run with a validated catalog and exercise readiness. Gameplay is not implemented yet.

- [Research and MVP recommendations](docs/research.md)
- [Milestone tracker and decisions](docs/milestones.md)
