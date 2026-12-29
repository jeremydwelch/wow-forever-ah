# One image with every Go binary and the built site; each job picks its binary
# with `command:` (PLAN.md, Architecture). Without one, it's the website.
FROM node:22.24.0-bookworm-slim AS web
WORKDIR /src
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM golang:1.26.12-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/ ./cmd/...
# Writable data dirs, owned by nonroot so named volumes mounted there are too.
RUN mkdir -p /data/payloads

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/ /usr/local/bin/
COPY --from=web /src/dist /srv/web
ENV WEB_DIR=/srv/web
COPY --from=build --chown=nonroot:nonroot /data /data
USER nonroot:nonroot
CMD ["api"]
