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

DOCKER ?= docker

include $(CURDIR)/versions.mk


ifeq ($(IMAGE_NAME),)
IMAGE_NAME := $(REGISTRY)/$(APP_NAME)
endif

IMAGE_TAG ?= $(VERSION)-$(MINOR_VERSION)

# option to ovveride by user request(e.g: CD)
IMAGE ?= $(IMAGE_NAME):$(IMAGE_TAG)
BASE_IMAGE ?= ${REGISTRY}/gaudi-docker/${VERSION}/${DIST}/habanalabs/pytorch-installer-2.2.0:${VERSION}-${MINOR_VERSION}

.PHONY: build push build/bin test

GCFLAGS ?= all=-spectre=all -N -l
ASMFLAGS ?= all=-spectre=all
LDFLAGS ?= all=-s -w
TARGETARCH ?= amd64
TARGETOS ?= linux

build/bin:
	CGO_ENABLED=1 GOOS=$(TARGETOS) GOARCH=$(TARGETARCH) go build -trimpath -mod=readonly -gcflags="$(GCFLAGS)" -asmflags="$(ASMFLAGS)" -ldflags="$(LDFLAGS)" -a -o bin/habanalabs-device-plugin ./

test:
	CGO_ENABLED=1 GOOS=$(TARGETOS) GOARCH=$(TARGETARCH) go test -v -count=1 -cover ./...

## build: build docker image
build:
	$(DOCKER) build \
	-t $(IMAGE) \
	--build-arg BASE_IMAGE=$(BASE_IMAGE) \
	--build-arg VERSION="$(VERSION)" \
	--build-arg GOLANG_VERSION="$(GOLANG_VERSION)" \
	--build-arg BUILD_DATE=`date -u +"%Y-%m-%dT%H:%M:%SZ"` \
	.

## push: push the image to the registry
push:
	$(DOCKER) image push $(IMAGE)

# upgrade
.PHONY: update
update:
	go get -u ./...

.PHONY: tidy
tidy: ## Run go mod tidy.
	go mod tidy

.PHONY: fmt
fmt: ## Run go fmt against code.
	go fmt ./...

.PHONY: vet
vet: ## Run go vet against code.
	go vet ./...

.PHONY: upgrade
upgrade: update tidy fmt vet
