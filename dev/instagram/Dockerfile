# syntax=docker/dockerfile:1

# The dev run's stand-in for Instagram, built from this module.
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY internal ./internal
COPY dev/instagram ./dev/instagram
RUN CGO_ENABLED=0 go build -trimpath -o /out/instagram ./dev/instagram

FROM alpine:3
COPY --from=build /out/instagram /usr/local/bin/instagram
EXPOSE 80
ENTRYPOINT ["instagram"]
