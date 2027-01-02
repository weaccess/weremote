// Local test endpoint. There are no screen capture or input injection APIs here.
#include "tailrtc.h"
#include <stdatomic.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#ifdef _WIN32
#include <windows.h>
#include <fcntl.h>
#include <io.h>
#else
#include <arpa/inet.h>
#include <errno.h>
#include <unistd.h>

// TailRTC normally binds to a wildcard. Restrict its test executable to IPv4
// loopback via the linker's --wrap=bind, leaving the upstream library intact.
int __real_bind(int fd, const struct sockaddr *addr, socklen_t len);
int __wrap_bind(int fd, const struct sockaddr *addr, socklen_t len) {
    if (addr->sa_family != AF_INET || len != sizeof(struct sockaddr_in)) {
        errno = EAFNOSUPPORT;
        return -1;
    }
    struct sockaddr_in local;
    memcpy(&local, addr, sizeof(local));
    local.sin_addr.s_addr = htonl(INADDR_LOOPBACK);
    return __real_bind(fd, (const struct sockaddr *)&local, sizeof(local));
}

#endif

static atomic_bool ping, send_audio;
// Test-only replies travel over the same ordered channel as the native host.
// The pattern generator never reads or writes an operating system clipboard.
static atomic_int tool;
static atomic_int quality_request;
enum { REPORT = 1, AUTOMATIC, NATIVE, ECONOMY };
static const char *profiles[] = {"wr:quality:auto", "wr:quality:native", "wr:quality:eco"};
static int test_tools;
enum { WRITE, READ, COPY };
static const char *replies[] = {"wr:written", "wr:text:Texte reçu", "wr:copied:Sélection distante"};

static void message(void *unused, const uint8_t *data, size_t size) {
    (void)unused;
    if (test_tools) {
        if (size == 7 && !memcmp(data,"wr:list",7)) atomic_store(&quality_request, REPORT);
        for (int i = AUTOMATIC; i <= ECONOMY; i++) {
            const char *cmd = profiles[i - AUTOMATIC];
            if (size == strlen(cmd) && !memcmp(data, cmd, size)) atomic_store(&quality_request, i);
        }
        if (size == 10 && !memcmp(data,"wr:audio:1",10)) atomic_store(&send_audio, 1);
        if (size == 10 && !memcmp(data,"wr:audio:0",10)) atomic_store(&send_audio, 0);
        if (size >= 9 && !memcmp(data,"wr:write:",9)) atomic_store(&tool, WRITE + 1);
        if (size == 7 && !memcmp(data,"wr:read",7)) atomic_store(&tool, READ + 1);
        if (size == 7 && !memcmp(data,"wr:copy",7)) atomic_store(&tool, COPY + 1);
    }
    if (size == 4 && !memcmp(data, "ping", 4)) atomic_store(&ping, 1);
}

int main(void) {
#ifdef _WIN32
    // Preserve SDP CRLF and byte counts across the process pipes.
    if (_setmode(_fileno(stdin), _O_BINARY) < 0 ||
        _setmode(_fileno(stdout), _O_BINARY) < 0) return 1;
#endif
    char offer[65536] = {0}, answer[65536] = {0};
    size_t len = fread(offer, 1, sizeof(offer), stdin);
    if (!len || len == sizeof(offer) || strlen(offer) != len) return 1;

    const char *ip = "127.0.0.1";
    test_tools = getenv("WEREMOTE_CONTROL_TEST") != NULL;
    tailrtc_config_t cfg = {.mtu = 1200, .on_datachannel_message = message};
    tailrtc_t *rtc = tailrtc_create(&cfg);
    if (!rtc) return 1;
    tailrtc_set_preferred_codec(rtc, "H265");
    if (tailrtc_handle_offer(rtc, offer, &ip, 1, answer, sizeof(answer))) {
        tailrtc_destroy(rtc);
        return 2;
    }
    // Use the answer, not the preference: TailRTC selects AVC on H.264-only offers.
    tailrtc_stats_t stats = {0};
    tailrtc_get_stats(rtc, &stats);
    int hevc = stats.negotiated_codec == TAILRTC_CODEC_H265;
    if (hevc && stats.negotiated_h265_profile_id > 1) goto invalid_pattern;
    // A three-second loop of independent Annex B keyframes.
    enum { COUNT = 30 };
    static uint8_t pattern[COUNT+1][128 * 1024];
    size_t sizes[COUNT+1];
    int quality = strstr(offer, "a=x-weremote-video:native ") ? NATIVE :
                  strstr(offer, "a=x-weremote-video:auto ") ? AUTOMATIC : ECONOMY;
    for (unsigned i = 0; i < COUNT + (test_tools ? 1u : 0u); i++) {
        char path[32];
        if (i == COUNT) snprintf(path, sizeof(path), "pattern/eco.%s", hevc ? "h265" : "h264");
        else snprintf(path, sizeof(path), "pattern/%02u.%s", i, hevc ? "h265" : "h264");
        FILE *file = fopen(path, "rb");
        if (!file) goto invalid_pattern;
        sizes[i] = fread(pattern[i], 1, sizeof(pattern[i]), file);
        fclose(file);
        if (!sizes[i] || sizes[i] == sizeof(pattern[i])) goto invalid_pattern;
    }
    printf("%zu\n%s", strlen(answer), answer);
    fflush(stdout);
    // Independent safety limit if the parent exits unexpectedly.
    const unsigned frame_limit = getenv("WEREMOTE_LONG_TEST") ? 900 : 650;
    for (unsigned i = 1; i <= frame_limit; i++) {
        if (atomic_exchange(&ping, 0)) tailrtc_send_datachannel(rtc, "pong", 4);
        int reply = atomic_exchange(&tool, 0);
        if (reply) tailrtc_send_datachannel(rtc, replies[reply-1], strlen(replies[reply-1]));
        int change = atomic_exchange(&quality_request, 0);
        if (change) {
            if (change != REPORT) quality = change;
            const char *ack = profiles[quality - AUTOMATIC];
            tailrtc_send_datachannel(rtc, ack, strlen(ack));
        }
        unsigned index = test_tools && quality == ECONOMY ? COUNT : (i - 1) % COUNT;
        tailrtc_video_frame_t frame = {
            .codec = stats.negotiated_codec, .data = pattern[index], .len = sizes[index],
            .is_keyframe = 1, .rtp_timestamp_90khz = 9000 * i
        };
        tailrtc_send_video_frame_ex(rtc, &frame);
        // Five 20 ms frames of Opus silence per video frame. Only start
        // after the viewer asks for audio. No audio device is opened.
        for (unsigned j = 0; j < 5; j++) {
            if (stats.audio_enabled && atomic_load(&send_audio)) {
                static const uint8_t silence[] = {0xf8, 0xff, 0xfe};
                tailrtc_send_audio_packet(rtc, silence, sizeof(silence), 4800 * i + 960 * j);
            }
#ifdef _WIN32
            Sleep(20);
#else
            usleep(20000);
#endif
        }
    }
    tailrtc_destroy(rtc);
    return 0;

invalid_pattern:
    tailrtc_destroy(rtc);
    return 3;
}
