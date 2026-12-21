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

# Optional cross compilation for the foreground Windows x64 test agent.
FROM golang:1.26-bookworm AS mingw
RUN apt-get update && apt-get install -y --no-install-recommends \
    gcc-mingw-w64-x86-64-win32 cmake zip && rm -rf /var/lib/apt/lists/*
WORKDIR /crypto
RUN --mount=type=secret,id=build_ca,target=/etc/ssl/certs/ca-certificates.crt \
    curl -fsSL --retry 3 https://deb.debian.org/debian/pool/main/o/openssl/openssl_3.5.10.orig.tar.gz -o openssl.tar.gz && \
    echo '809c73022dfbda5dc7c6c6908cb838d59cbbace61c02f4e6b5cbf0b3c456ca03  openssl.tar.gz' | sha256sum -c - && \
    tar -xzf openssl.tar.gz --strip-components=1 && rm openssl.tar.gz && \
    ./Configure mingw64 --cross-compile-prefix=x86_64-w64-mingw32- no-shared no-module no-tests no-autoload-config no-apps && \
    make -s -j4 build_libs

FROM mingw AS windows-native
RUN --mount=from=build,source=/src,target=/src sh /src/integrations/tailremote/native/windows.sh

FROM build AS windows-go
RUN CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o /WeRemote-Mire.exe ./cmd/mire

FROM scratch AS windows
COPY --from=windows-native /package/ /
COPY --from=windows-go /WeRemote-Mire.exe /

FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends libssl3 \
    && rm -rf /var/lib/apt/lists/*
WORKDIR /app
COPY --from=build /src/.build/weremote /src/.build/probe /src/.build/codec.js /src/.build/TAILREMOTE-LICENSE ./
COPY --from=build /src/.build/pattern/ ./pattern/
USER 10001:10001
ENTRYPOINT ["/app/weremote"]
CMD ["compose"]
