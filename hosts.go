// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"
)

// connectTimeout is the longest time to wait for a host.
const connectTimeout = 10 * time.Second

// Host is a host that the user permits.
type Host struct {
	Name string // The name or the address, in lowercase.
	Port int
	TLS  bool // True to encrypt the connection from the gateway to the host.
}

// ParseHost reads a host from the command line: NAME, NAME:PORT or
// tls://NAME:PORT. The usual port is 23, or 992 with TLS. An IPv6 address
// with a port needs brackets.
//
// text is the host as the user typed it.
func ParseHost(text string) (Host, error) {
	rest, secure := strings.CutPrefix(text, "tls://")
	host := Host{Port: 23, TLS: secure}
	if secure {
		host.Port = 992
	}
	name := rest
	if address, port, err := net.SplitHostPort(rest); err == nil {
		name = address
		if host.Port, err = strconv.Atoi(port); err != nil || host.Port < 1 || host.Port > 65535 {
			return Host{}, fmt.Errorf("%q has an incorrect port", text)
		}
	} else if strings.HasPrefix(rest, "[") && strings.HasSuffix(rest, "]") {
		name = rest[1 : len(rest)-1]
	}
	if name == "" || strings.ContainsAny(name, "/*@[] ") || (strings.Contains(name, ":") && net.ParseIP(name) == nil) {
		return Host{}, fmt.Errorf("%q is not a host. Use NAME, NAME:PORT or tls://NAME:PORT", text)
	}
	host.Name = strings.ToLower(name)
	return host, nil
}

// String returns the host as the user types it.
func (h Host) String() string {
	address := net.JoinHostPort(h.Name, strconv.Itoa(h.Port))
	if h.TLS {
		return "tls://" + address
	}
	return address
}

// Dialer opens the connections to the permitted hosts.
type Dialer struct {
	Hosts []Host
	Roots *x509.CertPool // The trusted certificates. Nil for those of the system.
}

// Find returns the permitted host for a request of the page.
//
// name and port are the values from the page.
func (d *Dialer) Find(name, port string) (Host, bool) {
	for _, host := range d.Hosts {
		if strings.EqualFold(host.Name, strings.Trim(name, "[]")) && strconv.Itoa(host.Port) == port {
			return host, true
		}
	}
	return Host{}, false
}

// Dial connects to a host. With TLS, it also examines the certificate.
//
// ctx stops the work. host is a result of Find.
func (d *Dialer) Dial(ctx context.Context, host Host) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, connectTimeout)
	defer cancel()
	address := net.JoinHostPort(host.Name, strconv.Itoa(host.Port))
	if host.TLS {
		dialer := tls.Dialer{Config: &tls.Config{RootCAs: d.Roots}}
		return dialer.DialContext(ctx, "tcp", address)
	}
	var dialer net.Dialer
	return dialer.DialContext(ctx, "tcp", address)
}

// LoadRoots returns the certificates of the system and those of a PEM file.
//
// path is the PEM file.
func LoadRoots(path string) (*x509.CertPool, error) {
	pem, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	roots, err := x509.SystemCertPool()
	if err != nil {
		roots = x509.NewCertPool()
	}
	if !roots.AppendCertsFromPEM(pem) {
		return nil, fmt.Errorf("%s has no certificate in the PEM format", path)
	}
	return roots, nil
}
