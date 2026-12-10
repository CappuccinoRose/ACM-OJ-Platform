FROM alpine:3.20

RUN apk add --no-cache openjdk17-jdk
RUN mkdir -p /workspace && chmod 0555 /workspace && chmod 1777 /tmp

ENV HOME=/tmp \
    TMPDIR=/tmp \
    PYTHONPYCACHEPREFIX=/tmp/pycache \
    PYTHONDONTWRITEBYTECODE=1 \
    PYTHONUNBUFFERED=1 \
    GOCACHE=/tmp/go-cache \
    GOPATH=/tmp/go \
    GO111MODULE=off \
    GOTOOLCHAIN=local \
    CGO_ENABLED=0

USER 65534:65534
WORKDIR /workspace
CMD ["/bin/sh"]
