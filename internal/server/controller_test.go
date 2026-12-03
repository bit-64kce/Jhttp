package server

import (
	"net"
	"strings"
	"testing"
)

func TestSignup(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()

	go func() {
		Signup(&Request{}, server)
		server.Close()
	}()

	resp := readConn(t, client)
	if !strings.Contains(resp, "200 Success") {
		t.Errorf("expected 200 Success, got %q", resp)
	}
	if !strings.Contains(resp, `{"message":"Hello world"}`) {
		t.Errorf("expected Hello world body, got %q", resp)
	}
}

func TestUsers(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()

	go func() {
		Users(&Request{}, server)
		server.Close()
	}()

	resp := readConn(t, client)
	if !strings.Contains(resp, "200 Success") {
		t.Errorf("expected 200 Success, got %q", resp)
	}
}

func TestCreateresponseSuccess(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()

	go func() {
		r := NewResponse("200", "Success", map[string]any{"message": "Hello world"})
		Createresponse(&r, server)
		server.Close()
	}()

	resp := readConn(t, client)
	if !strings.Contains(resp, "HTTP/1.1 200 Success") {
		t.Errorf("expected status line, got %q", resp)
	}
	if !strings.Contains(resp, "Content-Length: 25") {
		t.Errorf("expected Content-Length: 25, got %q", resp)
	}
	if !strings.Contains(resp, `{"message":"Hello world"}`) {
		t.Errorf("expected body, got %q", resp)
	}
}

func TestCreateresponseNilConn(t *testing.T) {
	r := NewResponse("200", "Success", map[string]any{"message": "hi"})
	Createresponse(&r, nil)
}
