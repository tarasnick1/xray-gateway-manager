FROM debian:bookworm-slim
RUN dpkg --add-architecture armhf && apt-get update \
 && apt-get install -y --no-install-recommends qemu-system-arm cpio kmod \
 && cd /tmp && apt-get download linux-image-armmp:armhf \
 && apt-get download "$(dpkg-deb -f linux-image-*.deb Depends | cut -d' ' -f1):armhf" \
 && for f in linux-image-*.deb; do dpkg-deb -x "$f" /guest; done \
 && ls /guest/boot && rm /tmp/*.deb && rm -rf /var/lib/apt/lists/*
