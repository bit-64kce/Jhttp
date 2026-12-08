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

type Responseheader struct {
	Date                                                 time.Time
	Server                                               string
	Contenttype, Contentlength, CacheControl, Connection string
}

type Response struct {
	Version, Statuscode, Status string
	Header                      Responseheader
	Body                        map[string]any
	Rawbody                     string
	Req                         *Request
}

var Responsemessage = map[string]string{
	"200": "OK",
	"201": "Created",
	"400": "Bad Request",
	"404": "Not Found",
	"405": "Method Not Allowed",
	"413": "Payload Too Large",
	"431": "Request Header Fields Too Large",
	"500": "Internal Server Error",
	"505": "HTTP Version Not Supported",
}

func NewResponse(statuscode string, body map[string]any, req *Request) Response {
	data, _ := json.Marshal(body)

	contenttype := "application/json"
	connection := "close"
	if req != nil {
		if ct := req.Header.Get("Accept"); ct != "" {
			contenttype = ct
		}
		if conn := req.Header.Get("Connection"); conn != "" {
			connection = conn
		}
	}

	return Response{
		Version:    "HTTP/1.1",
		Statuscode: statuscode,
		Status:     Responsemessage[statuscode],
		Header: Responseheader{
			Date:          time.Now().UTC(),
			Server:        "myserver/1.0",
			Contenttype:   contenttype,
			Contentlength: strconv.Itoa(len(data)),
			CacheControl:  "no-cache",
			Connection:    connection,
		},
		Body: body,
		Req:  req,
	}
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
		"Connection: " + r.Header.Connection + "\r\n"
	headerLines += "Server: " + r.Header.Server + "\r\n" +
		"Date: " + r.Header.Date.UTC().Format(http.TimeFormat) + "\r\n"

	res := statusLine + headerLines + "\r\n"
	if r.Req == nil || r.Req.Method != "HEAD" {
		res += string(body)
	}

	buff := bufio.NewWriter(c)
	defer func() {
		if err := buff.Flush(); err != nil {
			fmt.Println("flush error:", err)
		}
	}()

	if _, err := buff.Write([]byte(res)); err != nil {
		fmt.Println("write error:", err)
	}
}
