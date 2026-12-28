FROM scratch
ARG TARGETARCH
ARG TARGETVARIANT
COPY dist/xgm-linux-${TARGETARCH}${TARGETVARIANT} /xgm
COPY dist/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY dist/xray-${TARGETARCH}${TARGETVARIANT} /xray
COPY dist/LICENSE.Xray /LICENSE.Xray
ENV XGM_LISTEN=0.0.0.0:8787 XGM_DATA=/data
ENTRYPOINT ["/xgm"]
