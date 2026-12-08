FROM golang:1.22-alpine AS build

WORKDIR /src
COPY go.mod ./
COPY . .
RUN go mod tidy && CGO_ENABLED=0 go build -o /out/oj-server ./cmd/oj-server

FROM alpine:3.20
RUN adduser -D -H -u 10001 oj
USER 10001
COPY --from=build /out/oj-server /usr/local/bin/oj-server
EXPOSE 8081
ENTRYPOINT ["/usr/local/bin/oj-server"]
