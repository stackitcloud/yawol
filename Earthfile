VERSION 0.8
FROM golang:1.27
ARG --global DOCKER_REPO=ghcr.io/stackitcloud/yawol/
ARG --global BINPATH=/usr/local/bin/
ARG --global GOCACHE=/go-cache

ARG --global ENVOY_VERSION=v1.37.0
ARG --global HELM_VERSION=4.1.1
ARG --global GOLANGCI_LINT_VERSION=v2.14.0
ARG --global PACKER_VERSION=1.15.0
ARG --global TERRAFORM_VERSION=1.14.6

local-setup:
    LOCALLY
    RUN git config --local core.hooksPath .githooks/

deps:
    WORKDIR /src
    ENV GO111MODULE=on
    ENV CGO_ENABLED=0
    COPY go.mod go.sum ./
    RUN go mod download
    SAVE ARTIFACT go.mod AS LOCAL go.mod
    SAVE ARTIFACT go.sum AS LOCAL go.sum

helm-docs:
    FROM +deps
    COPY --dir charts/ .
    ENV GO111MODULE=on
    RUN GO111MODULE=on go install github.com/norwoodj/helm-docs/cmd/helm-docs@v1.11.0
    RUN helm-docs charts/yawol-controller/
    SAVE ARTIFACT charts/yawol-controller/README.md AS LOCAL charts/yawol-controller/README.md

build:
    FROM +deps
    COPY --dir controllers/ internal/ cmd/ api/ .
    ARG CONTROLLER
    ARG GOOS=linux
    ARG GOARCH=amd64
    RUN --mount=type=cache,target=$GOCACHE \
        go build -ldflags="-w -s" -o controller ./cmd/$CONTROLLER/main.go
    SAVE ARTIFACT controller

local:
    ARG USEROS
    ARG USERARCH
    ARG CONTROLLER
    COPY (+build/controller --CONTROLLER=$CONTROLLER --GOOS=$USEROS --GOARCH=$USERARCH) /controller
    SAVE ARTIFACT /controller AS LOCAL out/$CONTROLLER

build-local:
  BUILD +local --CONTROLLER=yawol-controller
  BUILD +local --CONTROLLER=yawol-cloud-controller
  BUILD +local --CONTROLLER=yawollet

build-test:
    FROM +deps
    COPY --dir controllers/ internal/ cmd/ api/ .
    RUN --mount=type=cache,target=$GOCACHE \
        go build -ldflags="-w -s" -o /dev/null ./...

get-envoy-local:
    FROM +envoy
    COPY +get-envoy/envoy /envoy
    SAVE ARTIFACT /envoy AS LOCAL out/envoy/envoy

get-envoy-libs-local:
    FROM +envoy
    COPY +get-envoy/envoylibs /envoylibs
    SAVE ARTIFACT /envoylibs AS LOCAL out/envoy/lib

get-envoy:
    FROM +envoy
    SAVE ARTIFACT /usr/local/bin/envoy
    SAVE ARTIFACT /lib/x86_64-linux-gnu/ld-* /envoylibs/
    SAVE ARTIFACT /lib/x86_64-linux-gnu/libm.* /envoylibs/
    SAVE ARTIFACT /lib/x86_64-linux-gnu/librt.* /envoylibs/
    SAVE ARTIFACT /lib/x86_64-linux-gnu/libdl.* /envoylibs/
    SAVE ARTIFACT /lib/x86_64-linux-gnu/libpthread.* /envoylibs/
    SAVE ARTIFACT /lib/x86_64-linux-gnu/libc.* /envoylibs/

validate-yawollet-image:
    BUILD +local --CONTROLLER=yawollet
    FROM +packer
    COPY image image
	RUN packer fmt -check -diff image/alpine-yawol.pkr.hcl
    RUN packer validate -syntax-only \
      -var 'os_project_id=UNSET' \
      -var 'source_image=UNSET' \
      -var 'image_tags=[]' \
      -var 'image_version=UNSET' \
      -var 'network_id=UNSET' \
      -var 'floating_network_id=UNSET' \
      -var 'security_group_id=UNSET' \
      -var 'machine_flavor=UNSET' \
      -var 'volume_type=UNSET' \
      -var 'image_visibility=private' \
      image/alpine-yawol.pkr.hcl

# Pass as secret: OS_AUTH_URL OS_PROJECT_ID OS_PROJECT_NAME OS_USER_DOMAIN_NAME OS_PASSWORD OS_USERNAME OS_REGION_NAME
build-yawollet-image:
    FROM +packer

    ARG TARGETOS
    ARG TARGETARCH

    ARG MACHINE_FLAVOR=c2i.2
    ARG VOLUME_TYPE=storage_premium_perf6

    ARG --required IMAGE_VISIBILITY
    ARG --required OS_SOURCE_IMAGE
    ARG --required OS_NETWORK_ID
    ARG --required OS_FLOATING_NETWORK_ID
    ARG --required OS_SECURITY_GROUP_ID

    ARG OS_CACERT
    # packer doesn't accept a raw CA bundle in OS_CACERT so we need to write it to a file
    IF [ -n "$OS_CACERT" ]
      RUN echo "$OS_CACERT" > /etc/ssl/certs/openstack.crt
      LET OS_CACERT=/etc/ssl/certs/openstack.crt
    END

    COPY +get-envoy/envoy out/envoy/envoy
    COPY +get-envoy/envoylibs out/envoy/lib
    COPY (+build/controller --CONTROLLER=yawollet --GOOS=$TARGETOS --GOARCH=$TARGETARCH) out/yawollet
    COPY +set-version/VERSION .

    COPY image image

    RUN \
      --secret OS_AUTH_URL \
      --secret OS_PROJECT_ID \
      --secret OS_PROJECT_NAME \
      --secret OS_USER_DOMAIN_NAME \
      --secret OS_PASSWORD \
      --secret OS_USERNAME \
      --secret OS_REGION_NAME \
      packer build \
      -var "source_image=$OS_SOURCE_IMAGE" \
      -var "image_version=$(cat VERSION)" \
      -var "image_tags=[\"$(cat VERSION)\", \"yawol\"]" \
      -var "os_project_id=$OS_PROJECT_ID" \
      -var "network_id=$OS_NETWORK_ID" \
      -var "floating_network_id=$OS_FLOATING_NETWORK_ID" \
      -var "security_group_id=$OS_SECURITY_GROUP_ID" \
      -var "machine_flavor=$MACHINE_FLAVOR" \
      -var "volume_type=$VOLUME_TYPE" \
      -var "image_visibility=$IMAGE_VISIBILITY" \
      image/alpine-yawol.pkr.hcl

# Pass as secret: OS_AUTH_URL OS_PROJECT_ID OS_PROJECT_NAME OS_USER_DOMAIN_NAME OS_PASSWORD OS_USERNAME OS_REGION_NAME
build-packer-environment:
    FROM +terraform

    ARG FLOATING_NETWORK_NAME=floating-net
    ARG OS_CACERT

    COPY --dir hack/packer-infrastructure .

    WORKDIR /packer-infrastructure

    RUN terraform init
    RUN \
      --secret OS_AUTH_URL \
      --secret OS_PROJECT_ID \
      --secret OS_PROJECT_NAME \
      --secret OS_USER_DOMAIN_NAME \
      --secret OS_PASSWORD \
      --secret OS_USERNAME \
      --secret OS_REGION_NAME \
      terraform apply \
      -var "floating_ip_network_name=$FLOATING_NETWORK_NAME" \
      -auto-approve

    SAVE ARTIFACT /packer-infrastructure/terraform.tfstate AS LOCAL hack/packer-infrastructure/terraform.tfstate

# Pass as secret: OS_AUTH_URL OS_PROJECT_ID OS_PROJECT_NAME OS_USER_DOMAIN_NAME OS_PASSWORD OS_USERNAME OS_REGION_NAME
destroy-packer-environment:
    FROM +terraform

    ARG FLOATING_NETWORK_NAME=floating-net
    ARG OS_CACERT

    COPY --dir hack/packer-infrastructure .

    WORKDIR /packer-infrastructure

    RUN terraform init
    RUN \
      --secret OS_AUTH_URL \
      --secret OS_PROJECT_ID \
      --secret OS_PROJECT_NAME \
      --secret OS_USER_DOMAIN_NAME \
      --secret OS_PASSWORD \
      --secret OS_USERNAME \
      --secret OS_REGION_NAME \
      terraform destroy \
      -var "floating_ip_network_name=$FLOATING_NETWORK_NAME" \
      -auto-approve

    SAVE ARTIFACT /packer-infrastructure/terraform.tfstate* AS LOCAL hack/packer-infrastructure/


set-version:
    FROM alpine/git
    COPY .git .git
    RUN git describe --tags --always > VERSION
    SAVE ARTIFACT VERSION

set-revision:
    FROM alpine/git
    COPY .git .git
    RUN git rev-parse HEAD > REVISION
    SAVE ARTIFACT REVISION

ci:
    FROM busybox
    COPY +set-version/VERSION .
    COPY +set-revision/REVISION .
    BUILD +docker --CONTROLLER=yawol-controller --DOCKER_TAG=$(cat VERSION) --REVISION=$(cat REVISION)
    BUILD +docker --CONTROLLER=yawol-cloud-controller --DOCKER_TAG=$(cat VERSION) --REVISION=$(cat REVISION)

docker:
    ARG TARGETPLATFORM
    ARG TARGETOS
    ARG TARGETARCH
    ARG DOCKER_TAG
    ARG REVISION
    ARG CONTROLLER
    FROM --platform=$TARGETPLATFORM \
        gcr.io/distroless/static:nonroot
    COPY --platform=$USERPLATFORM \
        (+build/controller --CONTROLLER=$CONTROLLER --GOOS=$TARGETOS --GOARCH=$TARGETARCH) /controller
    LABEL org.opencontainers.image.source="https://github.com/stackitcloud/yawol"
    LABEL org.opencontainers.image.revision=$REVISION
    LABEL org.opencontainers.image.version=$DOCKER_TAG
    USER 65532:65532
    ENTRYPOINT ["/controller"]
    SAVE IMAGE --push $DOCKER_REPO$CONTROLLER:$DOCKER_TAG

generate:
    FROM +deps
    COPY +controller-gen/bin/controller-gen $BINPATH
    COPY --dir api/ .
    RUN controller-gen object paths="./..."
    RUN controller-gen crd webhook paths="./..." output:crd:artifacts:config="crds"
    SAVE ARTIFACT ./api/* AS LOCAL api/
    SAVE ARTIFACT ./crds/* AS LOCAL charts/yawol-controller/crds/

lint:
    ARG GOLANGCI_LINT_CACHE=/golangci-cache
    FROM +deps
    COPY +golangci-lint/golangci-lint $BINPATH
    COPY --dir controllers/ internal/ cmd/ api/ .golangci.yml .
    RUN --mount=type=cache,target=$GOCACHE \
        --mount=type=cache,target=$GOLANGCI_LINT_CACHE \
        golangci-lint run -v ./...

test:
    FROM +deps
    ARG KUBERNETES_VERSION=1.35.x
    COPY +gotools/bin/setup-envtest $BINPATH
    COPY +envoy/envoy $BINPATH
    # install envtest in its own layer
    RUN setup-envtest use $KUBERNETES_VERSION
    # charts folder is needed for the CRDs
    # image folder is needed for envoy
    COPY --dir image/ internal/ cmd/ controllers/ api/ charts/ .
    ARG GO_TEST="go test"
    RUN --mount=type=cache,target=$GOCACHE \
        if [ ! "$(ls -A $GOCACHE)" ]; then echo "WAITING FOR GO TEST TO BUILD TESTING BIN"; fi && \
        eval `setup-envtest use -p env $KUBERNETES_VERSION` && \
        eval "$GO_TEST ./..."

test-multiple-k8s-versions:
    BUILD +test --KUBERNETES_VERSION=1.33.x
    BUILD +test --KUBERNETES_VERSION=1.34.x
    BUILD +test --KUBERNETES_VERSION=1.35.x

list-available-k8s-envtest-versions:
    FROM +deps
    COPY +gotools/bin/setup-envtest $BINPATH
    RUN setup-envtest list

test-output:
    FROM +test --GO_TEST="go test -count 1 -coverprofile=cover.out"
    SAVE ARTIFACT cover.out

coverage:
    FROM +deps
    COPY --dir internal/ api/ cmd/ controllers/ .
    COPY +test-output/cover.out .
    RUN go tool cover -func=cover.out

coverage-html:
    LOCALLY
    COPY +test-output/cover.out out/cover.out
    RUN go tool cover -html=out/cover.out


# todo: semgrep
# semgrep:

all:
    BUILD +generate
    BUILD +lint
    BUILD +coverage
    BUILD +test-multiple-k8s-versions
    BUILD +ci
###########
# helper
###########

golangci-lint:
    FROM golangci/golangci-lint:$GOLANGCI_LINT_VERSION
    SAVE ARTIFACT /usr/bin/golangci-lint

packer:
    FROM hashicorp/packer:$PACKER_VERSION

    # set this env var to get higher GitHub API requests
    ARG PACKER_GITHUB_API_TOKEN

    RUN packer plugins install github.com/hashicorp/openstack
    RUN packer plugins install github.com/hashicorp/ansible
    RUN apk add ansible
    RUN apk add openssh-client

terraform:
    FROM hashicorp/terraform:$TERRAFORM_VERSION

envoy:
    FROM envoyproxy/envoy:$ENVOY_VERSION
    SAVE ARTIFACT /usr/local/bin/envoy

helm:
    FROM alpine/helm:$HELM_VERSION
    SAVE ARTIFACT /usr/bin/helm

bash:
    FROM bash
    SAVE ARTIFACT /usr/local/bin

helm2kube:
    COPY +helm/helm $BINPATH
    COPY --dir ./charts/yawol-controller .
    RUN mkdir result
    RUN helm template ./yawol-controller >> result/yawol-controller.yaml
    SAVE ARTIFACT result

gotools:
    FROM +deps
    # tool versions tracked in go.mod through tools.go
    RUN go install \
        sigs.k8s.io/controller-runtime/tools/setup-envtest
    SAVE ARTIFACT /go/bin

controller-gen:
    FROM +deps
    # tool versions tracked in go.mod through tools.go
    RUN go install \
        sigs.k8s.io/controller-tools/cmd/controller-gen
    SAVE ARTIFACT /go/bin
