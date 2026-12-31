FROM golang:1.27.5-trixie AS go-toolchain

FROM node:24.22.1-trixie
COPY --from=go-toolchain /usr/local/go /usr/local/go
ENV PATH="/root/go/bin:/usr/local/go/bin:${PATH}" \
    GOPATH=/root/go \
    GOFLAGS=-buildvcs=false \
    GOTOOLCHAIN=local

RUN apt-get update && apt-get install -y --no-install-recommends \
      ca-certificates git build-essential jq \
    && rm -rf /var/lib/apt/lists/*

COPY . /src
WORKDIR /src

RUN for module in . agent client openapi server tests; do \
      (cd "$module" && go mod download) || exit 1; \
    done
RUN npm install --global "@redocly/cli@$(sed -n 's/^REDOCLY_VERSION=//p' versions.env)" \
    && cd ui && npm ci

RUN cd server && go build -o /out/server . \
    && cd ../agent && go build -tags docker -o /out/agent . \
    && cd ../client && go build -o /out/client .

RUN cd openapi && redocly bundle spec/openapi.yaml -o ../ui/apps/console/openapi.json \
    && cd ../ui/apps/console \
    && OPENAPI_SPEC_PATH=./openapi.json npm run generate \
    && npm exec -- vite build

ENV GOPROXY=off \
    GOSUMDB=off

RUN .oss-scanner/run-tests
