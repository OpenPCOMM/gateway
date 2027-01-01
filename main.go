// SPDX-License-Identifier: AGPL-3.0-only

// The OpenPCOMM gateway connects the web page of OpenPCOMM to hosts, because
// a browser cannot open a Telnet connection. Refer to DETAILS.md.
package main

import (
	"bufio"
	"embed"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// publicPage is the web page that the project publishes.
const publicPage = "https://openpcomm.github.io"

// version is the version of the release. tools/build.sh sets it.
var version = "development"

// embedded has the files of the web page. tools/get-page.sh puts them there.
//
//go:embed all:page
var embedded embed.FS

const usage = `OpenPCOMM gateway %s

  openpcomm-gateway [OPTIONS] HOST...

A HOST is NAME, NAME:PORT or tls://NAME:PORT. The page can connect only to
these hosts. The usual port is 23, or 992 with TLS.

Options:
`

// options are the values of the command line.
type options struct {
	port    int
	roots   string
	origins []string
	hosts   []Host
}

// readOptions reads the command line.
//
// arguments do not include the name of the program. output gets the help.
func readOptions(arguments []string, output io.Writer) (options, error) {
	out := options{origins: []string{publicPage}}
	flags := flag.NewFlagSet("openpcomm-gateway", flag.ContinueOnError)
	flags.SetOutput(output)
	flags.Usage = func() {
		fmt.Fprintf(output, usage, version)
		flags.PrintDefaults()
	}
	flags.IntVar(&out.port, "port", 8023, "the local `PORT` that the page connects to")
	flags.StringVar(&out.roots, "ca", "", "a PEM `FILE` with more certificates to trust for TLS hosts")
	flags.Func("page", "the `ORIGIN` of a different web page that can use the gateway, for example https://example.com",
		func(text string) error {
			origin, err := url.Parse(text)
			if err != nil || origin.Host == "" || origin.Scheme+"://"+origin.Host != text {
				return errors.New("use the form https://NAME, without a path")
			}
			out.origins = append(out.origins, text)
			return nil
		})
	if err := flags.Parse(arguments); err != nil {
		return options{}, err
	}
	var err error
	out.hosts, err = parseHosts(flags.Args())
	return out, err
}

// parseHosts reads each host of a list.
func parseHosts(texts []string) ([]Host, error) {
	var hosts []Host
	for _, text := range texts {
		host, err := ParseHost(text)
		if err != nil {
			return nil, err
		}
		hosts = append(hosts, host)
	}
	return hosts, nil
}

// askHosts asks for the hosts until the user types a correct list. A user
// who starts the program with the mouse cannot give a command line.
//
// input and output are the console.
func askHosts(input io.Reader, output io.Writer) ([]Host, error) {
	lines := bufio.NewScanner(input)
	for {
		fmt.Fprint(output, "Type the hosts that the page can connect to, with spaces between them.\n"+
			"Examples: mainframe.example.com  ibmi.example.com:23  tls://host.example.com\n> ")
		if !lines.Scan() {
			return nil, errors.New("no host")
		}
		hosts, err := parseHosts(strings.Fields(lines.Text()))
		if err != nil {
			fmt.Fprintln(output, err)
		} else if len(hosts) > 0 {
			return hosts, nil
		}
	}
}

// run starts the gateway. It returns only after an error.
func run() error {
	options, err := readOptions(os.Args[1:], os.Stderr)
	if err != nil {
		return err
	}
	if len(options.hosts) == 0 {
		if options.hosts, err = askHosts(os.Stdin, os.Stdout); err != nil {
			return err
		}
	}
	dialer := &Dialer{Hosts: options.hosts}
	if options.roots != "" {
		if dialer.Roots, err = LoadRoots(options.roots); err != nil {
			return err
		}
	}
	// Only programs on this computer can connect to this address.
	address := net.JoinHostPort("127.0.0.1", strconv.Itoa(options.port))
	server, err := NewServer(address, dialer, options.origins)
	if err != nil {
		return err
	}
	page, err := fs.Sub(embedded, "page")
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return err
	}
	fmt.Printf("OpenPCOMM gateway %s\n\nThe page can connect to:\n", version)
	for _, host := range options.hosts {
		fmt.Printf("  %s\n", host)
	}
	fmt.Printf("\nOpen http://%s in your browser. Close this window to stop.\n\n", address)
	web := http.Server{Handler: server.Handler(page), ReadHeaderTimeout: 10 * time.Second}
	return web.Serve(listener)
}

func main() {
	if err := run(); err != nil && !errors.Is(err, flag.ErrHelp) {
		log.Fatal(err)
	}
}
