// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"context"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"slices"

	"github.com/coder/websocket"
)

// The close codes that tell the page why a connection ended.
const (
	closeNotPermitted websocket.StatusCode = 4001
	closeNoHost       websocket.StatusCode = 4002
	closeHostEnded    websocket.StatusCode = 4003
	closeTooMany      websocket.StatusCode = 4004
)

const (
	// protocol is the WebSocket protocol. Change it when a page and a
	// gateway with different versions cannot work together.
	protocol = "openpcomm.v1"
	// maxSessions is the largest number of sessions at the same time.
	maxSessions = 52
	// maxMessage is the largest message from the page, in bytes.
	maxMessage = 1 << 20
	// maxReason is the longest text that a WebSocket close can have.
	maxReason = 123
	// pagePolicy prevents code and connections that are not from this gateway.
	pagePolicy = "default-src 'self'; script-src 'self' 'wasm-unsafe-eval'; connect-src 'self' ws://127.0.0.1:* ws://localhost:*; " +
		"img-src 'self' data:; object-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"
)

// Server connects web pages to the permitted hosts.
type Server struct {
	dialer   *Dialer
	names    []string // The permitted values of the Host header.
	origins  []string // The web pages that can use the gateway.
	sessions chan struct{}
}

// NewServer makes a server.
//
// address is the address that the server listens on, for example
// 127.0.0.1:8023. dialer has the permitted hosts. origins are the other
// web pages that can use the gateway, for example https://example.com.
func NewServer(address string, dialer *Dialer, origins []string) (*Server, error) {
	_, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	server := &Server{dialer: dialer, sessions: make(chan struct{}, maxSessions)}
	server.origins = append(server.origins, origins...)
	for _, name := range []string{"127.0.0.1", "localhost", "::1"} {
		name = net.JoinHostPort(name, port)
		server.names = append(server.names, name)
		server.origins = append(server.origins, "http://"+name)
	}
	return server, nil
}

// Handler returns the HTTP functions of the server.
//
// page has the files of the web page.
func (s *Server) Handler(page fs.FS) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /connect", s.connect)
	mux.Handle("GET /", pageHandler(page))
	return s.checkName(mux)
}

// pageHandler returns the files of the web page with its security policy.
func pageHandler(page fs.FS) http.Handler {
	files := http.FileServerFS(page)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := w.Header()
		header.Set("Content-Security-Policy", pagePolicy)
		header.Set("X-Content-Type-Options", "nosniff")
		header.Set("Referrer-Policy", "no-referrer")
		header.Set("Cache-Control", "no-cache")
		files.ServeHTTP(w, r)
	})
}

// checkName refuses a request for a different server name. This stops a web
// site that gives its own name the address 127.0.0.1 (DNS rebinding).
func (s *Server) checkName(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !slices.Contains(s.names, r.Host) {
			http.Error(w, "The gateway does not have this name.", http.StatusMisdirectedRequest)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// connect opens a WebSocket and connects it to a host.
func (s *Server) connect(w http.ResponseWriter, r *http.Request) {
	origin := r.Header.Get("Origin")
	if !slices.Contains(s.origins, origin) {
		log.Printf("Refused the web page %q", origin)
		http.Error(w, "The gateway does not permit this web page.", http.StatusForbidden)
		return
	}
	// The check of the origin is above. The one of the library compares less.
	socket, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		Subprotocols: []string{protocol}, InsecureSkipVerify: true})
	if err != nil {
		return // The library sent the answer.
	}
	defer socket.CloseNow()
	if socket.Subprotocol() != protocol {
		socket.Close(websocket.StatusPolicyViolation, "The page and the gateway have different versions.")
		return
	}
	select {
	case s.sessions <- struct{}{}:
		defer func() { <-s.sessions }()
	default:
		socket.Close(closeTooMany, "The gateway has too many sessions.")
		return
	}
	code, reason := s.serve(r.Context(), socket, r.FormValue("host"), r.FormValue("port"))
	socket.Close(code, shorten(reason))
}

// serve moves the data of one session until one side ends it. It returns
// the close code and the reason for the page.
//
// name and port are the host that the page asks for.
func (s *Server) serve(ctx context.Context, socket *websocket.Conn, name, port string) (websocket.StatusCode, string) {
	host, permitted := s.dialer.Find(name, port)
	if !permitted {
		log.Printf("Refused the host %q port %q", name, port)
		return closeNotPermitted, "The gateway does not permit this host."
	}
	connection, err := s.dialer.Dial(ctx, host)
	if err != nil {
		log.Printf("No connection to %s: %v", host, err)
		return closeNoHost, err.Error()
	}
	defer connection.Close()
	// This message tells the page that the host answered.
	state := `{"secure":false}`
	if host.TLS {
		state = `{"secure":true}`
	}
	if err := socket.Write(ctx, websocket.MessageText, []byte(state)); err != nil {
		return websocket.StatusGoingAway, ""
	}
	log.Printf("Connected to %s", host)
	defer log.Printf("Disconnected from %s", host)

	socket.SetReadLimit(maxMessage)
	page := websocket.NetConn(ctx, socket, websocket.MessageBinary)
	pageEnded := make(chan struct{})
	go func() {
		defer close(pageEnded)
		io.Copy(connection, page)
		connection.Close() // This stops the copy below.
	}()
	io.Copy(writerOnly{page}, connection)
	select {
	case <-pageEnded:
		return websocket.StatusNormalClosure, ""
	default:
		return closeHostEnded, "The host ended the connection."
	}
}

// writerOnly hides the other functions of a connection. io.Copy then uses
// its own buffer.
type writerOnly struct{ io.Writer }

// shorten cuts a text to the length that a WebSocket close can have.
func shorten(text string) string {
	if len(text) <= maxReason {
		return text
	}
	cut := maxReason
	for cut > 0 && text[cut]&0xc0 == 0x80 { // Do not divide a UTF-8 character.
		cut--
	}
	return text[:cut]
}
