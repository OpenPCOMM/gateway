# OpenPCOMM gateway

The gateway lets you use
[OpenPCOMM in your browser](https://openpcomm.github.io/terminal/). It is a
small program that you start on your own computer. It connects the web page
to the mainframes (3270) and IBM i systems (5250) that you select, and to no
others. It is available for Windows, macOS and Linux.

Your data goes from your computer to your host. It does not go through a
server of ours.

## Start it

1. Get the file for your computer from the
   [releases](https://github.com/OpenPCOMM/gateway/releases) and open it.
2. Start `openpcomm-gateway`. Type the name of your host when it asks.
3. Open <http://127.0.0.1:8023>, or the
   [public page](https://openpcomm.github.io/terminal/).

To try the newest changes, get the
[latest build](https://github.com/OpenPCOMM/gateway/releases/tag/latest-build).
It can have errors.

The files have no signature at this time, so Windows and macOS show a
warning the first time.

For encryption, other ports and all options, refer to
[Gateway details](DETAILS.md).

For a program without a browser, get
[OpenPCOMM for your computer](https://github.com/OpenPCOMM/PCOMM).

OpenPCOMM is not an IBM product. IBM is a trademark of International
Business Machines Corporation.

## License

The gateway is available under the [AGPL-3.0-only](LICENSE) license. A
[commercial license](COMMERCIAL.md) is also available.
