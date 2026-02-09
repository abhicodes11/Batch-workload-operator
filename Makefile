# Image URL to use all building/pushing image targets
IMG ?= batch-workload-operator:latest
# Produce CRDs that work back to Kubernetes 1.21
CRD_OPTIONS ?= "crd:trivialVersions=true,preserveUnknownFields=false"

# Get the currently used golang install path
GOPATH := $(shell go env GOPATH)

.PHONY: all
all: build

##@ General
.PHONY: help
help:
	@awk 'BEGIN {FS = ":.*##"; printf "\nUsage:\n  make \033[36m<target>\033[0m\n"} /^[a-zA-Z_0-9-]+:.*?##/ { printf "  \033[36m%-15s\033[0m %s\n", $$1, $$2 } /^##@/ { printf "\n\033[1m%s\033[0m\n", substr($$0, 5) } ' $(MAKEFILE_LIST)

##@ Development
.PHONY: manifests
manifests: controller-gen
	$(CONTROLLER_GEN) rbac:roleName=manager-role crd webhook paths="./..." output:crd:artifacts:config=config/crd/bases

.PHONY: generate
generate: controller-gen
	$(CONTROLLER_GEN) object:headerFile="hack/boilerplate.go.txt" paths="./..."

.PHONY: fmt
fmt:
	go fmt ./...

.PHONY: vet
vet:
	go vet ./...

.PHONY: test
test:
	go test -v -race -coverprofile=cover.out ./...

.PHONY: test-coverage
test-coverage: test
	go tool cover -html=cover.out -o cover.html
	@echo "Coverage report: cover.html"
	@go tool cover -func=cover.out | grep total

.PHONY: build
build: generate fmt vet
	go build -o bin/manager main.go

##@ Run
.PHONY: run
run: manifests generate fmt vet
	go run ./main.go

.PHONY: install
install: manifests
	kubectl apply -f config/crd/bases/
	kubectl apply -f config/rbac/
	kubectl apply -f config/samples/

.PHONY: uninstall
uninstall:
	kubectl delete -f config/samples/ --ignore-not-found
	kubectl delete -f config/rbac/ --ignore-not-found
	kubectl delete -f config/crd/bases/ --ignore-not-found

##@ Deployment
.PHONY: docker-build
docker-build:
	docker build -t ${IMG} .

.PHONY: docker-push
docker-push:
	docker push ${IMG}

##@ Dependencies
CONTROLLER_GEN ?= $(shell which controller-gen 2>/dev/null || echo "$(GOPATH)/bin/controller-gen")
controller-gen:
	@if [ ! -f "$(CONTROLLER_GEN)" ]; then \
		set -e ;\
		CONTROLLER_GEN_TMP_DIR=$$(mktemp -d) ;\
		cd $$CONTROLLER_GEN_TMP_DIR ;\
		go mod init tmp ;\
		go install sigs.k8s.io/controller-tools/cmd/controller-gen@v0.14.0 ;\
		rm -rf $$CONTROLLER_GEN_TMP_DIR ;\
	fi

.PHONY: tidy
tidy:
	go mod tidy
