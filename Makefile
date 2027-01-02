SHELL := /bin/sh
REV := $(shell cat integrations/tailremote/revision)
BUILD := .build
SRC := $(BUILD)/src-$(REV)
RTC := $(BUILD)/rtc-$(REV)
TAILREMOTE_REPO ?= https://github.com/weaccess/tailremote.git
export TAILREMOTE_REPO

.PHONY: build test check lab native e2e
build: native
	go build -o $(BUILD)/weremote ./cmd/weremote

$(SRC)/.ready: integrations/tailremote/revision
	@mkdir -p $(BUILD)
	@set -eu; test "$$(printf %s '$(REV)' | grep -Ec '^[0-9a-f]{40}$$')" = 1; \
	git init -q $(BUILD)/mirror; \
	git -C $(BUILD)/mirror fetch -q --depth=1 "$$TAILREMOTE_REPO" $(REV); \
	test "$$(git -C $(BUILD)/mirror rev-parse FETCH_HEAD)" = "$(REV)"; \
	mkdir -p $(SRC); \
	git -C $(BUILD)/mirror archive -o ../source.tar $(REV) tailrtc tailvision web/codec.js LICENSE; \
	tar -xf $(BUILD)/source.tar -C $(SRC); touch $@

native: $(SRC)/.ready $(BUILD)/pattern/.ready
	cmake -S $(SRC)/tailrtc -B $(RTC) -DTAILRTC_CRYPTO_BACKEND=openssl -DTAILRTC_BUILD_TESTS=ON -DCMAKE_BUILD_TYPE=Debug
	cmake --build $(RTC) --parallel 4
	$(CC) -std=gnu11 -Wall -Wextra -Werror -I$(SRC)/tailrtc/include integrations/tailremote/native/probe.c $(RTC)/libtailrtc.a -Wl,--wrap=bind -lssl -lcrypto -lpthread -lm -o $(BUILD)/probe
	cp $(SRC)/web/codec.js $(BUILD)/codec.js
	cp $(SRC)/LICENSE $(BUILD)/TAILREMOTE-LICENSE

$(BUILD)/pattern/.ready: Makefile
	mkdir -p $(BUILD)/pattern
	ffmpeg -nostdin -loglevel error -y -f lavfi -i testsrc2=s=640x360:r=10 -frames:v 30 -c:v libx264 -profile:v baseline -preset ultrafast -tune zerolatency -g 1 -x264-params repeat-headers=1 -f image2 -start_number 0 $(BUILD)/pattern/%02d.h264
	# Force IDRs without keyint=1, which makes x265 signal the Main Intra profile.
	ffmpeg -nostdin -loglevel error -y -f lavfi -i testsrc2=s=640x360:r=10 -frames:v 30 \
	  -c:v libx265 -profile:v main -pix_fmt yuv420p -preset ultrafast -tune zerolatency \
	  -x265-params 'pools=none:frame-threads=1:log-level=error:repeat-headers=1:open-gop=0' \
	  -force_key_frames 'expr:gte(n,0)' -forced-idr 1 -f image2 -start_number 0 $(BUILD)/pattern/%02d.h265
	# An alternate IDR lets the directory tests change size on the same track.
	ffmpeg -nostdin -loglevel error -y -f lavfi -i testsrc2=s=320x180:r=10 -frames:v 1 -c:v libx264 -profile:v baseline -preset ultrafast -tune zerolatency -f h264 $(BUILD)/pattern/eco.h264
	ffmpeg -nostdin -loglevel error -y -f lavfi -i testsrc2=s=320x180:r=10 -frames:v 1 -c:v libx265 -profile:v main -preset ultrafast -tune zerolatency -x265-params 'pools=none:frame-threads=1:log-level=error' -f hevc $(BUILD)/pattern/eco.h265
	touch $@

lab: build
	@$(BUILD)/weremote

test:
	go vet ./...
	go test -race ./...

e2e: build
	WEREMOTE_TEST_BUILD=$(BUILD) python3 tests/connectivity.py

check: test e2e
	ctest --test-dir $(RTC) --output-on-failure
	cmake -S $(SRC)/tailvision -B $(BUILD)/tailvision-$(REV) -DTAILVISION_BUILD_TESTS=ON
	cmake --build $(BUILD)/tailvision-$(REV) --parallel 4
	ctest --test-dir $(BUILD)/tailvision-$(REV) --output-on-failure --no-tests=error

# Compare with the official branch, without modifying the mirror or the release pin.
UPSTREAM := https://github.com/LewisOrton/tailremote.git
UPSTREAM_REV ?= $(REV)
export UPSTREAM_REV
.PHONY: upstream-status upstream-check
upstream-status:
	@set -eu; head=$$(git ls-remote --exit-code $(UPSTREAM) refs/heads/main | cut -f1); \
	printf 'TailRemote main  %s\nWeRemote         %s\n' "$$head" "$(REV)"; \
	test "$$head" = "$(REV)"

upstream-check:
	@set -eu; printf '%s\n' "$$UPSTREAM_REV" | grep -Eq '^[0-9a-f]{40}$$'; \
	$(MAKE) check REV="$$UPSTREAM_REV" BUILD=".build/compat-$$UPSTREAM_REV" TAILREMOTE_REPO="$(UPSTREAM)"
