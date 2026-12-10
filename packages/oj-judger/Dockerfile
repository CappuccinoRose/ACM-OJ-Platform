FROM golang:1.22-alpine AS build

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/oj-judger ./cmd/oj-judger

FROM alpine:3.20
RUN adduser -D -H -u 10001 oj
USER 10001
COPY --from=build /out/oj-judger /usr/local/bin/oj-judger
ENTRYPOINT ["/usr/local/bin/oj-judger"]
