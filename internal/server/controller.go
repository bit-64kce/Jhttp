package server

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"time"
)

func Signup(r *Request, c net.Conn) {
	body := map[string]any{
		"message": "You have logged in",
	}
	Found := NewResponse("200", "Success", body)
	Createresponse(&Found, c)
}

func Users(r *Request, c net.Conn) {
	body := map[string]any{
		"message": "These are the users",
	}
	Found := NewResponse("200", "Success", body)
	Createresponse(&Found, c)
}

func Login(r *Request, c net.Conn) {
	body := map[string]any{
		"message": "You have signed in successfully",
	}
	Found := NewResponse("200", "Success", body)
	Createresponse(&Found, c)
}

func Createresponse(r *Response, c net.Conn) {
	if c == nil {
		fmt.Println("response error: nil connection")
		return
	}

	body, err := json.Marshal(r.Body)
	if err != nil {
		fmt.Println("marshal error:", err)
		fallback := map[string]any{
			"error":   "internal_server_error",
			"message": "An unexpected error occurred. Please try again later.",
		}
		if body, err = json.Marshal(fallback); err != nil {
			body = []byte(`{"error":"internal_server_error","message":"An unexpected error occurred."}`)
		}
		statusLine := r.Version + " " + "500" + " Internal Server Error" + "\r\n"
		headerLines := "Content-Type: application/json\r\n" +
			"Content-Length: " + strconv.Itoa(len(body)) + "\r\n" +
			"Cache-Control: no-store\r\n" +
			"Connection: close\r\n" +
			"Server: myserver/1.0\r\n" +
			"Date: " + time.Now().UTC().Format(http.TimeFormat) + "\r\n"

		res := []byte(statusLine + headerLines + "\r\n" + string(body))
		if _, err := c.Write(res); err != nil {
			fmt.Println("write error:", err)
		}
		return
	}

	statusLine := r.Version + " " + r.Statuscode + " " + r.Status + "\r\n"

	headerLines := "Content-Type: " + r.Header.Contenttype + "\r\n" +
		"Content-Length: " + strconv.Itoa(len(body)) + "\r\n" +
		"Cache-Control: " + r.Header.CacheControl + "\r\n" +
		"Connection: " + r.Header.Connection + "\r\n" +
		"Server: " + r.Header.Server + "\r\n" +
		"Date: " + r.Header.Date.UTC().Format(http.TimeFormat) + "\r\n"

	res := []byte(statusLine + headerLines + "\r\n" + string(body))

	buff := bufio.NewWriter(c)
	defer func() {
		if err := buff.Flush(); err != nil {
			fmt.Println("flush error:", err)
		}
	}()

	if _, err := buff.Write(res); err != nil {
		fmt.Println("write error:", err)
	}
}
