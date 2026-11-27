# 17-0

An NFL historical draft game. Fill seven roster slots from randomly drawn teams and seasons, starting in 2002.

## Run locally

With Go 1.26 or later:

```sh
go run ./cmd/17-0
curl http://localhost:8080/healthz
```

Open [the Draft Room](http://localhost:8080/) for Standard or Pro mode. Drafts live only in the current page; reloading starts over. Set `PORT` to override `8080`. Without catalog settings, the page loads but cannot start a draft. See [catalog startup and recovery](docs/catalog.md#startup-and-recovery) to enable drafting with a validated catalog. Season results are not implemented yet.

The Go binary embeds the frontend and [Bulma 1.0.4](https://github.com/jgthms/bulma/releases/tag/1.0.4) ([MIT license](cmd/17-0/web/BULMA-LICENSE)); no frontend build or CDN is needed.

- [Research and MVP recommendations](docs/research.md)
- [Milestone tracker and decisions](docs/milestones.md)
