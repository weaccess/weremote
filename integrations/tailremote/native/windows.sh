#!/bin/sh
# Invoked in the mingw stage with /src mounted from the native build.
set -eu
source_dir="/src/.build/src-$(cat /src/integrations/tailremote/revision)/tailrtc"
adapter=/src/integrations/tailremote/native
cc=x86_64-w64-mingw32-gcc
cmake -S "$source_dir" -B /rtc -DCMAKE_SYSTEM_NAME=Windows -DCMAKE_C_COMPILER="$cc" \
    -DCMAKE_BUILD_TYPE=Release -DTAILRTC_BUILD_TESTS=OFF -DTAILRTC_CRYPTO_BACKEND=openssl \
    -DSSL_EAY=/crypto/libssl.a -DLIB_EAY=/crypto/libcrypto.a \
    -DOPENSSL_INCLUDE_DIR=/crypto/include \
    -DCMAKE_C_FLAGS="-include $adapter/loopback_windows.h -D_WIN32_WINNT=0x0A00"
cmake --build /rtc --parallel 4
mkdir -p /package
"$cc" -std=gnu11 -Os -static -s -I"$source_dir/include" "$adapter/probe.c" \
    /rtc/libtailrtc.a /crypto/libssl.a /crypto/libcrypto.a \
    -lws2_32 -lbcrypt -lcrypt32 -lgdi32 -ladvapi32 -luser32 -o /package/probe.exe
cp /crypto/LICENSE.txt /package/OPENSSL-LICENSE.txt
cp /src/.build/TAILREMOTE-LICENSE /package/TAILREMOTE-LICENSE.txt
cp -r /src/.build/pattern /package/
