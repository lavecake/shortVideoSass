# syntax=docker/dockerfile:1

# Build stage
FROM golang:1.22-alpine AS build

WORKDIR /src

RUN apk add --no-cache ca-certificates

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api

# Runtime stage
FROM alpine:3.19

RUN apk add --no-cache ca-certificates && update-ca-certificates

WORKDIR /app

# Keep schema available for optional AUTO_MIGRATE usage.
COPY db ./db
COPY --from=build /out/api ./api

# Run as non-root
RUN addgroup -S app && adduser -S -G app app
USER app

ENV HTTP_ADDR=:8080

EXPOSE 8080

ENTRYPOINT ["./api"]

