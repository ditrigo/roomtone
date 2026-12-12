# syntax=docker/dockerfile:1.7
FROM --platform=$BUILDPLATFORM node:22.23.5-alpine@sha256:1314fb30ec37592d5845e5a160d522c0e680972aa534549940b8d73bde88481a AS web
WORKDIR /src/apps/web
COPY apps/web/package.json apps/web/package-lock.json ./
RUN --mount=type=cache,target=/root/.npm npm ci
COPY LICENSE /src/LICENSE
COPY contracts /src/contracts
COPY apps/web ./
ARG VITE_ANDROID_VERSION VITE_ANDROID_APK VITE_ANDROID_SHA256 VITE_SOURCE_URL
RUN npm run build && chmod -R a+rX dist

FROM --platform=$BUILDPLATFORM golang:1.27.4-alpine@sha256:70bd7ddea8b6cbe5d6943cde279d6b67feb10cc924fb9100d1d8757c1575b280 AS backend
ARG TARGETOS TARGETARCH ROOMTONE_VERSION=development ROOMTONE_REVISION=unknown
WORKDIR /src
COPY apps/backend/go.mod apps/backend/go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY apps/backend ./
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -buildvcs=false -ldflags="-s -w -X main.buildVersion=$ROOMTONE_VERSION -X main.buildRevision=$ROOMTONE_REVISION" -o /roomtone ./cmd/roomtone
RUN --mount=type=cache,target=/go/pkg/mod ./tools/notices > /third-party-go.txt

# Ship the decoder and its runtime libraries from the same pinned image as the scanner.
FROM deluan/navidrome:0.65.0@sha256:9e53a54af883627d7c4ca54a7a11c804e4b89844544eb715656fa93badce0ce4 AS decoder
RUN set -eu; mkdir -p /decoder/usr/bin; cp /usr/bin/ffmpeg /decoder/usr/bin/; \
    ldd /usr/bin/ffmpeg | awk '{for (i=1;i<=NF;i++) if ($i ~ /^\//) print $i}' | sort -u | \
    while read -r lib; do mkdir -p "/decoder$(dirname "$lib")"; cp -L "$lib" "/decoder$lib"; done
# Alpine's SDL2 compatibility shim loads SDL3 with dlopen at process start.
RUN cp -L /usr/lib/libSDL3.so.0 /decoder/usr/lib/ && chroot /decoder /usr/bin/ffmpeg -version >/dev/null
COPY infra/alpine-sources.awk /alpine-sources.awk
RUN set -eu; cd /decoder; \
    find . -type f | sed 's/^\.//' | xargs apk info -q -W | tr ' ' '\n' | sort -u > /tmp/decoder-packages; \
    { ffmpeg -L 2>/dev/null; \
      echo 'License text: /licenses/GPL-3.0.txt'; \
      echo 'Alpine build recipes: https://gitlab.alpinelinux.org/alpine/aports/-/tree/3.22-stable'; \
      echo 'Alpine source archives: https://distfiles.alpinelinux.org/distfiles/v3.22/'; \
      echo 'Exact packages and recipe commits: /third-party-audio-sources.tsv'; \
      xargs apk info --license --webpage < /tmp/decoder-packages; } > /third-party-audio.txt; \
    awk -v packages=/tmp/decoder-packages -f /alpine-sources.awk /lib/apk/db/installed > /third-party-audio-sources.tsv

FROM scratch AS audio-source-inventory
COPY --from=decoder /third-party-audio-sources.tsv /third-party-audio-sources.tsv

FROM scratch
COPY --from=decoder /decoder/ /
COPY --from=decoder /third-party-audio.txt /srv/web/third-party-audio.txt
COPY --from=decoder /third-party-audio-sources.tsv /srv/web/third-party-audio-sources.tsv
COPY infra/licenses/GPL-3.0.txt /srv/web/licenses/GPL-3.0.txt
COPY --from=backend /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=backend /roomtone /roomtone
COPY --from=backend /third-party-go.txt /srv/web/third-party-go.txt
COPY --from=web /src/apps/web/dist /srv/web
USER 1000:1000
EXPOSE 8080
ENTRYPOINT ["/roomtone"]
