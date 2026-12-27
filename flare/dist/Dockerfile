FROM alpine:3.16
COPY flare /bin/flare
RUN chmod 755 /bin/flare
ENV TZ=Asia/Shanghai
RUN apk add --no-cache tzdata && \
    cp /usr/share/zoneinfo/$TZ /etc/localtime && echo $TZ > /etc/timezone
WORKDIR /app
CMD ["/bin/flare"]
