ARG GOLANG_VERSION=1.27-alpine
ARG ALPINE_VERSION=3.24
ARG GOLANGCI_VERSION=v2.14-alpine

FROM golang:${GOLANG_VERSION} AS build

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY main.go VERSION ./
COPY internal ./internal

RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/bucket-backup .

FROM build AS unit_tests

CMD ["go", "test", "-v", "-count=1", "./..."]

FROM golangci/golangci-lint:${GOLANGCI_VERSION} AS linter

WORKDIR /src

COPY . .

CMD ["golangci-lint", "run"]

FROM alpine:${ALPINE_VERSION} AS cli

# root, like the image 2.x: the mounted backups are often readable by root only
RUN apk add --no-cache ca-certificates && \
    ln -s /usr/bin/bucket-backup /entrypoint.sh

COPY --from=build /out/bucket-backup /usr/bin/bucket-backup
COPY manifest.json /

ENTRYPOINT ["/usr/bin/bucket-backup"]
