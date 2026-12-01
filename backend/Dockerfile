FROM golang:1.26 AS build
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY cmd/ ./cmd/
COPY internal/ ./internal/
RUN CGO_ENABLED=0 go build -trimpath -o /out/redb ./cmd/api

FROM alpine:3.23
WORKDIR /app
COPY --from=build /out/redb /usr/local/bin/redb
ENTRYPOINT ["/usr/local/bin/redb"]
