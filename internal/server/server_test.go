package server

import (
	"bufio"
	"encoding/json"
	"errors"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func readConn(t *testing.T, c net.Conn) string {
	t.Helper()
	buf := make([]byte, 4096)
	if err := c.SetReadDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatalf("set read deadline: %v", err)
	}
	n, err := c.Read(buf)
	if err != nil {
		t.Fatalf("read error: %v", err)
	}
	return string(buf[:n])
}

func TestValidMethod(t *testing.T) {
	for _, m := range []string{"GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS"} {
		if !validMethod(m) {
			t.Errorf("validMethod(%q) = false, want true", m)
		}
	}
	if validMethod("BREW") {
		t.Error("validMethod(\"BREW\") = true, want false")
	}
	if validMethod("") {
		t.Error("validMethod(\"\") = true, want false")
	}
}

func TestParseRequestValidGET(t *testing.T) {
	raw := "GET /api/v1/users?limit=10 HTTP/1.1\r\nHost: api.example.com\r\nUser-Agent: test/1.0\r\n\r\n"
	r, err := parseRequest(bufio.NewReader(strings.NewReader(raw)))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if r.Method != "GET" {
		t.Errorf("Method = %q, want GET", r.Method)
	}
	if r.Path != "/api/v1/users" {
		t.Errorf("Path = %q, want /api/v1/users", r.Path)
	}
	if r.Target != "/api/v1/users?limit=10" {
		t.Errorf("Target = %q, want /api/v1/users?limit=10", r.Target)
	}
	if got := r.Query.Get("limit"); got != "10" {
		t.Errorf("Query[limit] = %q, want 10", got)
	}
	if got := r.Header.Get("Host"); got != "api.example.com" {
		t.Errorf("Header[Host] = %q, want api.example.com", got)
	}
	if r.Body != nil {
		t.Errorf("Body = %v, want nil for GET", r.Body)
	}
}

func TestParseRequestValidPOSTWithBody(t *testing.T) {
	body := `{"name":"Ada","email":"ada@example.com"}`
	raw := "POST /api/v1/users HTTP/1.1\r\n" +
		"Host: x\r\n" +
		"Content-Type: application/json\r\n" +
		"Content-Length: " + strconv.Itoa(len(body)) + "\r\n\r\n" + body

	r, err := parseRequest(bufio.NewReader(strings.NewReader(raw)))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if r.Method != "POST" {
		t.Errorf("Method = %q, want POST", r.Method)
	}
	if r.Body == nil {
		t.Fatal("Body is nil, want parsed JSON")
	}
	if got := r.Body["name"]; got != "Ada" {
		t.Errorf("Body[name] = %v, want Ada", got)
	}
	if got := r.Body["email"]; got != "ada@example.com" {
		t.Errorf("Body[email] = %v, want ada@example.com", got)
	}
}

func TestParseRequestMalformedLine(t *testing.T) {
	_, err := parseRequest(bufio.NewReader(strings.NewReader("GARBAGE\r\n\r\n")))
	if err == nil {
		t.Fatal("expected error for malformed request line, got nil")
	}
}

func TestParseRequestMissingFields(t *testing.T) {
	_, err := parseRequest(bufio.NewReader(strings.NewReader("GET /only\r\n\r\n")))
	if err == nil {
		t.Fatal("expected error for request line with <3 fields, got nil")
	}
}

func TestParseRequestUnsupportedMethod(t *testing.T) {
	_, err := parseRequest(bufio.NewReader(strings.NewReader("BREW /coffee HTTP/1.1\r\n\r\n")))
	if err == nil {
		t.Fatal("expected error for unsupported method, got nil")
	}
}

func TestParseRequestEmptyTarget(t *testing.T) {
	_, err := parseRequest(bufio.NewReader(strings.NewReader("GET  HTTP/1.1\r\n\r\n")))
	if err == nil {
		t.Fatal("expected error for empty target, got nil")
	}
}

func TestParseRequestInvalidContentLength(t *testing.T) {
	raw := "POST /x HTTP/1.1\r\nContent-Length: abc\r\n\r\n"
	_, err := parseRequest(bufio.NewReader(strings.NewReader(raw)))
	if err == nil {
		t.Fatal("expected error for invalid Content-Length, got nil")
	}
}

func TestParseRequestInvalidJSON(t *testing.T) {
	raw := "POST /x HTTP/1.1\r\nContent-Type: application/json\r\nContent-Length: 7\r\n\r\nnotjson"
	_, err := parseRequest(bufio.NewReader(strings.NewReader(raw)))
	if err == nil {
		t.Fatal("expected error for invalid JSON, got nil")
	}
}

func TestParseRequestChunkedBody(t *testing.T) {
	t.Run("multiple chunks within limit", func(t *testing.T) {
		raw := "POST /x HTTP/1.1\r\n" +
			"Transfer-Encoding: chunked\r\n" +
			"Content-Type: text/plain\r\n\r\n" +
			"5;ext=1\r\nhello\r\n" +
			"6 ;foo=bar\r\n world\r\n" +
			"0\r\n\r\n"
		r, err := parseRequest(bufio.NewReader(strings.NewReader(raw)))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if r.Rawbody != "hello world" {
			t.Errorf("Rawbody = %q, want %q", r.Rawbody, "hello world")
		}
	})

	t.Run("exact maxBodySize succeeds", func(t *testing.T) {
		half := maxBodySize / 2
		part1 := strings.Repeat("a", half)
		part2 := strings.Repeat("b", maxBodySize-half)
		raw := "POST /x HTTP/1.1\r\n" +
			"Transfer-Encoding: chunked\r\n" +
			"Content-Type: text/plain\r\n\r\n" +
			strconv.FormatInt(int64(len(part1)), 16) + "\r\n" + part1 + "\r\n" +
			strconv.FormatInt(int64(len(part2)), 16) + "\r\n" + part2 + "\r\n" +
			"0\r\n\r\n"
		r, err := parseRequest(bufio.NewReader(strings.NewReader(raw)))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(r.Rawbody) != maxBodySize {
			t.Errorf("len(Rawbody) = %d, want %d", len(r.Rawbody), maxBodySize)
		}
	})

	t.Run("rejects oversized chunk size without reading payload", func(t *testing.T) {
		raw := "POST /x HTTP/1.1\r\n" +
			"Transfer-Encoding: chunked\r\n\r\n" +
			strconv.FormatInt(int64(maxBodySize)+1, 16) + "\r\n"
		_, err := parseRequest(bufio.NewReader(strings.NewReader(raw)))
		if !errors.Is(err, errHTTPMaxBodySize) {
			t.Fatalf("expected errHTTPMaxBodySize, got %v", err)
		}
	})

	t.Run("rejects cumulative chunks exceeding maxBodySize", func(t *testing.T) {
		half := maxBodySize / 2
		part1 := strings.Repeat("a", half)
		rem := maxBodySize - half + 1
		raw := "POST /x HTTP/1.1\r\n" +
			"Transfer-Encoding: chunked\r\n\r\n" +
			strconv.FormatInt(int64(len(part1)), 16) + "\r\n" + part1 + "\r\n" +
			strconv.FormatInt(int64(rem), 16) + "\r\n"
		_, err := parseRequest(bufio.NewReader(strings.NewReader(raw)))
		if !errors.Is(err, errHTTPMaxBodySize) {
			t.Fatalf("expected errHTTPMaxBodySize, got %v", err)
		}
	})

	t.Run("rejects invalid chunk terminator", func(t *testing.T) {
		for _, term := range []string{"XX", "\n0"} {
			raw := "POST /x HTTP/1.1\r\n" +
				"Transfer-Encoding: chunked\r\n\r\n" +
				"5\r\nhello" + term + "0\r\n\r\n"
			if _, err := parseRequest(bufio.NewReader(strings.NewReader(raw))); err == nil {
				t.Errorf("term %q: expected error, got nil", term)
			}
		}
	})

	t.Run("rejects invalid chunk size lines", func(t *testing.T) {
		cases := []string{
			"5\nhello\r\n0\r\n\r\n",
			"+5\r\nhello\r\n0\r\n\r\n",
			"5_0\r\n",
			"zz\r\n",
			"\r\n",
		}
		for _, body := range cases {
			raw := "POST /x HTTP/1.1\r\nTransfer-Encoding: chunked\r\n\r\n" + body
			if _, err := parseRequest(bufio.NewReader(strings.NewReader(raw))); err == nil {
				t.Errorf("body %q: expected error, got nil", body)
			}
		}
	})
}

func TestParseRequestBodyTooLarge(t *testing.T) {
	raw := "POST /x HTTP/1.1\r\nContent-Length: " + strconv.Itoa(maxBodySize+1) + "\r\n\r\n"
	_, err := parseRequest(bufio.NewReader(strings.NewReader(raw)))
	if !errors.Is(err, errHTTPMaxBodySize) {
		t.Fatalf("expected errHTTPMaxBodySize, got %v", err)
	}
}

func TestParseRequestHeaderTooLarge(t *testing.T) {
	raw := "POST /x HTTP/1.1\r\nX-Large: " + strings.Repeat("a", maxHeaderSize+1) + "\r\n\r\n"
	_, err := parseRequest(bufio.NewReader(strings.NewReader(raw)))
	if !errors.Is(err, errHTTPMaxHeaderSize) {
		t.Fatalf("expected errHTTPMaxHeaderSize, got %v", err)
	}
}

func TestParseRequestBodyAndHeaderTooLarge(t *testing.T) {
	raw := "POST /x HTTP/1.1\r\n" +
		"X-Large: " + strings.Repeat("a", maxHeaderSize+1) + "\r\n" +
		"Content-Length: " + strconv.Itoa(maxBodySize+1) + "\r\n\r\n"
	_, err := parseRequest(bufio.NewReader(strings.NewReader(raw)))
	if !errors.Is(err, errHTTPMaxHeaderSize) {
		t.Fatalf("expected errHTTPMaxHeaderSize (header checked first), got %v", err)
	}
}

func TestParseRequestSizesWithinLimits(t *testing.T) {
	raw := "POST /x HTTP/1.1\r\n" +
		"X-Ok: " + strings.Repeat("a", 100) + "\r\n" +
		"Content-Type: text/plain\r\n" +
		"Content-Length: 5\r\n\r\nhello"
	r, err := parseRequest(bufio.NewReader(strings.NewReader(raw)))
	if err != nil {
		t.Fatalf("expected no error within limits, got %v", err)
	}
	if r.Rawbody != "hello" {
		t.Errorf("Rawbody = %q, want hello", r.Rawbody)
	}
}

func TestParseRequestBodyContentType(t *testing.T) {
	tests := []struct {
		name        string
		contentType string
		body        string
		check       func(t *testing.T, r Request)
	}{
		{
			name:        "application/json",
			contentType: "application/json",
			body:        `{"name":"Ada","email":"ada@example.com"}`,
			check: func(t *testing.T, r Request) {
				if r.Body == nil {
					t.Fatal("Body is nil, want parsed JSON map")
				}
				if got := r.Body["name"]; got != "Ada" {
					t.Errorf("Body[name] = %v, want Ada", got)
				}
				if got := r.Body["email"]; got != "ada@example.com" {
					t.Errorf("Body[email] = %v, want ada@example.com", got)
				}
			},
		},
		{
			name:        "application/x-www-form-urlencoded",
			contentType: "application/x-www-form-urlencoded",
			body:        "name=Ada&email=ada%40example.com",
			check: func(t *testing.T, r Request) {
				if r.Body == nil {
					t.Fatal("Body is nil, want parsed form map")
				}
				if got := r.Body["name"]; got != "Ada" {
					t.Errorf("Body[name] = %v, want Ada", got)
				}
				if got := r.Body["email"]; got != "ada@example.com" {
					t.Errorf("Body[email] = %v, want ada@example.com", got)
				}
			},
		},
		{
			name:        "text/plain",
			contentType: "text/plain",
			body:        "hello world",
			check: func(t *testing.T, r Request) {
				if got := r.Rawbody; got != "hello world" {
					t.Errorf("Rawbody = %q, want %q", got, "hello world")
				}
				if r.Body != nil {
					t.Errorf("Body = %v, want nil for text/plain", r.Body)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			raw := "POST /api/v1/users HTTP/1.1\r\n" +
				"Host: x\r\n" +
				"Content-Type: " + tt.contentType + "\r\n" +
				"Content-Length: " + strconv.Itoa(len(tt.body)) + "\r\n\r\n" + tt.body

			r, err := parseRequest(bufio.NewReader(strings.NewReader(raw)))
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			tt.check(t, r)
		})
	}
}

func TestNewResponse(t *testing.T) {
	body := map[string]any{"message": "hi"}
	resp := NewResponse("200", body, nil)
	if resp.Statuscode != "200" {
		t.Errorf("Statuscode = %q, want 200", resp.Statuscode)
	}
	if resp.Status != "OK" {
		t.Errorf("Status = %q, want OK", resp.Status)
	}
	data, _ := json.Marshal(body)
	if resp.Header.Contentlength != strconv.Itoa(len(data)) {
		t.Errorf("Contentlength = %q, want %d", resp.Header.Contentlength, len(data))
	}
	if resp.Header.Server != "myserver/1.0" {
		t.Errorf("Server = %q, want myserver/1.0", resp.Header.Server)
	}
}

func TestCreateroute(t *testing.T) {
	route := createroute()
	if _, ok := route["/api/v1/users"]["GET"]; !ok {
		t.Error("expected GET /api/v1/users route to exist")
	}
	if _, ok := route["/api/v1/users"]["POST"]; !ok {
		t.Error("expected POST /api/v1/users route to exist")
	}
	if _, ok := route["/api/v1/users"]["DELETE"]; ok {
		t.Error("did not expect DELETE /api/v1/users route to exist")
	}
}

func TestRouterNotFound(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()

	go func() {
		router(&Request{Method: "GET", Path: "/nope"}, server, createroute())
	}()

	resp := readConn(t, client)
	if !strings.Contains(resp, "404 Not Found") {
		t.Errorf("expected 404 Not Found, got %q", resp)
	}
}

func TestRouterMethodNotAllowed(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()

	go func() {
		router(&Request{Method: "PUT", Path: "/api/v1/users"}, server, createroute())
	}()

	resp := readConn(t, client)
	if !strings.Contains(resp, "405 Method Not Allowed") {
		t.Errorf("expected 405 Method Not Allowed, got %q", resp)
	}
}

func TestRouterDispatch(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()

	done := make(chan string, 1)
	route := map[string]map[string]func(r *Request, c net.Conn){
		"/api/v1/users": {
			"GET": func(r *Request, c net.Conn) {
				done <- r.Path
			},
		},
	}

	go router(&Request{Method: "GET", Path: "/api/v1/users"}, server, route)

	select {
	case p := <-done:
		if p != "/api/v1/users" {
			t.Errorf("handler received path %q, want /api/v1/users", p)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("handler was not called")
	}
}

func TestRouterPathParam(t *testing.T) {
	done := make(chan map[string]string, 1)
	route := map[string]map[string]func(r *Request, c net.Conn){
		"/api/v1/users/{id}": {
			"GET": func(r *Request, c net.Conn) {
				done <- r.PathParams
			},
		},
	}

	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()

	go router(&Request{Method: "GET", Path: "/api/v1/users/42"}, server, route)

	select {
	case params := <-done:
		if params["id"] != "42" {
			t.Errorf("PathParams[id] = %q, want 42", params["id"])
		}
	case <-time.After(2 * time.Second):
		t.Fatal("handler was not called")
	}
}

func TestHandleConnValidRequest(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()

	go handleConn(server, createroute())

	if _, err := client.Write([]byte("GET /api/v1/users HTTP/1.1\r\nHost: x\r\n\r\n")); err != nil {
		t.Fatalf("write error: %v", err)
	}
	resp := readConn(t, client)
	if !strings.Contains(resp, "200 OK") {
		t.Errorf("expected 200 OK, got %q", resp)
	}
}

func TestHandleConnBadRequest(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()

	go handleConn(server, createroute())

	if _, err := client.Write([]byte("GARBAGE\r\n\r\n")); err != nil {
		t.Fatalf("write error: %v", err)
	}
	resp := readConn(t, client)
	if !strings.Contains(resp, "400 Bad Request") {
		t.Errorf("expected 400 Bad Request, got %q", resp)
	}
}

func TestHandleConnPanicRecovery(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()

	route := createroute()
	route["/panic"] = map[string]func(r *Request, c net.Conn){
		"GET": func(r *Request, c net.Conn) {
			panic("boom")
		},
	}

	go handleConn(server, route)

	if _, err := client.Write([]byte("GET /panic HTTP/1.1\r\nHost: x\r\n\r\n")); err != nil {
		t.Fatalf("write error: %v", err)
	}
	resp := readConn(t, client)
	if !strings.Contains(resp, "500 Internal Server Error") {
		t.Errorf("expected 500 Internal Server Error, got %q", resp)
	}
}

func TestHandleConnBodyTooLarge(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()

	go handleConn(server, createroute())

	body := strings.Repeat("a", maxBodySize+1)
	req := "POST /x HTTP/1.1\r\n" +
		"Host: x\r\n" +
		"Transfer-Encoding: chunked\r\n" +
		"Content-Type: text/plain\r\n\r\n" +
		strconv.FormatInt(int64(len(body)), 16) + "\r\n" +
		body + "\r\n" +
		"0\r\n\r\n"

	go func() {
		_, _ = client.Write([]byte(req))
	}()
	resp := readConn(t, client)
	if !strings.Contains(resp, "413") {
		t.Errorf("expected 413, got %q", resp)
	}
}

func TestHandleConnHeaderTooLarge(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()

	go handleConn(server, createroute())

	req := "POST /x HTTP/1.1\r\nX-Large: " + strings.Repeat("a", maxHeaderSize+1) + "\r\n\r\n"
	if _, err := client.Write([]byte(req)); err != nil {
		t.Fatalf("write error: %v", err)
	}
	resp := readConn(t, client)
	if !strings.Contains(resp, "431 Request Header Fields Too Large") {
		t.Errorf("expected 431 Request Header Fields Too Large, got %q", resp)
	}
}

func TestHandleConnKeepAlive(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()

	go handleConn(server, createroute())

	req := "GET /api/v1/users HTTP/1.1\r\nHost: x\r\nConnection: keep-alive\r\n\r\n"

	if _, err := client.Write([]byte(req)); err != nil {
		t.Fatalf("write req1: %v", err)
	}
	resp1 := readConn(t, client)
	if !strings.Contains(resp1, "200 OK") {
		t.Errorf("resp1: expected 200 OK, got %q", resp1)
	}
	if !strings.Contains(resp1, "Connection: keep-alive") {
		t.Errorf("resp1: expected Connection: keep-alive, got %q", resp1)
	}

	if _, err := client.Write([]byte(req)); err != nil {
		t.Fatalf("write req2: %v", err)
	}
	resp2 := readConn(t, client)
	if !strings.Contains(resp2, "200 OK") {
		t.Errorf("resp2: expected 200 OK on reused connection, got %q", resp2)
	}

	closeReq := "GET /api/v1/users HTTP/1.1\r\nHost: x\r\nConnection: close\r\n\r\n"
	if _, err := client.Write([]byte(closeReq)); err != nil {
		t.Fatalf("write close req: %v", err)
	}
	resp3 := readConn(t, client)
	if !strings.Contains(resp3, "200 OK") {
		t.Errorf("resp3: expected 200 OK, got %q", resp3)
	}
}

type closeRecordingConn struct {
	net.Conn
	closed chan struct{}
	once   sync.Once
}

func (c *closeRecordingConn) Close() error {
	c.once.Do(func() { close(c.closed) })
	return c.Conn.Close()
}

func TestHandleConnKeepAliveCloseBehavior(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()

	rec := &closeRecordingConn{Conn: server, closed: make(chan struct{})}
	go handleConn(rec, createroute())

	req := "GET /api/v1/users HTTP/1.1\r\nHost: x\r\nConnection: keep-alive\r\n\r\n"
	if _, err := client.Write([]byte(req)); err != nil {
		t.Fatalf("write keep-alive req: %v", err)
	}
	resp := readConn(t, client)
	if !strings.Contains(resp, "200 OK") {
		t.Fatalf("expected 200 OK, got %q", resp)
	}

	select {
	case <-rec.closed:
		t.Fatal("c.Close() called for keep-alive connection, want not called")
	case <-time.After(100 * time.Millisecond):
	}

	closeReq := "GET /api/v1/users HTTP/1.1\r\nHost: x\r\nConnection: close\r\n\r\n"
	if _, err := client.Write([]byte(closeReq)); err != nil {
		t.Fatalf("write close req: %v", err)
	}
	resp = readConn(t, client)
	if !strings.Contains(resp, "200 OK") {
		t.Fatalf("expected 200 OK, got %q", resp)
	}

	select {
	case <-rec.closed:
	case <-time.After(2 * time.Second):
		t.Fatal("c.Close() not called for Connection: close")
	}
}
