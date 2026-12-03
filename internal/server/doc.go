// Package server implements a minimal HTTP/1.1 server built on top of the
// standard library's net package rather than net/http. It provides request
// parsing, routing, and response serialization for building JSON APIs.
//
// The server is deliberately small and explicit: connections are accepted on
// a TCP listener, each request is parsed by hand from the wire, and responses
// are written directly to the connection. This makes it useful both as a
// teaching tool and as a foundation for experimenting with the HTTP protocol.
//
// The package exposes a single entry point, Run, which listens on the given
// address and serves requests until the process is terminated. Routes are
// registered via the createroute function and dispatched by router.
package server
