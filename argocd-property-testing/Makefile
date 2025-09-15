# ArgoCD Property-Based Testing Makefile

.PHONY: test test-quick test-full test-stress test-security test-core test-resilience
.PHONY: setup-kind setup-k3d setup-local clean report install-deps help

# Default configuration
CLUSTER_TYPE ?= kind
TEST_ITERATIONS ?= 100
TEST_TIMEOUT ?= 5m
CHAOS_ENABLED ?= false
STRESS_LEVEL ?= low
PARALLEL_WORKERS ?= 4

# Test execution targets

## Run quick property tests (subset for PR validation)
test-quick:
	@echo "Running quick property tests..."
	TEST_ITERATIONS=50 \
	TEST_TIMEOUT=2m \
	CHAOS_ENABLED=false \
	go test -v -count=1 ./core/... ./security/...

## Run full property test suite
test-full:
	@echo "Running comprehensive property test suite..."
	TEST_ITERATIONS=$(TEST_ITERATIONS) \
	TEST_TIMEOUT=$(TEST_TIMEOUT) \
	CLUSTER_TYPE=$(CLUSTER_TYPE) \
	CHAOS_ENABLED=$(CHAOS_ENABLED) \
	STRESS_LEVEL=$(STRESS_LEVEL) \
	go test -v -count=1 ./...

## Run stress tests with high concurrency
test-stress:
	@echo "Running stress tests with high load..."
	TEST_ITERATIONS=1000 \
	TEST_TIMEOUT=30m \
	CLUSTER_TYPE=$(CLUSTER_TYPE) \
	CHAOS_ENABLED=true \
	STRESS_LEVEL=high \
	PARALLEL_WORKERS=10 \
	go test -v -count=1 ./...

## Run only security properties
test-security:
	@echo "Running security property tests..."
	TEST_CATEGORY=security \
	TEST_ITERATIONS=$(TEST_ITERATIONS) \
	TEST_TIMEOUT=$(TEST_TIMEOUT) \
	go test -v -count=1 ./security/...

## Run only core state properties
test-core:
	@echo "Running core state property tests..."
	TEST_CATEGORY=core \
	TEST_ITERATIONS=$(TEST_ITERATIONS) \
	TEST_TIMEOUT=$(TEST_TIMEOUT) \
	go test -v -count=1 ./core/...

## Run only resilience properties (with chaos enabled)
test-resilience:
	@echo "Running resilience property tests..."
	TEST_CATEGORY=resilience \
	TEST_ITERATIONS=$(TEST_ITERATIONS) \
	TEST_TIMEOUT=10m \
	CHAOS_ENABLED=true \
	go test -v -count=1 ./resilience/...

# Environment setup targets

## Set up Kind cluster for testing
setup-kind:
	@echo "Setting up Kind cluster..."
	@if ! kind get clusters | grep -q argocd-property-test; then \
		kind create cluster --name argocd-property-test; \
	fi
	@kubectl cluster-info --context kind-argocd-property-test
	@$(MAKE) deploy-argocd CLUSTER_TYPE=kind

## Set up K3d cluster for testing
setup-k3d:
	@echo "Setting up K3d cluster..."
	@if ! k3d cluster list | grep -q argocd-property-test; then \
		k3d cluster create argocd-property-test --agents 2; \
	fi
	@kubectl cluster-info --context k3d-argocd-property-test
	@$(MAKE) deploy-argocd CLUSTER_TYPE=k3d

## Set up local test environment
setup-local: check-deps
	@echo "Setting up local test environment..."
	@$(MAKE) setup-$(CLUSTER_TYPE)
	@echo "Installing test dependencies..."
	@go mod download
	@go mod tidy

## Deploy ArgoCD to test cluster
deploy-argocd:
	@echo "Deploying ArgoCD to $(CLUSTER_TYPE) cluster..."
	@kubectl create namespace argocd --dry-run=client -o yaml | kubectl apply -f -
	@kubectl apply -n argocd -f https://raw.githubusercontent.com/argoproj/argo-cd/stable/manifests/install.yaml
	@echo "Waiting for ArgoCD to be ready..."
	@kubectl wait --for=condition=ready pod -l app.kubernetes.io/name=argocd-server -n argocd --timeout=300s || true
	@kubectl wait --for=condition=ready pod -l app.kubernetes.io/name=argocd-application-controller -n argocd --timeout=300s || true
	@kubectl wait --for=condition=ready pod -l app.kubernetes.io/name=argocd-repo-server -n argocd --timeout=300s || true

# Cleanup targets

## Clean up test clusters and resources
clean:
	@echo "Cleaning up test resources..."
	@-kind delete cluster --name argocd-property-test 2>/dev/null || true
	@-k3d cluster delete argocd-property-test 2>/dev/null || true
	@-rm -rf test-artifacts/

## Clean up test artifacts only
clean-artifacts:
	@echo "Cleaning up test artifacts..."
	@rm -rf test-artifacts/
	@rm -f PROPERTY_TEST_REPORT.md

# Utility targets

## Generate test report from last run
report:
	@echo "Generating test report..."
	@if [ -f PROPERTY_TEST_REPORT.md ]; then \
		echo "Latest test report:"; \
		cat PROPERTY_TEST_REPORT.md; \
	else \
		echo "No test report found. Run tests first."; \
	fi

## Install testing dependencies
install-deps:
	@echo "Installing testing dependencies..."
	@go mod init github.com/argoproj/argocd-property-testing 2>/dev/null || true
	@go get pgregory.net/rapid@latest
	@go get github.com/stretchr/testify@latest
	@go get k8s.io/api/apps/v1@latest
	@go get k8s.io/api/core/v1@latest
	@go get k8s.io/api/rbac/v1@latest
	@go get k8s.io/apimachinery/pkg/apis/meta/v1@latest
	@go get k8s.io/client-go@latest
	@go mod tidy

## Check if required dependencies are installed
check-deps:
	@echo "Checking dependencies..."
	@command -v kubectl >/dev/null 2>&1 || { echo "kubectl is required but not installed. Aborting." >&2; exit 1; }
	@if [ "$(CLUSTER_TYPE)" = "kind" ]; then \
		command -v kind >/dev/null 2>&1 || { echo "kind is required but not installed. Aborting." >&2; exit 1; }; \
	fi
	@if [ "$(CLUSTER_TYPE)" = "k3d" ]; then \
		command -v k3d >/dev/null 2>&1 || { echo "k3d is required but not installed. Aborting." >&2; exit 1; }; \
	fi
	@go version >/dev/null 2>&1 || { echo "Go is required but not installed. Aborting." >&2; exit 1; }

# CI/CD integration targets

## Target for GitHub Actions
ci-test:
	@echo "Running CI property tests..."
	@$(MAKE) setup-local CLUSTER_TYPE=kind
	@$(MAKE) test-quick
	@$(MAKE) clean

## Target for nightly comprehensive testing
nightly-test:
	@echo "Running nightly comprehensive tests..."
	@$(MAKE) setup-local CLUSTER_TYPE=kind
	@$(MAKE) test-full TEST_ITERATIONS=500
	@$(MAKE) report
	@$(MAKE) clean

## Target for security-focused testing
security-scan:
	@echo "Running security-focused property tests..."
	@$(MAKE) setup-local CLUSTER_TYPE=kind
	@$(MAKE) test-security TEST_ITERATIONS=200
	@$(MAKE) report
	@$(MAKE) clean

## Target for performance benchmarking
benchmark:
	@echo "Running performance benchmarks..."
	@$(MAKE) setup-local CLUSTER_TYPE=kind
	@go test -bench=. -benchmem ./...
	@$(MAKE) clean

# Documentation and help

## Show help information
help:
	@echo "ArgoCD Property-Based Testing Makefile"
	@echo ""
	@echo "USAGE:"
	@echo "  make [target] [variables]"
	@echo ""
	@echo "TARGETS:"
	@grep -E '^## ' $(MAKEFILE_LIST) | sed 's/^## /  /'
	@echo ""
	@echo "VARIABLES:"
	@echo "  CLUSTER_TYPE      Cluster type: kind, k3d (default: kind)"
	@echo "  TEST_ITERATIONS   Number of test iterations (default: 100)"
	@echo "  TEST_TIMEOUT      Test timeout duration (default: 5m)"
	@echo "  CHAOS_ENABLED     Enable chaos injection: true, false (default: false)"
	@echo "  STRESS_LEVEL      Stress level: low, medium, high (default: low)"
	@echo "  PARALLEL_WORKERS  Number of parallel workers (default: 4)"
	@echo ""
	@echo "EXAMPLES:"
	@echo "  make test-quick                     # Quick tests for PR validation"
	@echo "  make test-full CLUSTER_TYPE=k3d     # Full tests on K3d"
	@echo "  make test-stress CHAOS_ENABLED=true # Stress tests with chaos"
	@echo "  make test-security                  # Security properties only"
	@echo ""
	@echo "GETTING STARTED:"
	@echo "  make install-deps   # Install Go dependencies"
	@echo "  make setup-kind     # Setup Kind cluster with ArgoCD"
	@echo "  make test-quick     # Run basic property tests"

# Development targets

## Run tests in development mode with verbose output
dev-test:
	@echo "Running development tests with verbose output..."
	DEBUG=true \
	SHRINK_FAILURES=true \
	TEST_ITERATIONS=10 \
	go test -v -count=1 ./core/...

## Validate property definitions without running tests
validate-properties:
	@echo "Validating property definitions..."
	@go test -v -count=1 -run TestPropertyDefinitions ./framework/... || echo "No property definition tests found"

## Profile test performance
profile:
	@echo "Profiling test performance..."
	@go test -cpuprofile=cpu.prof -memprofile=mem.prof -bench=. ./... || echo "No benchmarks found"
	@echo "Use 'go tool pprof cpu.prof' to analyze performance"

## Initialize the project
init: install-deps
	@echo "Initializing ArgoCD Property Testing project..."
	@go mod tidy
	@echo "Project initialized successfully!"
	@echo "Run 'make help' for available commands"

# Default target
all: install-deps test-full report

.DEFAULT_GOAL := help