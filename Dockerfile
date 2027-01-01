FROM golang:1.26-bookworm AS backend
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd cmd
COPY internal internal
RUN CGO_ENABLED=0 go build -trimpath -o /out/hone ./cmd/hone

FROM node:22-alpine AS frontend
WORKDIR /src
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web .
RUN npm run build

FROM docker:28-cli AS worker
WORKDIR /app
COPY --from=backend /out/hone /usr/local/bin/hone
COPY tracks /app/tracks
ENTRYPOINT ["hone", "worker"]

FROM alpine:3 AS api
WORKDIR /app
COPY --from=backend /out/hone /usr/local/bin/hone
COPY --from=frontend /src/dist /app/web/dist
COPY tracks /app/tracks
USER 10001:10001
ENTRYPOINT ["hone", "api"]
