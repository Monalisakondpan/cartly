# syntax=docker/dockerfile:1

# ---- build: compile static binaries ----
FROM golang:1.26-alpine AS build
WORKDIR /src
# Optional module proxy for networks that can't reach the default one,
# e.g. docker compose build --build-arg GOPROXY=direct. Unset: Go's default.
ARG GOPROXY
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server \
 && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/migrate ./cmd/migrate \
 && mkdir -p /out/uploads

# ---- run: minimal image, no shell, non-root user ----
FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app
COPY --from=build /out/server /out/migrate /app/
COPY --from=build --chown=nonroot:nonroot /out/uploads /app/uploads
USER nonroot
ENV PORT=8080 APP_ENV=production
EXPOSE 8080
HEALTHCHECK --interval=15s --timeout=5s --start-period=10s --retries=3 CMD ["/app/server", "healthcheck"]
ENTRYPOINT ["/app/server"]
