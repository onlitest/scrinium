# syntax=docker/dockerfile:1
# Immagine del server d'istituto: SPA Angular + binario Go statico su distroless.

FROM node:24-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM golang:1.27-alpine AS go
WORKDIR /src
ARG VERSION=dev
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/web/dist/scrinium/browser/ ./internal/web/dist/
RUN CGO_ENABLED=0 go build -trimpath \
      -ldflags "-s -w -X github.com/onlitest/scrinium/internal/app.Version=${VERSION}" \
      -o /out/scrinium-server ./cmd/scrinium-server

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=go /out/scrinium-server /usr/local/bin/scrinium-server
ENV SCRINIUM_ADDR=0.0.0.0:8080 \
    SCRINIUM_DATA_DIR=/data
VOLUME ["/data"]
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/usr/local/bin/scrinium-server"]
