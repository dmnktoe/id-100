# Build stage for frontend
FROM node:26-alpine AS frontend-builder

WORKDIR /app

COPY package*.json ./

RUN npm ci

COPY tsconfig.json ./
COPY vitest.config.ts ./
COPY postcss.config.js ./
COPY src ./src
COPY scripts ./scripts
COPY web/static/style.css ./web/static/style.css
COPY web/static/admin.styles.css ./web/static/admin.styles.css

RUN npm run build

# Build stage for Go backend
FROM golang:1.27-alpine AS backend-builder

# APP_VERSION optionally pins the version at build time; when left at "dev" the
# container resolves it from the latest GitHub release at startup (startup.sh).
ARG APP_VERSION=dev
WORKDIR /app

RUN apk add --no-cache git build-base libwebp-dev

COPY go.mod go.sum ./

RUN go mod download

COPY cmd ./cmd
COPY internal ./internal

# Build the application with CGO enabled
RUN APP_VERSION="${APP_VERSION:-dev}"; \
    CGO_ENABLED=1 GOOS=linux go build -ldflags "-X 'id-100/internal/version.Version=${APP_VERSION}'" -o /app/bin/id-100 ./cmd/id-100

# Final stage
FROM alpine:latest

WORKDIR /app

# Install runtime dependencies (wget für healthcheck im compose)
RUN apk add --no-cache ca-certificates libwebp wget

COPY --from=backend-builder /app/bin/id-100 /app/id-100

COPY web /app/web

COPY --from=frontend-builder /app/web/static/dist /app/web/static/dist
COPY --from=frontend-builder /app/web/static/manifest.json /app/web/static/manifest.json

COPY scripts/startup.sh /app/scripts/startup.sh
RUN chmod +x /app/scripts/startup.sh

EXPOSE 8080

ENTRYPOINT ["/app/scripts/startup.sh"]
CMD ["/app/id-100"]
