package server

import (
	"fmt"
	"net"
	"strconv"
	"strings"
)

func Signup(r *Request, c net.Conn) {
	parmas := r.Path
	path := parmas

	// Get everything after the last "/"
	seg := path[strings.LastIndex(path, "/")+1:] // "12"

	if seg != "" {
		id, err := strconv.Atoi(seg)
		if err != nil {
			// not a valid number — not the param you expected
		}
		fmt.Println(id)
	}

	body := map[string]any{
		"message": "You have logged in",
	}
	Found := NewResponse("200", body, r)
	Createresponse(&Found, c)
}

func Users(r *Request, c net.Conn) {
	body := map[string]any{
		"message": "These are the users",
	}
	Found := NewResponse("200", body, r)
	Createresponse(&Found, c)
}

func Login(r *Request, c net.Conn) {
	body := map[string]any{
		"message": "You have signed in successfully",
	}
	Found := NewResponse("200", body, r)
	Createresponse(&Found, c)
}
