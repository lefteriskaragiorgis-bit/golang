FROM golang:1.26-alpine AS build

WORKDIR /src

# Optional extra CA certificates (e.g. a corporate TLS proxy), from ./certs.
COPY --from=certs . /usr/local/share/ca-certificates/
RUN update-ca-certificates

COPY go.mod go.sum ./
RUN go mod download

COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -o /out/ ./cmd/server ./cmd/migrate ./cmd/seeder

FROM alpine:3.22

WORKDIR /app

COPY --from=build /out/ ./
COPY migrations ./migrations

EXPOSE 8081

# Apply migrations and seed (both are idempotent), then start the API.
# data/ is mounted by compose.
CMD ["sh", "-c", "./migrate up && ./seeder && exec ./server"]
