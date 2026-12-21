// Force-include only in the Windows test build of TailRTC. Winsock imports
// bind through a DLL, so the ELF --wrap=bind mechanism cannot be used here.
#pragma once
#define WIN32_LEAN_AND_MEAN
#include <winsock2.h>
#include <ws2tcpip.h>

static inline int loopback_bind(SOCKET s, const struct sockaddr *addr, int size) {
    if (addr->sa_family != AF_INET || size != (int)sizeof(struct sockaddr_in)) {
        WSASetLastError(WSAEAFNOSUPPORT);
        return SOCKET_ERROR;
    }
    struct sockaddr_in local;
    memcpy(&local, addr, sizeof(local));
    local.sin_addr.s_addr = htonl(INADDR_LOOPBACK);
    return bind(s, (const struct sockaddr *)&local, sizeof(local));
}
#define bind loopback_bind
