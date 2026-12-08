package server

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/textproto"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type Role string

type Httpheader struct {
	Host, UserAgent, Accept string
}

type Request struct {
	Method, Target, Path, Version string
	Header                        textproto.MIMEHeader
	Query                         url.Values
	Body                          map[string]any
	Rawbody                       string
}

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
}

type Querystring struct{}

var validMethods = map[string]bool{
	"GET":     true,
	"POST":    true,
	"PUT":     true,
	"PATCH":   true,
	"DELETE":  true,
	"HEAD":    true,
	"OPTIONS": true,
}

const maxBodySize = 1 * 1024 * 1024

var (
	errHTTPVersionNotSupported                  = errors.New("http version not supported")
	errHTTPecondingandcontentlengthNotSupported = errors.New("cannot have both Transfer-Encoding & Contentlength available")
	errHTTPMaxBodySize                          = errors.New("content Too Large")
	errHTTPMaxHeaderSize                        = errors.New("header Too Large")
)

const maxHeaderSize = 10 * 1024

func validMethod(m string) bool {
	return validMethods[m]
}

func validateVersion(m string) bool {
	return m == "HTTP/1.1"
}

func headerSize(h textproto.MIMEHeader) int {
	size := 0
	for k, vs := range h {
		size += len(k)
		for _, v := range vs {
			size += len(v)
		}
	}
	return size
}

func readChunkedBody(r *bufio.Reader) ([]byte, error) {
	var buf bytes.Buffer
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return nil, err
		}
		line = strings.TrimSpace(line)
		if i := strings.IndexByte(line, ';'); i >= 0 {
			line = line[:i]
		}
		size, err := strconv.ParseInt(line, 16, 64)
		if err != nil || size < 0 {
			return nil, fmt.Errorf("invalid chunk size %q", line)
		}
		if size == 0 {
			for {
				t, err := r.ReadString('\n')
				if err != nil {
					return nil, err
				}
				if t == "\r\n" || t == "\n" {
					break
				}
			}
			break
		}
		chunk := make([]byte, size)
		if _, err := io.ReadFull(r, chunk); err != nil {
			return nil, err
		}
		buf.Write(chunk)
		if _, err := r.Discard(2); err != nil {
			return nil, err
		}
	}
	return buf.Bytes(), nil
}

func handleConn(c net.Conn, route map[string]map[string]func(r *Request, c net.Conn)) {
	defer func() {
		if p := recover(); p != nil {
			log.Printf("panic recovered: %v", p)
			internal := NewResponse("500", "Internal Server Error", map[string]any{
				"error":   "internal_server_error",
				"message": "An unexpected error occurred. Please try again later.",
			})
			Createresponse(&internal, c)
		}
		if err := c.Close(); err != nil {
			log.Printf("close error: %v", err)
		}
	}()

	if err := c.SetReadDeadline(time.Now().Add(30 * time.Second)); err != nil {
		log.Printf("set read deadline error: %v", err)
	}

	reader := bufio.NewReader(c)
	r, err := parseRequest(reader)
	if err != nil {
		log.Printf("parse error: %v", err)
		if errors.Is(err, errHTTPVersionNotSupported) {
			notSupported := NewResponse("505", "HTTP Version Not Supported", map[string]any{
				"error":   "http_version_not_supported",
				"message": err.Error(),
			})
			Createresponse(&notSupported, c)
			return
		}

		if errors.Is(err, errHTTPecondingandcontentlengthNotSupported) {
			notSupported := NewResponse("400", "Bad Request", map[string]any{
				"error":   "cannot have both Transfer-Encoding and Contentlength in Httpheader",
				"message": err.Error(),
			})
			Createresponse(&notSupported, c)
			return

		}
		if errors.Is(err, errHTTPMaxBodySize) {
			notSupported := NewResponse("413", "Bad Request", map[string]any{
				"error":   "Content too large",
				"message": err.Error(),
			})
			Createresponse(&notSupported, c)
			return

		}
		if errors.Is(err, errHTTPMaxHeaderSize) {
			tooLarge := NewResponse("431", "Request Header Fields Too Large", map[string]any{
				"error":   "request_header_fields_too_large",
				"message": err.Error(),
			})
			Createresponse(&tooLarge, c)
			return
		}
		bad := NewResponse("400", "Bad Request", map[string]any{
			"error":   "bad_request",
			"message": err.Error(),
		})
		Createresponse(&bad, c)
		return
	}
	router(&r, c, route)
}

type Jsonbody struct {
	Name, Email string
}

func parseRequest(r *bufio.Reader) (Request, error) {
	request := Request{}

	tp := textproto.NewReader(r)

	requestLine, err := tp.ReadLine()
	if err != nil {
		return request, fmt.Errorf("failed to read request line: %w", err)
	}

	fields := strings.Fields(requestLine)
	if len(fields) != 3 {
		return request, fmt.Errorf("malformed request line: %q", requestLine)
	}

	request.Method = fields[0]
	request.Target = fields[1]
	request.Version = fields[2]

	if !validMethod(request.Method) {
		return request, fmt.Errorf("unsupported method: %s", request.Method)
	}

	if !validateVersion(request.Version) {
		return request, fmt.Errorf("%w: %s", errHTTPVersionNotSupported, request.Version)
	}

	pathAndQuery := strings.SplitN(request.Target, "?", 2)
	request.Path = pathAndQuery[0]
	if request.Path == "" {
		return request, fmt.Errorf("empty request target")
	}
	if len(pathAndQuery) == 2 {
		query, err := url.ParseQuery(pathAndQuery[1])
		if err != nil {
			return request, fmt.Errorf("malformed query string: %w", err)
		}
		request.Query = query
	} else {
		request.Query = url.Values{}
	}

	request.Header, err = tp.ReadMIMEHeader()
	if err != nil && err != io.EOF {
		return request, fmt.Errorf("failed to read headers: %w", err)
	}

	if size := headerSize(request.Header); size > maxHeaderSize {
		return request, fmt.Errorf("%w: %d exceeds maximum %d", errHTTPMaxHeaderSize, size, maxHeaderSize)
	}

	if request.Method != "GET" && request.Method != "DELETE" && request.Method != "HEAD" && request.Method != "OPTIONS" {
		encd := request.Header.Get("Transfer-Encoding")
		length := request.Header.Get("Content-Length")
		if encd != "" && length != "" {
			return request, fmt.Errorf("both Transfer-Encoding and Content-Length are set")
		}

		var bodyBytes []byte
		switch {
		case encd == "chunked":
			b, err := readChunkedBody(r)
			if err != nil {
				return request, fmt.Errorf("failed to read chunked body: %w", err)
			}
			bodyBytes = b
		case length != "":
			n, err := strconv.Atoi(length)
			if err != nil || n < 0 {
				return request, fmt.Errorf("invalid Content-Length: %q", length)
			}
			if n > maxBodySize {
				return request, fmt.Errorf("%w: %d exceeds maximum %d", errHTTPMaxBodySize, n, maxBodySize)
			}
			bodyBytes = make([]byte, n)
			if _, err := io.ReadFull(r, bodyBytes); err != nil {
				return request, fmt.Errorf("failed to read body: %w", err)
			}
		}

		if len(bodyBytes) > maxBodySize {
			return request, fmt.Errorf("%w: body exceeds maximum %d", errHTTPMaxBodySize, maxBodySize)
		}

		if len(bodyBytes) > 0 {
			headerctype := request.Header.Get("Content-Type")
			switch {
			case headerctype == "application/x-www-form-urlencoded":
				m, err := url.ParseQuery(string(bodyBytes))
				if err != nil {
					return request, fmt.Errorf("Invalid query string:%w", err)
				}
				body := make(map[string]any, len(m))
				for k, v := range m {
					if len(v) == 1 {
						body[k] = v[0] // single value -> string
					} else {
						body[k] = v // multiple values -> []string
					}
				}
				request.Body = body

			case headerctype == "text/plain":
				m := string(bodyBytes)
				request.Rawbody = m

			case headerctype == "application/json":
				var m map[string]any
				if err := json.Unmarshal(bodyBytes, &m); err != nil {
					return request, fmt.Errorf("invalid JSON body: %w", err)
				}
				request.Body = m
			}
		}
	}

	return request, nil
}

func router(r *Request, c net.Conn, route map[string]map[string]func(r *Request, c net.Conn)) {
	methods, pathExists := route[r.Path]
	if !pathExists {
		notFound := NewResponse("404", "Not Found", map[string]any{
			"error":   "not_found",
			"message": "The requested resource could not be found.",
		})
		Createresponse(&notFound, c)
		return
	}

	handler, methodExists := methods[r.Method]
	if !methodExists {
		methodNotAllowed := NewResponse("405", "Method Not Allowed", map[string]any{
			"error":   "method_not_allowed",
			"message": "The requested method is not allowed for this resource.",
		})
		Createresponse(&methodNotAllowed, c)
		return
	}

	handler(r, c)
}

func NewResponse(statuscode, status string, body map[string]any) Response {
	data, _ := json.Marshal(body)
	return Response{
		Version:    "HTTP/1.1",
		Statuscode: statuscode,
		Status:     status,
		Header: Responseheader{
			Date:          time.Now().UTC(),
			Server:        "myserver/1.0",
			Contenttype:   "application/json",
			Contentlength: strconv.Itoa(len(data)),
			CacheControl:  "no-cache",
			Connection:    "close",
		},
		Body: body,
	}
}

func createroute() map[string]map[string]func(r *Request, c net.Conn) {
	urlmp := make(map[string]map[string]func(r *Request, c net.Conn))
	urlmp["/api/v1/users"] = make(map[string]func(r *Request, c net.Conn))
	urlmp["/api/v1/login"] = make(map[string]func(r *Request, c net.Conn))

	urlmp["/api/v1/users"]["GET"] = func(r *Request, c net.Conn) {
		Users(r, c)
	}
	urlmp["/api/v1/users"]["POST"] = func(r *Request, c net.Conn) {
		Signup(r, c)
	}
	urlmp["/api/v1/login"]["POST"] = func(r *Request, c net.Conn) {
		Login(r, c)
	}

	return urlmp
}

func Run(addr string) error {
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("failed to listen on %s: %w", addr, err)
	}
	defer listener.Close()

	route := createroute()
	fmt.Printf("server up and running on %s\n", addr)

	for {
		conn, err := listener.Accept()
		if err != nil {
			log.Printf("accept error: %v", err)
			continue
		}
		go handleConn(conn, route)
	}
}
