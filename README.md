# Way of working

This repository is read-only, click on "Use this template" => "Create a new repository" and work on your copy just as you would on a live one. \
Please make sure the first commit on your repo is the fresh copy of the original repository, please start your work from the second commit only. \
Once you are satisfied with your work, please send your public repository url to the hiring manager.

# Hiring instructions

Please refer to [these instructions](INSTRUCTIONS.md).

# Ads API

A small Go HTTP API around a single domain: *ads* (classified ads).

The API needs an up-and-running postgres database, which can be launched via the provided Docker Compose file.

## Requirements

- Go 1.26 or later
- Docker with the Compose plugin

## Launching the stack

```bash
docker compose up -d
```

This starts PostgreSQL with the schema and seed data already applied, as well as the `ads` and `users` apis.

## Model

There are 2 entities in this sample:
- ad (title, price, etc...)
- user (id and nickname only)

## API

| Method | Path          | Auth | Description                                                                       |
|--------|---------------|------|-----------------------------------------------------------------------------------|
| `POST` | `/ads`        | yes | Create an ad: at most 5 per user per rolling 24 hours                             |
| `GET` | `/ads/{id}`   | no | Get a single ad, with the `username` of its owner when `users` answers            |
| `GET` | `/ads`        | no | List ads, newest first, by pages with `limit` and `starting_after` (filterable by `title`, `user_id`, `min_price_cents`, `max_price_cents`) |
| `DELETE` | `/ads/{id}` | yes | Delete an ad. Only its owner can: anyone else gets a 404                         |
| `POST` | `/ads/import` | yes | Bulk ad import: every ad is created, or none. Safe to retry with an `Idempotency-Key` |

```bash
# Health check: the process is up
curl -s -v http://localhost:8080/health

# Readiness check: the database answers too (503 when it does not)
curl -s -i http://localhost:8080/ready

# List ads (with optional filters)
curl -s 'http://localhost:8080/ads?title=bike&min_price_cents=1000'

# List ads by pages of 20: send the id of the last ad received, while has_more is true
curl -s 'http://localhost:8080/ads?limit=20'
curl -s 'http://localhost:8080/ads?limit=20&starting_after=81'

# Get a single ad
curl -s http://localhost:8080/ads/1

# Create an ad (requires Authorization header)
curl -s -X POST http://localhost:8080/ads \
  -H 'Authorization: 00000000-0000-0000-0000-000000000001' \
  -H 'Content-Type: application/json' \
  -d '{"title":"Mountain bike","price":120.50,"photo_url":"https://example.com/photos/bike.jpg"}'

# Delete an ad (the Authorization header must be its owner)
curl -s -i -X DELETE http://localhost:8080/ads/1 \
  -H 'Authorization: 00000000-0000-0000-0000-000000000002'

# Import several ads. Run it twice: the same key returns the same ids and creates nothing new
curl -s -X POST http://localhost:8080/ads/import \
  -H 'Authorization: 00000000-0000-0000-0000-000000000001' \
  -H 'Idempotency-Key: 3f2b8c1e-7a4d-4e9b-9c6f-1d2e3a4b5c6d' \
  -H 'Content-Type: application/json' \
  -d '{"ads":[{"title":"Bike","price":120.50,"photo_url":"https://example.com/bike.jpg"},{"title":"Car","price":2000,"photo_url":"https://example.com/car.jpg"}]}'
```

`Idempotency-Key` is optional. It must be a random UUID (version 4), a new one for each import: send the same one again only to retry.

After 5 ads in 24 hours, `POST /ads` answers 429, and `Retry-After` says how many seconds to wait. A deleted ad still counts. The bulk import is not limited, and its ads do not count.

`GET /ads` returns the newest ads first. With `limit` (1 to 100) it returns one page and `has_more`: to get the next page, send `starting_after` with the id of the last ad received. Without `limit`, every ad comes in one response, as before: this is deprecated, because it reads the whole table.

`price` is in euros. `price_cents` is deprecated: it is still returned, and still accepted instead of `price`.

An ad needs a `title` that is not blank, and a price of 0 or more (0 is a free ad). `photo_url` must be an `http` or `https` URL. A wrong field gives 400 with the reason; in an import, the reason gives the position of the ad, and nothing is created.

A request body can be at most 10 MB, about 110,000 ads in one import. A bigger body gives 413, and nothing is created.

Errors use [RFC 9457](https://www.rfc-editor.org/rfc/rfc9457) problem details (`Content-Type: application/problem+json`):

```json
{"title":"Not Found","status":404,"detail":"ad not found"}
```

## Authentication

To pass authentication information to a call, simply add the `Authorization` header with the user ID in plain text.

It will be extracted by the service.

```
Authorization: 00000000-0000-0000-0000-000000000001
```

## Tests

To launch all the tests:

```shell
go test ./...
```

The tests that need a real Postgres are skipped without `TEST_DATABASE_URL`. To run them too:

```shell
docker compose up -d --wait ads-database
TEST_DATABASE_URL='postgres://ads:ads@localhost:5432/ads?sslmode=disable' go test ./...
```
