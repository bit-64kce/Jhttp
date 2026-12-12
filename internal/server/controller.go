package server

import (
	"net"
)

func Signup(r *Request, c net.Conn) {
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
