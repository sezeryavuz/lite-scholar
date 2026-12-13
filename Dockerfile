FROM golang:1.27.5-trixie@sha256:0927a69e8e51ee2a7c8a9eebd81faf0dc9b363f3192a7e84f8c9b41635565f3c AS build
WORKDIR /src
ENV GOTOOLCHAIN=local CGO_ENABLED=1 GOMAXPROCS=4
COPY go.mod go.sum ./
RUN go mod download && go mod verify
COPY helpers/pdf helpers/pdf
RUN helpers/pdf/build.sh && ldd bin/lite-pdf
COPY cmd cmd
COPY internal internal
COPY scripts/pdf_fixture.py scripts/
COPY Makefile LICENSE NOTICE ./
RUN --network=none make build && cp LICENSE NOTICE bin/
FROM debian:trixie-slim@sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0 AS runtime
COPY --from=build /src/bin /opt/lite/
RUN mkdir -m 0700 /data && chown 10001:10001 /data
USER 10001:10001
ENV HOME=/data GOMEMLIMIT=384MiB GOMAXPROCS=4
RUN --network=none /opt/lite/lite-pdf check
ENTRYPOINT ["/opt/lite/lite-scholar"]
CMD ["serve","--data","/data"]
