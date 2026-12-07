# Laulu relay

A single-instance WebSocket rendezvous for Laulu's connection pilot. It serves no client app, does not decrypt frames, and does not queue them for later delivery. Go 1.25 or newer is required.

Set `RELAY_REGISTRATION_TOKEN` to a randomly generated secret (at least 32 characters) and run `go run .`. The server binds to `127.0.0.1:8787` unless `RELAY_LISTEN` is set. For a phone on cellular, put it behind a TLS reverse proxy that supports WebSocket upgrades. Do not expose the plaintext listener to the Internet. Disable access logging of rendezvous paths and headers at the proxy. Give the token only to invited hosts and rotate it if shared accidentally.

## Container

Build with `docker build -t laulu-relay:owl-pilot .`. The container listens on
port 8787. Pass `RELAY_REGISTRATION_TOKEN` at runtime from a private env file;
never pass it as a build argument. Bind the published port to loopback or a
private network address and terminate public TLS at the reverse proxy.

## Forwarding protocol

A registered host connects to `/v1/host/{room}` with an `Authorization: Bearer ...` header. The phone connects to `/v1/phone/{room}` without credentials. A room is a randomly generated 128-bit ID encoded as 32 lowercase hex digits, not the pairing secret. The server sends both sides the text frame `ready` and forwards only binary frames afterward. The first phone claims the waiting host. Without a waiting host it receives close code 4004; a duplicate waiting host receives 4009. Reconnect by dialing again. Endpoints, not this relay, authenticate each other and determine permissions.

Waiting hosts are dropped after 15 seconds; matched sockets close on a 45-second one-direction idle timeout or a six-hour lifetime. Frames are limited to 16 KiB with bounded writes and the server caps upgraded clients at 128. This pilot does not guarantee availability or offer tenant isolation. Network peers and proxies can observe IP addresses, route identifiers, timing and frame sizes. The relay does not write payloads or route identifiers to logs.

`GET /healthz` returns 204. Run `go test -race ./...` for the socket integration tests.
