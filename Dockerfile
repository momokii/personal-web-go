# Gunakan argumen untuk versi Go yang fleksibel
ARG GO_VERSION=1.27.5

# Stage Build: Kompilasi Aplikasi
# Menggunakan alpine variant dari image Go untuk ukuran yang minimal
FROM golang:${GO_VERSION}-alpine AS build

# Set working directory di dalam container
WORKDIR /src

# Salin file dependensi terlebih dahulu untuk optimasi caching
# Dengan cara ini, jika hanya source code yang berubah, 
# dependensi tidak perlu di-download ulang
COPY go.mod go.sum ./

# Download semua dependensi projekt
# Perintah ini akan membaca go.mod dan go.sum untuk resolusi dependensi
RUN go mod download

# Salin seluruh source code projekt
COPY . .

# CI gates run inside the trigger's docker build, so a failing test,
# vet, vulnerability or e2e check blocks the image/deploy before push.
RUN CGO_ENABLED=0 go vet ./...
RUN CGO_ENABLED=0 go test ./... -count=1
RUN go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./...

# Build aplikasi dengan konfigurasi optimasi
# - Gunakan cache untuk mempercepat proses build
# - CGO_ENABLED=0 untuk static binary
# - GOOS=linux dan GOARCH=amd64 untuk kompatibilitas
# - ldflags untuk mengurangi ukuran binary dan menghilangkan debug info
RUN --mount=type=cache,target=/go/pkg/mod/ \
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -ldflags="-s -w" -o /bin/server .

# Stage E2E: Playwright + axe on the freshly built server before the final
# image can be produced. Referenced by the final stage marker below.
FROM node:22-bookworm AS e2e

RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates curl \
    && rm -rf /var/lib/apt/lists/*

COPY --from=build /bin/server /bin/server
COPY --from=build /src/web /src/web
COPY e2e /src/e2e
COPY e2e/docker-ci.sh /usr/local/bin/docker-ci

RUN cd /src/e2e \
    && npm ci --no-audit --no-fund \
    && npx playwright-core install --with-deps chromium

RUN chmod +x /usr/local/bin/docker-ci \
    && /usr/local/bin/docker-ci \
    && touch /tmp/e2e-passed

# Stage Akhir: Container Minimal untuk Eksekusi
# Gunakan Alpine Linux sebagai base image produksi
FROM alpine:3.21 AS final

# Instal dependensi runtime yang diperlukan
# - ca-certificates: Untuk koneksi HTTPS yang aman
# - tzdata: Untuk manajemen zona waktu
# Gunakan mount cache untuk mempercepat instalasi paket
RUN --mount=type=cache,target=/var/cache/apk \
    apk --update add \
        ca-certificates \
        tzdata \
        && \
        update-ca-certificates

# Buat user non-privileged untuk menjalankan aplikasi
# Praktik keamanan: Hindari menjalankan aplikasi sebagai root
ARG UID=10001
RUN adduser \
    --disabled-password \
    --gecos "" \
    --home "/nonexistent" \
    --shell "/sbin/nologin" \
    --no-create-home \
    --uid "${UID}" \
    appuser

# Depend on the e2e stage so BuildKit always runs the CI gate before final.
COPY --from=e2e /tmp/e2e-passed /tmp/e2e-passed
RUN rm -f /tmp/e2e-passed

# Beralih ke user non-privileged
USER appuser

# Salin artifact dari stage build
# - Binary utama aplikasi
# - Folder web/static jika diperlukan
COPY --from=build /bin/server /bin
COPY --from=build /src/web /web

# Tambahkan Health Check
# Periksa status aplikasi setiap 30 detik
# Timeout 10 detik untuk response
# 3 percobaan gagal akan dianggap tidak sehat
# Asumsikan aplikasi memiliki endpoint /health
HEALTHCHECK --interval=30s \
            --timeout=10s \
            --start-period=5s \
            --retries=3 \
            CMD wget -q -O /dev/null http://127.0.0.1:3002/health || exit 1

# Ekspos port yang digunakan aplikasi
EXPOSE 3001 3002

# Definisikan entrypoint untuk menjalankan server
ENTRYPOINT ["/bin/server"]