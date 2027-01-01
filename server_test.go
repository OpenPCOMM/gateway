// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"bytes"
	"context"
	"encoding/pem"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/coder/websocket"
)

// startGateway starts a gateway for a test. It returns its address.
func startGateway(t testing.TB, dialer *Dialer) string {
	t.Helper()
	web := httptest.NewUnstartedServer(nil)
	address := web.Listener.Addr().String()
	server, err := NewServer(address, dialer, []string{publicPage})
	if err != nil {
		t.Fatal(err)
	}
	web.Config.Handler = server.Handler(fstest.MapFS{"index.html": {Data: []byte("page")}})
	web.Start()
	t.Cleanup(web.Close)
	return address
}

// echo sends the data of a connection back, and ends after the byte 0.
func echo(connection net.Conn) {
	defer connection.Close()
	buffer := make([]byte, 4096)
	for {
		count, err := connection.Read(buffer)
		if err != nil || bytes.IndexByte(buffer[:count], 0) >= 0 {
			return
		}
		connection.Write(buffer[:count])
	}
}

// startHost starts a host that uses echo.
func startHost(t testing.TB) Host {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	go func() {
		for {
			connection, err := listener.Accept()
			if err != nil {
				return
			}
			go echo(connection)
		}
	}()
	return hostAt(listener.Addr().String())
}

// hostAt returns the host for an address.
func hostAt(address string) Host {
	host, err := ParseHost(address)
	if err != nil {
		panic(err)
	}
	return host
}

// dial opens a WebSocket to the gateway as a page does.
func dial(t testing.TB, gateway, origin string, host Host) (*websocket.Conn, *http.Response, error) {
	t.Helper()
	address := "ws://" + gateway + "/connect?" + url.Values{
		"host": {host.Name}, "port": {strings.TrimPrefix(Host{Port: host.Port}.String(), ":")}}.Encode()
	return websocket.Dial(context.Background(), address, &websocket.DialOptions{
		Subprotocols: []string{protocol}, HTTPHeader: http.Header{"Origin": {origin}}})
}

// read returns the next message as text.
func read(t testing.TB, socket *websocket.Conn) (string, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, data, err := socket.Read(ctx)
	return string(data), err
}

func TestSessionMovesDataAndReportsTheEnd(t *testing.T) {
	host := startHost(t)
	gateway := startGateway(t, &Dialer{Hosts: []Host{host}})
	for _, origin := range []string{publicPage, "http://" + gateway} {
		socket, _, err := dial(t, gateway, origin, host)
		if err != nil {
			t.Fatal(err)
		}
		if state, err := read(t, socket); state != `{"secure":false}` {
			t.Fatal(state, err)
		}
		ctx := context.Background()
		socket.Write(ctx, websocket.MessageBinary, []byte{255, 253, 24})
		if data, err := read(t, socket); data != "\xff\xfd\x18" {
			t.Fatalf("%q %v", data, err)
		}
		socket.Write(ctx, websocket.MessageBinary, []byte{0})
		if _, err := read(t, socket); websocket.CloseStatus(err) != closeHostEnded {
			t.Fatal(err)
		}
	}
}

func TestOtherPagesCannotConnect(t *testing.T) {
	host := startHost(t)
	gateway := startGateway(t, &Dialer{Hosts: []Host{host}})
	for _, origin := range []string{"", "null", "https://example.com", "http://openpcomm.github.io",
		publicPage + ".example.com", "http://127.0.0.1:1"} {
		if _, response, err := dial(t, gateway, origin, host); err == nil || response.StatusCode != http.StatusForbidden {
			t.Errorf("origin %q: %v", origin, err)
		}
	}
}

func TestOtherHostsAreNotPermitted(t *testing.T) {
	host := startHost(t)
	gateway := startGateway(t, &Dialer{Hosts: []Host{host}})
	for _, other := range []Host{{Name: host.Name, Port: 1}, {Name: "localhost", Port: host.Port}, {}} {
		socket, _, err := dial(t, gateway, publicPage, other)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := read(t, socket); websocket.CloseStatus(err) != closeNotPermitted {
			t.Errorf("host %v: %v", other, err)
		}
	}
}

func TestOtherServerNamesAreRefused(t *testing.T) {
	gateway := startGateway(t, &Dialer{})
	_, port, _ := net.SplitHostPort(gateway)
	get := func(name string) int {
		request, _ := http.NewRequest("GET", "http://"+gateway+"/", nil)
		request.Host = name
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		io.Copy(io.Discard, response.Body)
		if response.StatusCode == http.StatusOK && response.Header.Get("Content-Security-Policy") == "" {
			t.Error("the page has no security policy")
		}
		return response.StatusCode
	}
	for name, status := range map[string]int{gateway: 200, "localhost:" + port: 200, "attacker.example:" + port: 421, "127.0.0.1": 421} {
		if got := get(name); got != status {
			t.Errorf("name %q: %d", name, got)
		}
	}
}

func TestTLSHostNeedsATrustedCertificate(t *testing.T) {
	web := httptest.NewTLSServer(nil) // Only its certificate and its TLS are necessary.
	defer web.Close()
	host := hostAt("tls://" + web.Listener.Addr().String())
	path := filepath.Join(t.TempDir(), "ca.pem")
	os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: web.Certificate().Raw}), 0o600)
	roots, err := LoadRoots(path)
	if err != nil {
		t.Fatal(err)
	}

	socket, _, err := dial(t, startGateway(t, &Dialer{Hosts: []Host{host}, Roots: roots}), publicPage, host)
	if err != nil {
		t.Fatal(err)
	}
	if state, err := read(t, socket); state != `{"secure":true}` {
		t.Fatal(state, err)
	}
	socket.CloseNow()

	socket, _, err = dial(t, startGateway(t, &Dialer{Hosts: []Host{host}}), publicPage, host)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := read(t, socket); websocket.CloseStatus(err) != closeNoHost || !strings.Contains(err.Error(), "certificate") {
		t.Fatal(err)
	}
}

func TestShortenKeepsFullCharacters(t *testing.T) {
	text := shorten(strings.Repeat("é", 100))
	if len(text) != 122 || !strings.HasSuffix(text, "é") {
		t.Errorf("%d bytes", len(text))
	}
}

// BenchmarkSession measures the time for a screen of 4 KiB to the host and back.
func BenchmarkSession(b *testing.B) {
	log.SetOutput(io.Discard)
	host := startHost(b)
	socket, _, err := dial(b, startGateway(b, &Dialer{Hosts: []Host{host}}), publicPage, host)
	if err != nil {
		b.Fatal(err)
	}
	read(b, socket)
	screen := bytes.Repeat([]byte{0x40}, 4096)
	for b.Loop() {
		socket.Write(context.Background(), websocket.MessageBinary, screen)
		for got := 0; got < len(screen); {
			_, data, err := socket.Read(context.Background())
			if err != nil {
				b.Fatal(err)
			}
			got += len(data)
		}
	}
}
