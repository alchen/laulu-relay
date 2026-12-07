# syntax=docker/dockerfile:1
FROM golang:1.25-alpine@sha256:1ae0735f00daffa3aaf1363a5184c0d2dc55c78e3db4ec70241cdac97bf84b59 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY main.go ./
RUN CGO_ENABLED=0 go build -mod=readonly -trimpath -o /laulu-relay .

FROM scratch
COPY --from=build /laulu-relay /laulu-relay
COPY LICENSE /LICENSE
USER 65532:65532
ENV RELAY_LISTEN=:8787
EXPOSE 8787
ENTRYPOINT ["/laulu-relay"]
