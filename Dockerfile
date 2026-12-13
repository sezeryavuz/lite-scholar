FROM golang:1.27.5-trixie@sha256:0927a69e8e51ee2a7c8a9eebd81faf0dc9b363f3192a7e84f8c9b41635565f3c AS build
WORKDIR /src
ENV GOTOOLCHAIN=local CGO_ENABLED=1 GOMAXPROCS=4 GOTELEMETRY=off
COPY go.mod go.sum ./
RUN go mod download && go mod verify
COPY helpers/pdf helpers/pdf
RUN helpers/pdf/build.sh && ldd bin/lite-pdf
COPY cmd cmd
COPY internal internal
COPY Makefile LICENSE NOTICE ./
COPY LICENSES/Go-BSD-3-Clause.txt bin/
RUN --network=none make build && cp LICENSE NOTICE bin/

FROM build AS offline-check
COPY api/openapi.json api/
COPY testdata/bench/corpus.json testdata/bench/judgments.json testdata/bench/replay.json testdata/bench/replay-labels.json testdata/bench/
COPY scripts/smoke.sh scripts/
USER 10001:10001
ENV HOME=/tmp GOCACHE=/tmp/lite-scholar-cache GOPROXY=off GOPATH=/go GOFLAGS=-tags=sqlite_fts5,sqlite_omit_load_extension
RUN --network=none go test -count=1 ./cmd/lite-scholar ./internal/library ./internal/policy ./internal/server ./internal/provider ./internal/exchange ./internal/validation && scripts/smoke.sh

FROM debian:trixie-slim@sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0 AS runtime
COPY --from=offline-check /src/bin /opt/lite/
RUN mkdir -m 0700 /data && chown 10001:10001 /data
USER 10001:10001
ENV HOME=/data GOMEMLIMIT=384MiB GOMAXPROCS=4
RUN --network=none /opt/lite/lite-pdf check
ENTRYPOINT ["/opt/lite/lite-scholar"]
CMD ["serve","--data","/data"]
