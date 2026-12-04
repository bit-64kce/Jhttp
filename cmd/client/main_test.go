package main

import (
	"net"
	"strings"
	"testing"
)

func TestConnSuccess(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()

	go func() {
		buf := make([]byte, 4096)
		n, err := server.Read(buf)
		if err != nil {
			t.Errorf("server read error: %v", err)
			return
		}
		if !strings.Contains(string(buf[:n]), "POST /api/v1/users") {
			t.Errorf("expected request line in received data, got %q", string(buf[:n]))
		}
		if _, err := server.Write([]byte("HTTP/1.1 200 Success\r\n\r\n{\"message\":\"ok\"}")); err != nil {
			t.Errorf("server write error: %v", err)
		}
		server.Close()
	}()

	req := "POST /api/v1/users HTTP/1.1\r\nHost: api.example.com\r\n\r\n"
	if err := sendRequest(client, req); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestConnEmptyResponse(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()

	go func() {
		buf := make([]byte, 4096)
		server.Read(buf)
		server.Close()
	}()

	err := sendRequest(client, "GET /api/v1/users HTTP/1.1\r\nHost: x\r\n\r\n")
	if err == nil {
		t.Fatal("expected error for empty response, got nil")
	}
	if !strings.Contains(err.Error(), "empty response") {
		t.Errorf("expected empty response error, got %v", err)
	}
}

func TestConnWriteError(t *testing.T) {
	client, server := net.Pipe()
	server.Close()
	defer client.Close()

	err := sendRequest(client, "GET /api/v1/users HTTP/1.1\r\nHost: x\r\n\r\n")
	if err == nil {
		t.Fatal("expected write error, got nil")
	}
}
