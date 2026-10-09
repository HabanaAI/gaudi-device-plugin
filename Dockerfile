# Copyright (C) 2025 Intel Corporation

# This program is free software; you can redistribute it and/or modify it
# under the terms of the GNU General Public License version 2 or later, as published
# by the Free Software Foundation.

# This program is distributed in the hope that it will be useful,
# but WITHOUT ANY WARRANTY; without even the implied warranty of
# MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
# GNU General Public License for more details.

# You should have received a copy of the GNU General Public License
# along with this program; if not, see <http://www.gnu.org/licenses/>.

# SPDX-License-Identifier: GPL-2.0-or-later
ARG BASE_IMAGE=""
FROM ${BASE_IMAGE} AS base_image
FROM ubuntu:24.04 as ubuntu
FROM golang:1.26.7 AS golang
FROM registry.access.redhat.com/ubi9/ubi:latest AS ubi9-base

FROM golang AS workspace
ARG HTTP_PROXY=""
ARG HTTPS_PROXY=""
ARG NO_PROXY=""
ENV http_proxy=${HTTP_PROXY}
ENV https_proxy=${HTTPS_PROXY}
ENV no_proxy=${NO_PROXY}
ENV HTTP_PROXY=${HTTP_PROXY}
ENV HTTPS_PROXY=${HTTPS_PROXY}
ENV NO_PROXY=${NO_PROXY}
ARG REMOTE_USER=user-name-goes-here
ARG REMOTE_UID=1000
ARG REMOTE_GID=$REMOTE_UID
RUN getent group ${REMOTE_GID} > /dev/null 2>&1 || groupadd --gid ${REMOTE_GID} ${REMOTE_USER}
RUN useradd --uid $REMOTE_UID --gid $REMOTE_GID -m $REMOTE_USER

FROM base_image AS builder
RUN apt-get update && \
    apt-get install -y --no-install-recommends wget make git gcc \
    && \
    rm -rf /var/lib/apt/lists/*
ARG GOLANG_VERSION=1.24.6
RUN set -eux; \
    \
    arch="$(uname -m)"; \
    case "${arch##*-}" in \
    x86_64 | amd64) ARCH='amd64' ;; \
    ppc64el | ppc64le) ARCH='ppc64le' ;; \
    aarch64) ARCH='arm64' ;; \
    *) echo "unsupported architecture" ; exit 1 ;; \
    esac; \
    wget -nv -O - https://go.dev/dl/go${GOLANG_VERSION}.linux-${ARCH}.tar.gz \
    | tar -C /usr/local -xz
ENV GOPATH=/opt/habanalabs/go
ENV PATH=$GOPATH/bin:/usr/local/go/bin:$PATH
WORKDIR /opt/habanalabs/go/src/habanalabs-device-plugin
COPY . ./
RUN go mod tidy
ENV GO111MODULE=on
ENV CGOFLAGS="-trimpath -mod=readonly -buildmode=pie"
ENV GCFLAGS="all=-spectre=all -N -l"
ENV LDFLAGS="all=-linkmode=external -s -w"
# Run tests
RUN CGO_ENABLED=1 GOOS=$(TARGETOS) GOARCH=$(TARGETARCH) go test -v -count=1 -cover ./...
# Build binary
RUN CGO_ENABLED=1 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH} GO111MODULE=${GO111MODULE} \
    go build $CGOFLAGS --gcflags="$GCFLAGS" --ldflags="$LDFLAGS" -a -o bin/habanalabs-device-plugin ./
# Verify binary build specs with checksec
ENV CHECKSEC_REF="Full RELRO,No Canary found,NX enabled,PIE enabled,No RPATH,No RUNPATH,No Symbols,Yes,2,2"
RUN apt-get update -y && apt-get --no-install-recommends -y install file && \
    wget -q https://raw.githubusercontent.com/slimm609/checksec/refs/heads/main/checksec.bash -O checksec && \
    chmod +x checksec && \
    ./checksec --file=bin/habanalabs-device-plugin --output=csv | grep -q "$CHECKSEC_REF"
RUN go get github.com/google/go-licenses && \
    mkdir licenses && \
    go run github.com/google/go-licenses save ./... --save_path=licenses || true
RUN go mod vendor

FROM ubi9-base AS ubi9
ARG BUILD_DATE=""
ARG VERSION=""
COPY . /usr/local/go/src/gaudi-device-plugin
COPY --from=builder /usr/lib/habanalabs /usr/lib/habanalabs
COPY --from=builder /usr/include/habanalabs /usr/include/habanalabs
COPY --from=builder /opt/habanalabs/go/src/habanalabs-device-plugin/bin/habanalabs-device-plugin /usr/bin/habanalabs-device-plugin
COPY --from=builder /etc/ld.so.conf.d/habanalabs.conf /etc/ld.so.conf.d/habanalabs.conf
COPY --from=builder /opt/habanalabs/go/src/habanalabs-device-plugin /opt/habanalabs/src/habanalabs-device-plugin
COPY --from=builder /opt/habanalabs/go/src/habanalabs-device-plugin/licenses /licenses
COPY LICENSE /licenses/intel-gaudi-feature-discovery/LICENSE
RUN echo "/usr/lib/habanalabs/" >> /etc/ld.so.conf.d/habanalabs.conf && \
    ldconfig /etc/ld.so.conf.d
USER root
CMD ["habanalabs-device-plugin"]
LABEL created="${BUILD_DATE}"
LABEL summary="HABANA device plugin for Kubernetes."
LABEL description="HABANA device plugin for Kubernetes."
LABEL licenses="GPL-2.0-or-later"
LABEL source=https://github.com/HabanaAI/gaudi-device-plugin
LABEL name="Habana Device Plugin"
LABEL vendor="Intel Corp."
LABEL version="${VERSION}"
LABEL release="${VERSION}"


FROM ubuntu AS production
ARG BUILD_DATE=""
ARG VERSION=""
# Checking if this dependency is still required
RUN apt update \
    && apt full-upgrade -y \
	&& rm -rf /var/lib/apt/lists/*

COPY . /usr/local/go/src/gaudi-device-plugin
COPY --from=builder /usr/lib/habanalabs /usr/lib/habanalabs
COPY --from=builder /usr/include/habanalabs /usr/include/habanalabs
COPY --from=builder /opt/habanalabs/go/src/habanalabs-device-plugin/bin/habanalabs-device-plugin /usr/bin/habanalabs-device-plugin
COPY --from=builder /etc/ld.so.conf.d/habanalabs.conf /etc/ld.so.conf.d/habanalabs.conf
COPY --from=builder /opt/habanalabs/go/src/habanalabs-device-plugin /opt/habanalabs/src/habanalabs-device-plugin
COPY --from=builder /opt/habanalabs/go/src/habanalabs-device-plugin/licenses /licenses
COPY LICENSE /licenses/intel-gaudi-feature-discovery/LICENSE
RUN echo "/usr/lib/habanalabs/" >> /etc/ld.so.conf.d/habanalabs.conf && \
    ldconfig /etc/ld.so.conf.d
USER root
CMD ["habanalabs-device-plugin"]
LABEL org.opencontainers.image.vendor="Intel Corp."
LABEL org.opencontainers.image.title="Habana Device Plugin"
LABEL org.opencontainers.image.description="HABANA device plugin for Kubernetes. This container image is intended for demo purposes only and not intended for production use. To receive expanded security maintenance from Canonical on the Ubuntu base layer, you may follow the [how-to](https://documentation.ubuntu.com/pro-client/en/docs/howtoguides/enable_in_dockerfile/) guide to enable Ubuntu Pro in a Dockerfile which will require the image to be rebuilt."
LABEL org.opencontainers.image.version="${VERSION}"
LABEL org.opencontainers.image.created="${BUILD_DATE}"
LABEL org.opencontainers.image.source=https://github.com/HabanaAI/gaudi-device-plugin
LABEL org.opencontainers.image.licenses="GPL-2.0-or-later"
