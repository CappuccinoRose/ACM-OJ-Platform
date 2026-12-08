FROM golang:1.22-alpine AS build

WORKDIR /src
COPY go.mod ./
COPY . .
RUN CGO_ENABLED=0 go build -o /out/oj-gateway ./cmd/oj-gateway

FROM alpine:3.20
RUN adduser -D -H -u 10001 oj
USER 10001
COPY --from=build /out/oj-gateway /usr/local/bin/oj-gateway
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/oj-gateway"]
