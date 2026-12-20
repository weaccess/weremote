FROM golang:1.26-bookworm AS build
WORKDIR /src
RUN apt-get update && apt-get install -y --no-install-recommends \
    cmake ffmpeg libssl-dev && rm -rf /var/lib/apt/lists/*

COPY go.mod go.sum ./
RUN --mount=type=secret,id=build_ca,target=/etc/ssl/certs/ca-certificates.crt go mod download && go mod verify

# Fetch the public upstream directly at the same commit as the WeAccess mirror.
COPY Makefile ./
COPY integrations/tailremote/ integrations/tailremote/
RUN --mount=type=secret,id=build_ca,target=/etc/ssl/certs/ca-certificates.crt make native TAILREMOTE_REPO=https://github.com/LewisOrton/tailremote.git
COPY . .
RUN go build -trimpath -o .build/weremote ./cmd/weremote

FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends libssl3 \
    && rm -rf /var/lib/apt/lists/*
WORKDIR /app
COPY --from=build /src/.build/weremote /src/.build/probe /src/.build/codec.js /src/.build/TAILREMOTE-LICENSE ./
COPY --from=build /src/.build/pattern/ ./pattern/
USER 10001:10001
ENTRYPOINT ["/app/weremote"]
CMD ["compose"]
