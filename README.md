# Jhttp

An HTTP/1.1 server built from scratch in Go (`1.24.2`) on top of the standard `net` package (without `net/http` for serving, routing, or request parsing).

> **Goal:** Build a clean, well-tested HTTP/1.1 server from scratch in Go with explicit request parsing, persistent connections, routing, and JSON responses.

## Project Structure

```text
myhttpdemo/
├── go.mod
├── LICENSE
├── README.md
├── cmd/
│   ├── server/
│   │   └── main.go            # Entry point (listens on :9000)
│   └── client/
│       ├── main.go            # Example raw TCP client
│       └── main_test.go
└── internal/
    └── server/
        ├── doc.go             # Package overview
        ├── server.go          # Listener, connection loop, request parsing, router
        ├── response.go        # Response struct, status map, wire serialization
        ├── controller.go      # Route handlers (Users, Signup, Login)
        ├── server_test.go
        ├── controller_test.go
        └── response_test.go
```

## Implemented Features

### 1. Request Parsing (`internal/server/server.go`)
- Parses HTTP/1.1 request lines, targets, query strings (`url.Values`), and MIME headers
- Validates supported HTTP methods (`GET`, `POST`, `PUT`, `PATCH`, `DELETE`, `HEAD`, `OPTIONS`) and rejects unsupported HTTP versions with `505 HTTP Version Not Supported`
- Supports both `Content-Length` and `Transfer-Encoding: chunked` request bodies (enforcing strict CRLF chunk framing and rejecting requests that specify both headers)
- Content-Type-aware body decoding for:
  - `application/json`
  - `application/x-www-form-urlencoded`
  - `text/plain`
- DoS size limits enforced while reading:
  - Max header size: `10 KiB` (`431 Request Header Fields Too Large`)
  - Max body size: `1 MiB`, checked incrementally during chunked reads (`413 Payload Too Large`)

### 2. Response Layer (`internal/server/response.go`)
- `Response` and `Responseheader` types with `NewResponse` and `Createresponse`
- Central status text map (`200`, `201`, `400`, `404`, `405`, `413`, `431`, `500`, `505`)
- Automatic JSON serialization and accurate `Content-Length` calculation
- `HEAD` request support: suppresses the response body while preserving the full `Content-Length` header

### 3. Keep-Alive / Persistent Connections (`internal/server/server.go`)
- `handleConn` loops over multiple requests on a single TCP connection
- Honors `Connection: keep-alive` and `Connection: close` across requests and responses
- Resets a 30-second read deadline (idle timeout) per request
- Panic recovery per connection (`500 Internal Server Error`)

### 4. Routing & Controllers (`internal/server/server.go`, `internal/server/controller.go`)
- Exact routes and `{param}` path parameter matching (e.g. `/api/v1/users/{id}`, `/api/v1/login/{id}`), populating `Request.PathParams`
- Returns `404 Not Found` for unknown paths and `405 Method Not Allowed` for unsupported methods on matched paths

## Getting Started

### Run the server

```bash
go run ./cmd/server
```

The server listens on `:9000`.

### Available endpoints

- `GET /api/v1/users`
- `POST /api/v1/users`
- `POST /api/v1/users/{id}`
- `POST /api/v1/login`
- `POST /api/v1/login/{id}`

### Send a test request

With the included raw TCP client:

```bash
go run ./cmd/client
```

Or with `curl`:

```bash
curl -i -X POST http://localhost:9000/api/v1/users \
  -H "Content-Type: application/json" \
  -d '{"name":"Ada","email":"ada@example.com"}'
```

### Run tests

```bash
go test -v ./...
```

## License

MIT — see [LICENSE](LICENSE).
