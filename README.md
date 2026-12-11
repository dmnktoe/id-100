![GitHub Actions Workflow Status](https://img.shields.io/github/actions/workflow/status/dmnktoe/id-100/go.yml?style=flat&logo=Github&labelColor=000&label=CI)
![GitHub Release](https://img.shields.io/github/v/release/dmnktoe/id-100?style=flat&logo=Github&labelColor=000&label=Version)

# Innenstadt ID 100 - Companion App

Eine moderne Go-Webanwendung fuer kreative Dokumentationen mit Echo, PostgreSQL, MinIO (S3-kompatibel) und Meilisearch. Dieses Projekt ist ein nicht-kommerzielles künstlerisch-experimentelles Bachelorprojekt im Hochschulkontext der Universität Kassel. Teilnehmende laden im Rahmen von Aufgaben (Übungen zur urbanen Praxis und Innenstadtwahrnehmung) Fotos und Bilder hoch, um Wahrnehmungen des Stadtraums zu dokumentieren.

[![Orte](https://img.shields.io/badge/dynamic/json?url=https%3A%2F%2Fid-100.online%2Fapi%2Fstats&query=$.total_cities&label=Orte&labelColor=000&color=9031aa)](https://id-100.online)
[![Beitraege](https://img.shields.io/badge/dynamic/json?url=https%3A%2F%2Fid-100.online%2Fapi%2Fstats&query=$.total_contributions&label=Beitr%C3%A4ge&labelColor=000&color=613cb1)](https://id-100.online)
[![Teilnehmer*innen](https://img.shields.io/badge/dynamic/json?url=https%3A%2F%2Fid-100.online%2Fapi%2Fstats&query=$.active_users&label=Teilnehmer*innen&labelColor=000&color=54b9d1)](https://id-100.online)

## Features

- Upload und Galerie fuer kreative Beitraege
- WebP-Konvertierung und LQIP fuer schnelle Bildausgabe
- S3-kompatibler Storage ueber MinIO
- PostgreSQL fuer Daten und Migrations
- Meilisearch fuer City Autocomplete
- Umami Analytics (ohne Cookies, datenschutzfreundlich)
- Favicons und Web-App-Manifest (PWA-Icons)
- Hot Reload via Air ([.air.toml](.air.toml))
- Komplettes lokales Setup via Docker Compose

## Voraussetzungen

- Go 1.26 oder hoeher
- Node.js 26 oder hoeher (Frontend Build)
- Docker und Docker Compose (empfohlen)

## Schnellstart mit Docker Compose

Lokale Entwicklung (ohne nginx):

```bash
git clone https://github.com/dmnktoe/id-100.git
cd id-100
docker compose -f docker-compose.dev.yml --env-file .env.dev up -d
```

Produktion (Traefik / Coolify):

```bash
docker compose up -d
```

Hinweise:

- Die Produktions-Compose ist fuer ein Deployment via Coolify ausgelegt; das Routing laeuft ueber Traefik (Labels in [docker-compose.yml](docker-compose.yml)) auf dem externen Netzwerk `coolify`.
- Alle Domains, Endpoints und Secrets sind ueber Environment-Variablen konfigurierbar.
- Der erste Start laedt deutsche Staedtedaten von GeoNames (ca. 10 MB).

## Manuelle Entwicklung

```bash
go mod download
npm install
```

Start:

```bash
make run
```

Build:

```bash
make build
./bin/id-100
```

## Konfiguration

Die Beispielwerte stehen in [.env.example](.env.example). Fuer die lokale Docker-Entwicklung wird [.env.dev](.env.dev) verwendet.

Wichtige Variablen:

| Variable | Beschreibung |
|---|---|
| `DATABASE_URL` | PostgreSQL Verbindung fuer App und Migrationen |
| `POSTGRES_USER` | DB Nutzer (Docker) |
| `POSTGRES_PASSWORD` | DB Passwort (Docker) |
| `POSTGRES_DB` | DB Name (Docker) |
| `S3_ACCESS_KEY` | S3 Access Key (MinIO) |
| `S3_SECRET_KEY` | S3 Secret Key (MinIO) |
| `S3_BUCKET` | Bucket fuer Uploads |
| `S3_ENDPOINT` | Interner S3 Endpoint (Container) |
| `S3_PUBLIC_URL` | Externer S3 URL fuer Browser |
| `S3_REGION` | S3 Region (bei MinIO z. B. `us-east-1`) |
| `MINIO_ROOT_USER` | MinIO Root User |
| `MINIO_ROOT_PASSWORD` | MinIO Root Password |
| `MEILI_MASTER_KEY` | Meilisearch Master Key (nur fuer den Meilisearch-Container und den Import) |
| `MEILI_SEARCH_KEY` | Meilisearch Such-Key. Wird an den Browser ausgeliefert, daher ein Key, der nur suchen darf |
| `GEOCODING_API_URL` | Meilisearch API URL |
| `BASE_URL` | Oeffentliche URL der Seite. Steht in den QR-Codes, in Canonical- und Open-Graph-Tags und in der Sitemap |
| `ENVIRONMENT` | `production` aktiviert sichere Cookies, HTML-Minifizierung und erzwingt ein `SESSION_SECRET` |
| `SESSION_SECRET` | Schluessel fuer das Session-Cookie der Upload-Seite |
| `ADMIN_USERNAME` | Admin User |
| `ADMIN_PASSWORD` | Admin Passwort |
| `SENTRY_DSN` | Optional: Fehlerberichte an Sentry (Backend und Frontend, nur Fehler – kein Tracing, kein Session Replay) |
| `UMAMI_SCRIPT_URL`, `UMAMI_WEBSITE_ID` | Optional: Umami Analytics |

## Datenbank und Migrationen

Die Migrationen liegen in [internal/database/migrations](internal/database/migrations).

- [001_create_initial_tables.sql](internal/database/migrations/001_create_initial_tables.sql) legt die Kern-Tabellen an.
- [002_insert_initial_deriven.sql](internal/database/migrations/002_insert_initial_deriven.sql) fuellt die 100 Deriven.
- [003_add_lookup_indexes.sql](internal/database/migrations/003_add_lookup_indexes.sql) legt Indizes fuer haeufige Abfragen an.

Migrationen laufen beim Start der App und werden je Datenbank genau einmal ausgefuehrt. Eine bereits ausgefuehrte Datei nachtraeglich zu aendern hat deshalb keine Wirkung: eigene Deriven kommen vor dem allerersten Start in [002_insert_initial_deriven.sql](internal/database/migrations/002_insert_initial_deriven.sql), spaetere Aenderungen in eine neue, hoeher nummerierte Migration.

## API Endpunkte

| Methode | Pfad | Beschreibung |
|---|---|---|
| `GET` | `/health` | Health Check (JSON) |
| `GET` | `/api/stats` | Statistik fuer Badges (JSON) |
| `GET` | `/` | Index der Deriven |
| `GET` | `/id/:number` | Detailansicht einer Derive |
| `GET` | `/upload` | Upload Formular (`?token=` aus dem QR-Code meldet das Werkzeug an) |
| `POST` | `/upload` | Beitrag hochladen |
| `POST` | `/upload/set-name` | Spielernamen setzen |
| `POST` | `/upload/end-session` | Session beenden, Werkzeug fuer die naechste Person freigeben |
| `POST` | `/upload/contributions/:id/delete` | Eigenen Beitrag loeschen |
| `GET` | `/leitfaden` | Leitfaden |
| `GET` | `/impressum` | Impressum |
| `GET` | `/datenschutz` | Datenschutz |
| `GET` | `/werkzeug-anfordern` | Werkzeug anfordern |
| `POST` | `/werkzeug-anfordern` | Werkzeug anfordern (Submit) |
| `GET` | `/sitemap.xml`, `/robots.txt` | Sitemap und Crawler-Regeln |
| `GET` | `/static/*` | Statische Dateien |
| `*` | `/admin/*` | Verwaltung von Werkzeugen, Anfragen und Beitraegen (HTTP Basic Auth) |

### Anmeldung mit dem Werkzeug

Jedes Werkzeug hat einen QR-Code mit einem Upload-Token. Der erste Aufruf speichert das Token in einem Session-Cookie und leitet auf die Adresse ohne Token weiter; danach steht es in keiner URL mehr. Das Cookie gilt nur fuer die laufende Session des Werkzeugs: nach "Session beenden" oder einem Reset im Admin-Bereich muss der QR-Code neu gescannt werden.

## Makefile Kurzuebersicht

Die wichtigsten Targets stehen in [Makefile](Makefile):

```bash
make run
make build
make build-all
make test
make fmt
make vet
make docker-dev-up
make docker-dev-down
make docker-dev-rebuild
make docker-up
make docker-down
```

## Frontend

```bash
npm run build
npm run build:dev
npm run watch
```

Der Build schreibt Dateien mit Hash im Namen nach `web/static/dist/` und ein `web/static/manifest.json`, ueber das die Templates sie finden.

## Testing

Das Projekt nutzt [Vitest](https://vitest.dev/) fuer TypeScript/JavaScript Tests und `go test` fuer das Backend.

Die Go-Tests fuer Anmeldung, Upload und Admin-Bereich laufen gegen eine echte PostgreSQL-Datenbank und werden ohne `TEST_DATABASE_URL` uebersprungen:

```bash
TEST_DATABASE_URL="postgres://dev:dev@localhost:5432/id100_test?sslmode=disable" go test ./...
```

Die Datenbank muss existieren und sollte nur fuer Tests benutzt werden; die Migrationen laufen beim Teststart.

### Tests ausfuehren

```bash
# Alle Tests ausfuehren
npm test

# Tests im Watch-Mode
npm run test:watch

# Tests mit UI
npm run test:ui

# Tests mit Coverage Report
npm run test:coverage
```

## Projektstruktur

```
id-100/
├── cmd/id-100
├── internal
├── web
├── src
├── docker-compose.yml
├── docker-compose.dev.yml
├── Dockerfile
└── Makefile
```
