FROM --platform=$BUILDPLATFORM golang:1.26.2-bookworm@sha256:47ce5636e9936b2c5cbf708925578ef386b4f8872aec74a67bd13a627d242b19 AS build
ARG TARGETOS
ARG TARGETARCH
WORKDIR /src
COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal
RUN mkdir -p /out && CGO_ENABLED=0 GOOS="$TARGETOS" GOARCH="$TARGETARCH" GOPROXY=off go build -trimpath -o /out/17-0 ./cmd/17-0
COPY release/catalog.json.gz ./
RUN gzip -dc catalog.json.gz > /out/catalog.json \
    && printf '%s  %s\n' '22f963da8044478d25789a8a389a83788f023130e8302a51d33a0837b1eaa0eb' /out/catalog.json | sha256sum -c -
COPY release/season-context-v2.json.gz /out/season-context.json.gz
RUN printf '%s  %s\n' '7c0700f058d5fa251a37e03fd0e3ab102d22b0df10d56054f91d894726f303af' /out/season-context.json.gz | sha256sum -c -

FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab
COPY --from=build --chmod=0755 /out/17-0 /app/17-0
COPY --from=build --chmod=0444 /out/catalog.json /app/catalog.json
COPY --from=build --chmod=0444 /out/season-context.json.gz /app/season-context.json.gz
ENV CATALOG_SEED_PATH=/app/catalog.json \
    CATALOG_SEED_SHA256=22f963da8044478d25789a8a389a83788f023130e8302a51d33a0837b1eaa0eb \
    SEASON_CONTEXT_PATH=/app/season-context.json.gz \
    SEASON_CONTEXT_SHA256=7c0700f058d5fa251a37e03fd0e3ab102d22b0df10d56054f91d894726f303af
# Railway's volume is root-owned and the loader must be able to seed it.
USER 0:0
ENTRYPOINT ["/app/17-0"]
