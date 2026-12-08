package main

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"os"
	"time"
)

type Httprequest struct{}

func Conn(c net.Conn, req string) error {
	buf := bufio.NewWriter(c)
	if _, err := buf.Write([]byte(req)); err != nil {
		return fmt.Errorf("write error: %w", err)
	}
	if err := buf.Flush(); err != nil {
		return fmt.Errorf("flush error: %w", err)
	}

	if err := c.SetReadDeadline(time.Now().Add(10 * time.Second)); err != nil {
		return fmt.Errorf("set read deadline: %w", err)
	}

	result, err := io.ReadAll(c)
	if err != nil {
		return fmt.Errorf("read error: %w", err)
	}
	if len(result) == 0 {
		return fmt.Errorf("empty response from server")
	}
	fmt.Println(string(result))
	return nil
}

func main() {
	request := "POST /api/v1/users HTTP/1.1\r\n" +
		"Host: api.example.com\r\n" +
		"User-Agent: myclient/1.0\r\n" +
		"Accept: application/json\r\n" +
		"Connection: keep-alive\r\n" +
		"Content-Type: application/json\r\n" +
		"Content-Length: 40\r\n" +
		"\r\n" +
		`{"name":"Ada","email":"ada@example.com"}`

	dial, err := net.Dial("tcp", ":9000")
	if err != nil {
		fmt.Println("dial error:", err)
		os.Exit(1)
	}
	defer dial.Close()

	fmt.Println("ready to send")

	if err := Conn(dial, request); err != nil {
		fmt.Println("request error:", err)
		os.Exit(1)
	}
}
