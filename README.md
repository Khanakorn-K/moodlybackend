# Moodly Backend API

Moodly is a RESTful backend service built with **Go**, **Gin**, **GORM**, and **Redis** for tracking daily moods, identifying mood causes, and generating daily/monthly mood insights and overviews.

---

## Tech Stack

- **Language:** Go `1.26.4`
- **Web Framework:** Gin (`github.com/gin-gonic/gin`)
- **ORM & Database:** GORM (`gorm.io/gorm`) with SQLite (`gorm.io/driver/sqlite`) for local development and PostgreSQL `17` in Docker Compose
- **Cache & Rate Limiting:** Redis (`github.com/redis/go-redis/v9`)
- **Authentication:** JWT (`github.com/golang-jwt/jwt/v5`, HS256) + bcrypt + Google OAuth linking
- **Messaging:** Kafka (`github.com/segmentio/kafka-go`)
- **API Docs:** Swagger (`swaggo/swag`, `swaggo/gin-swagger`)
- **Containerization:** Docker & Docker Compose

---

## Architecture

The project follows a layered Clean Architecture structure:

```text
cmd/main.go                      # Application entry point & server bootstrap
config/
  initializers/                  # Env, DB, Redis, and Kafka initialization
  migrate/                       # GORM AutoMigrate script
internal/
  controllers/                   # HTTP handlers & request/response DTOs
  services/                      # Business logic & validation
  domain/
    entities/                    # Core domain models (User, OAuthAccount, MoodLog, CustomCause)
    repositories/                # Repository interfaces
  repositoriesimpl/              # GORM + Redis repository implementations
  middlewares/                   # JWT Bearer authentication middleware
  routes/                        # Route registration & dependency wiring
pkg/                             # Shared HTTP response & context helpers
utils/                           # JWT generation & mood calculation utilities
docs/                            # Generated Swagger/OpenAPI specifications
Docker/                          # Dockerfile & docker-compose.yml
```

### Request & Caching Flow

```mermaid
flowchart LR
    Client --> Gin["Gin Router + AuthMiddleware"]
    Gin --> Controller["Controller"]
    Controller --> Service["Service"]
    Service --> Repo["Repository"]
    Repo -->|"1. Cache Hit"| Redis["Redis (TTL 10m)"]
    Repo -->|"2. Cache Miss"| DB["Database (SQLite / Postgres)"]
    DB -->|"3. Populate Cache"| Redis
```

### Redis Cache Strategy (Cache-Aside)

All repository read paths implement a uniform **Cache-Aside** pattern with a `10-minute` TTL and `2-second` Redis operation timeout, with graceful fallback to the database when Redis is unavailable (`RedisClient == nil`):

1. **Read from Redis first (Cache Hit):** Return cached JSON payload immediately.
2. **Fallback to DB (Cache Miss):** Query the database via GORM.
3. **Populate Redis:** Store the result in Redis with a `10-minute` expiration.

**Cache Keys & Invalidation:**

| Repository | Cache Key Pattern | Invalidation Trigger |
| :--- | :--- | :--- |
| `AuthRepositoryImpl` | `auth:user:email:<email>`, `auth:oauth:<provider>:<account_id>` | `CreateUser` clears user email key |
| `CustomCauseRepositoryImpl` | `custom_causes:user:<user_id>` | `Create`, `Update`, `Delete` |
| `MoodLogRepository` | `mood_logs:user:<user_id>:date:<YYYY-MM-DD>` | `CreateMoodLog`, `UpdateMoodLog`, `DeleteMoodLog` |
| `InsightRepositoryImpl` | `insights:user:<user_id>:all`, `insights:user:<user_id>:date:<YYYY-MM-DD>` | Invalidated together with `MoodLogRepository` mutations |
| `OverviewRepositoryImpl` | `overview:user:<user_id>:range:<start>:<end>` | Invalidated together with `MoodLogRepository` mutations |

### Rate Limiting (Redis Fixed-Window)

`RateLimitMiddleware` (`internal/middlewares/rate_limit_middleware.go`) uses an atomic Redis Lua script (`INCR` + `PEXPIRE` + `PTTL`) and returns standard headers (`X-RateLimit-Limit`, `X-RateLimit-Remaining`, `X-RateLimit-Reset`, and `Retry-After` on `429 Too Many Requests`), failing open if Redis is unavailable:

- **Public Auth Routes (`/auth/*`):** `10` requests / `1 minute` per client IP (`rate_limit:auth:ip:<ip>`)
- **Authenticated API Routes (`/mood-logs`, `/custom-causes`, `/insights`, `/overview`):** `60` requests / `1 minute` per authenticated user (`rate_limit:api:user:<user_id>`)

---

## API Endpoints

Swagger UI is available at: `GET /swagger/index.html`

Protected endpoints require header: `Authorization: Bearer <token>`

### Auth (`/auth`)
| Method | Endpoint | Auth | Description |
| :--- | :--- | :--- | :--- |
| `POST` | `/auth/register` | No | Register a new user account |
| `POST` | `/auth/login` | No | Login with email/password and receive JWT |
| `POST` | `/auth/oauth/google` | No | Login or link a Google OAuth account |

### Mood Logs (`/mood-logs`)
| Method | Endpoint | Auth | Description |
| :--- | :--- | :--- | :--- |
| `POST` | `/mood-logs/create-mood-log` | Bearer | Create a mood log (`mood` 1-5, `note`, `causes`) |
| `GET` | `/mood-logs/get-mood-logs?date=YYYY-MM-DD` | Bearer | Get mood logs for a specific date |
| `PATCH` | `/mood-logs/update-mood-log/:id` | Bearer | Update an existing mood log |
| `DELETE` | `/mood-logs/delete-mood-log/:id` | Bearer | Delete a mood log |

### Custom Causes (`/custom-causes`)
| Method | Endpoint | Auth | Description |
| :--- | :--- | :--- | :--- |
| `POST` | `/custom-causes/create-custom-cause` | Bearer | Create a custom cause |
| `GET` | `/custom-causes/get-custom-causes` | Bearer | List user's custom causes |
| `PATCH` | `/custom-causes/update-custom-cause/:id` | Bearer | Update a custom cause |
| `DELETE` | `/custom-causes/delete-custom-cause/:id` | Bearer | Delete a custom cause |

### Insights (`/insights`)
| Method | Endpoint | Auth | Description |
| :--- | :--- | :--- | :--- |
| `GET` | `/insights/get-insights?selectedDate=YYYY-MM-DD` | Bearer | Get mood distribution & cause analysis (optional `selectedDate`) |

### Overview (`/overview`)
| Method | Endpoint | Auth | Description |
| :--- | :--- | :--- | :--- |
| `GET` | `/overview/get-monthly-average-mood?month=YYYY-MM` | Bearer | Get daily & monthly average mood statistics |
| `GET` | `/overview/get-overview?startDate=YYYY-MM-DD&endDate=YYYY-MM-DD` | Bearer | Get full mood overview, distribution, notes, and cause summaries |

---

## Getting Started

### Prerequisites

- Go `1.26+`
- Redis (optional for local dev; app degrades gracefully without cache if Redis is unreachable)
- `swag` CLI (optional, for regenerating Swagger docs via `Makefile`)
- Docker & Docker Compose (for containerized setup)

### Environment Variables

`initializers.LoadEnvVariables()` loads `env/.env.local` if present, or falls back to system environment variables:

| Variable | Description | Default / Example |
| :--- | :--- | :--- |
| `JWT_SECRET` | Secret key used to sign/verify HS256 JWT tokens | `your-jwt-secret` |
| `URL_SERVER` | Allowed CORS origin | `http://localhost:3000` |
| `REDIS_ADDR` | Redis host and port | `localhost:6379` |
| `REDIS_PASSWORD` | Redis password (optional if auth disabled) | `""` |
| `KAFKA_ADDR` | Kafka broker port/address | `9092` |
| `DATABASE_URL` | PostgreSQL DSN (used in Docker Compose) | `postgres://...` |

### Run Locally

1. **Run database migrations:**
   ```bash
   make migrate
   ```

2. **Start the API server** (listens on `:8080`):
   ```bash
   make run
   ```
   Or directly without regenerating Swagger docs:
   ```bash
   go run cmd/main.go
   ```

### Run with Docker Compose

From the `Docker/` directory (with required env variables set):

```bash
docker compose -f Docker/docker-compose.yml up -d
```

To build the application Docker image locally:

```bash
make dockerbuildimage
```

---

## Testing & Verification

Run repository unit tests (in-memory mock DB + in-memory RESP2 Redis test harness):

```bash
go test -v ./internal/...
```

If running without CGO (for packages under `./internal/...` that do not import `go-sqlite3`):

```bash
CGO_ENABLED=0 go test -v ./internal/...
CGO_ENABLED=0 go vet ./internal/...
CGO_ENABLED=0 go build ./internal/...
```

Full check via Makefile:

```bash
make check
```
