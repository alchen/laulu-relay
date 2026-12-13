# Laulu Relay

[Laulu](https://laulu.app/) is a native AI chat client for Mac.
**Your models. Your conversations. Your Mac.**

Looking for the Mac app? Find published installers and `SHA256SUMS` under
[GitHub Releases](https://github.com/alchen/laulu-relay/releases). Mac releases
use `mac-v` tags. Download the DMG, not GitHub's source archive. To verify a
release, download both assets into the same directory and run
`shasum -a 256 -c SHA256SUMS` there.

This repository contains the [MIT-licensed](LICENSE) Go relay, not the Laulu
clients. The proprietary Mac app is distributed separately as a release asset;
the relay's MIT license does not apply to the app. Client source is not included.

## What the relay does

The relay connects a Mac and a phone over outbound WebSockets. It forwards
binary frames without decrypting them or queuing them for later delivery.
The endpoints authenticate each other and decide what the phone can do.
Registration lets a Mac open a room; it does not authorize access to chats.

The relay serves no client app. Running your own instance does not change the
relay address used by the distributed Mac app.

## Run locally

Use Go 1.25 or newer. Set `RELAY_REGISTRATION_TOKEN` to a random secret of at
least 32 characters. For a local test in a dedicated shell:

```sh
export RELAY_REGISTRATION_TOKEN="$(openssl rand -hex 32)"
go run .
```

The default address is `127.0.0.1:8787`. Set `RELAY_LISTEN` to change it.
`GET /healthz` returns HTTP 204. Run `go test -race ./...` and `go vet ./...`
to check the relay.

## Docker

With `RELAY_REGISTRATION_TOKEN` exported in the current shell:

```sh
docker build -t laulu-relay .
docker run --rm --cap-drop=ALL --read-only -p 127.0.0.1:8787:8787 \
  -e RELAY_REGISTRATION_TOKEN laulu-relay
```

For a persistent deployment, supply a stable token at runtime from a secret
store or a private environment file outside the checkout. Never bake it into
an image. Share it only with authorized hosts and rotate it if disclosed.

Terminate TLS at a reverse proxy that supports WebSocket upgrades. Do not
expose the plaintext listener to the Internet. Disable proxy logging of room
paths and headers. The relay does not log payloads or room identifiers, but
network operators can observe connection metadata, and a TLS proxy can see
room paths and the registration header.

## Forwarding protocol

A room ID is 128 random bits encoded as 32 lowercase hexadecimal digits. It is
not a pairing secret.

- A host connects to `/v1/host/{room}` with `Authorization: Bearer <token>`.
- A phone connects to `/v1/phone/{room}` without a registration token. The first
  phone claims the waiting host. A missing host gives close code 4004; a
  duplicate waiting host gets 4009.
- Both endpoints receive a `ready` text frame. Only binary frames are forwarded
  after that. Reconnect by opening a new socket.

One process supports up to 128 upgraded connections. Waiting hosts expire after
15 seconds. A matched connection ends after 45 seconds of one-directional
inactivity or six hours total. Frames are limited to 16 KiB. This single-instance
service does not provide tenant isolation or guarantee availability.

See [SECURITY.md](SECURITY.md) for private reporting instructions.
