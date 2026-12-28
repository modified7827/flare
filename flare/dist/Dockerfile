FROM alpine:3.16
ARG TARGETARCH=amd64
ARG TARGETVARIANT=
COPY . /tmp/dist/
RUN set -e; \
    if [ -f /tmp/dist/flare ]; then \
      cp /tmp/dist/flare /bin/flare; \
    else \
      suffix="${TARGETARCH}"; \
      if [ "${TARGETARCH}" = "arm" ]; then suffix="arm${TARGETVARIANT#v}"; fi; \
      cp "/tmp/dist/flare-linux-${suffix}" /bin/flare; \
    fi; \
    chmod 755 /bin/flare; \
    rm -rf /tmp/dist
ENV TZ=Asia/Shanghai
RUN apk add --no-cache tzdata && \
    cp /usr/share/zoneinfo/$TZ /etc/localtime && echo $TZ > /etc/timezone
WORKDIR /app
CMD ["/bin/flare"]
