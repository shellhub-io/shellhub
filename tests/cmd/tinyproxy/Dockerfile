ARG DOCKERHUB_MIRROR=
ARG ALPINE_VERSION

FROM ${DOCKERHUB_MIRROR}alpine:${ALPINE_VERSION}

RUN apk add --no-cache tinyproxy

COPY entrypoint.sh /entrypoint.sh

USER nobody

ENTRYPOINT ["/bin/sh", "/entrypoint.sh"]
