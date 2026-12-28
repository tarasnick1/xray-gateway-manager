FROM busybox:1.37@sha256:5b0da975d434fb4475a57a353c505122dffbe8b066b7414a3a4391e20bc41028
COPY --chmod=755 xray /usr/bin/xray
COPY --chmod=755 hev /usr/bin/hev-socks5-tunnel
COPY LICENSE LICENSE.hev /usr/share/licenses/
COPY hev.yml /etc/hev.yml
COPY ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --chmod=755 entrypoint.sh /entrypoint.sh
ENV GOMEMLIMIT=96MiB GOMAXPROCS=2
ENTRYPOINT ["/entrypoint.sh"]
