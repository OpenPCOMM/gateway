// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"io"
	"strings"
	"testing"
)

func TestParseHost(t *testing.T) {
	correct := map[string]string{
		"Mainframe.example.com":  "mainframe.example.com:23",
		"ibmi.example.com:2323":  "ibmi.example.com:2323",
		"tls://host.example.com": "tls://host.example.com:992",
		"tls://host:1992":        "tls://host:1992",
		"[2001:db8::1]:23":       "[2001:db8::1]:23",
		"[2001:db8::1]":          "[2001:db8::1]:23",
		"2001:db8::1":            "[2001:db8::1]:23",
	}
	for text, want := range correct {
		if host, err := ParseHost(text); err != nil || host.String() != want {
			t.Errorf("%q: %v, %v", text, host, err)
		}
	}
	for _, text := range []string{"", ":23", "host:0", "host:65536", "host:telnet", "http://host", "user@host", "*", "a:b:c"} {
		if host, err := ParseHost(text); err == nil {
			t.Errorf("%q gives %v", text, host)
		}
	}
}

func TestReadOptions(t *testing.T) {
	got, err := readOptions([]string{"-port", "9000", "-page", "https://intranet.example.com:8443", "host"}, io.Discard)
	if err != nil || got.port != 9000 || len(got.hosts) != 1 || len(got.origins) != 2 {
		t.Errorf("%+v, %v", got, err)
	}
	for _, page := range []string{"example.com", "https://example.com/", "https://example.com/path", "*"} {
		if _, err := readOptions([]string{"-page", page, "host"}, io.Discard); err == nil {
			t.Errorf("the page %q is accepted", page)
		}
	}
}

func TestAskHostsRepeatsAfterAnError(t *testing.T) {
	hosts, err := askHosts(strings.NewReader("host:0\n\none two:24\n"), io.Discard)
	if err != nil || len(hosts) != 2 || hosts[1].Port != 24 {
		t.Errorf("%v, %v", hosts, err)
	}
	if _, err := askHosts(strings.NewReader(""), io.Discard); err == nil {
		t.Error("no host is accepted")
	}
}
