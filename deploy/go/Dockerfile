# The build context contains only the statically linked target binary.
FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS certs
FROM scratch
COPY --from=certs /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY bookmark /bookmark
# OneEnv import uses a private temporary directory.
WORKDIR /tmp
ENV BOOKMARK_LISTEN=:8080 BOOKMARK_FILE_SAVE_PATH=/opt/files
EXPOSE 8080
ENTRYPOINT ["/bookmark"]
