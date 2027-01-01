# Gateway details

## Select a file

| Computer | File name contains |
| --- | --- |
| Windows, Intel or AMD | `windows-amd64` |
| Windows, ARM | `windows-arm64` |
| Mac, Apple silicon | `macos-arm64` |
| Mac, Intel | `macos-amd64` |
| Linux, Intel or AMD | `linux-amd64` |
| Linux, ARM | `linux-arm64` |

`SHA256SUMS` has the checksums of the files.

## Command

    openpcomm-gateway [OPTIONS] HOST...

Without a host, the program asks for one.

| Host | Connection |
| --- | --- |
| `mainframe.example.com` | Telnet, port 23 |
| `ibmi.example.com:2323` | Telnet, a different port |
| `tls://host.example.com` | Telnet with TLS, port 992 |
| `tls://host.example.com:1992` | Telnet with TLS, a different port |

| Option | Function |
| --- | --- |
| `-port PORT` | The local port. The usual port is 8023. Set the same port in `More settings` on the public page |
| `-ca FILE` | More certificates to trust, in a PEM file. Use it if your company signs its own certificates |
| `-page ORIGIN` | A different web page that can use the gateway, for example `https://example.com` |

With TLS, the gateway examines the certificate and the name of the host.
You cannot stop this check. TLS 1.2 or later is necessary.

The TLS connection must start immediately. The gateway does not do the
Telnet option START_TLS.

## Security

Telnet without TLS sends your password without encryption. Use `tls://` if
your host can.

| Risk | Protection |
| --- | --- |
| A different computer uses the gateway | The gateway listens only on 127.0.0.1 |
| A different web site uses the gateway | The gateway examines the `Origin` of each connection. It permits only its own page, <https://openpcomm.github.io> and the pages in `-page` |
| A web site gives its name the address 127.0.0.1 (DNS rebinding) | The gateway refuses each request with a different server name |
| The page connects to a different system in your network | The gateway connects only to the hosts and ports in the command |
| A person reads your data in the log | The log has the names of hosts and the times, and no session data |

The gateway does not ask for a password. Programs and other users on the
same computer can use it to connect to the permitted hosts. They must
still sign on to the host.

The connection between the browser and the gateway stays in the computer
and has no encryption.

## Build it

You need Go (the version in `go.mod`), `curl`, `unzip` and `zip`.

    tools/get-page.sh
    go test ./...
    tools/build.sh

The packages are in the directory `out`. To use a page that you built, give
its directory: `tools/get-page.sh ../PCOMM/build/web/page`.

| File | Contents |
| --- | --- |
| `hosts.go` | The permitted hosts, and the connections to them |
| `server.go` | The web page, the security checks and the WebSocket |
| `main.go` | The command line and the start |

The [documentation of the web page](https://github.com/OpenPCOMM/PCOMM/blob/main/docs/web.md#protocol-of-the-gateway)
describes the protocol.

`go test -bench .` measures the time for 4 KiB to a local host and back.
The result of January 2027 was approximately 0.03 ms.

## Release

1. If there is a new page, change `page-version.txt` and
   `page-sha256.txt`. The checksum is in the release of the page.
2. Change the number in `VERSION`. After the merge, CI makes the release.

## The latest build

`latest.yml` replaces the files of the pre-release
[latest-build](https://github.com/OpenPCOMM/gateway/releases/tag/latest-build)
after each commit on `main`, and one time each day. The files have the
newest web page of PCOMM, and not the page in `page-version.txt`. To make
them on your computer:

    tools/get-page.sh --latest
    tools/build.sh latest

The workflow uses the
[latest-build action of PCOMM](https://github.com/OpenPCOMM/PCOMM/tree/main/.github/actions/latest-build).
The text of the release is `.github/latest-build.md`.
