# The production image (E14.3): one static binary with the web app built in,
# on distroless, as a non-root user. No Node and no shell in the final image.
# Build from the repo root:
#
#   docker build -f deploy/Dockerfile -t baseball-sim .
#   docker run -p 8080:8080 -v baseball-data:/data -e ADMIN_TOKEN=... baseball-sim
#
# The database lives in the /data volume (DATABASE_PATH=/data/baseball.db). The
# image also carries config/ and content/ (the server reads them at start; they
# are not embedded: editing narration or abilities is a content change, and
# the loaders read directories). deploy/Dockerfile.server is the server alone,
# for the dev Compose stack behind Vite.

FROM node:22-alpine AS web
WORKDIR /web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web ./
RUN npm run build-only

FROM golang:1.23 AS build
ARG VERSION=dev
WORKDIR /src
# go.mod names a newer toolchain for local work; build with the image's own Go
# so the 1.23 pin is checked here too and nothing is downloaded.
ENV GOTOOLCHAIN=local CGO_ENABLED=0
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY migrations ./migrations
COPY config ./config
COPY web/embed.go web/embed_stub.go ./web/
COPY --from=web /web/dist ./web/dist
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    go build -tags embedspa -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/ ./cmd/server ./cmd/seed ./cmd/dbtool \
    && mkdir /out/data

# /data is created owned by the non-root user (65532), so a new named volume
# mounted there starts out writable by it.
FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app
COPY --from=build /out/server /out/seed /out/dbtool /app/
COPY config ./config
COPY content ./content
COPY --from=build --chown=65532:65532 /out/data /data
ENV DATABASE_PATH=/data/baseball.db HTTP_ADDR=:8080
EXPOSE 8080
VOLUME /data
USER nonroot
CMD ["/app/server"]
