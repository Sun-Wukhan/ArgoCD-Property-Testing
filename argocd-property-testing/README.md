# ArgoCD Property-Based Testing Suite

This is an independent property-based testing framework for ArgoCD that validates core invariants across DevOps resilience and security posture.

## Overview

Property-based testing validates that certain properties (invariants) always hold true, regardless of the input data. This approach is particularly effective for testing complex distributed systems like ArgoCD where edge cases and race conditions can cause subtle failures.

## Test Categories

### Core State Properties
- **Sync Consistency**: Syncing the same Git SHA produces identical cluster state
- **Deployment Health**: Applications converge to desired state
- **Rollback Correctness**: Rollbacks restore exact previous state

### Security Properties
- **RBAC Enforcement**: Users cannot escalate privileges
- **Secret Integrity**: Invalid secrets cause sync failures
- **Webhook Safety**: Only verified webhooks trigger syncs
- **Supply Chain Guardrails**: Only signed images are deployed

### Resilience Properties
- **Idempotency**: Multiple syncs don't create duplicates
- **Concurrency Safety**: Mass syncs don't deadlock
- **Failure Recovery**: Graceful handling of transient failures

### Audit & Compliance Properties
- **Audit Trail Completeness**: All operations are logged
- **Deletion Hygiene**: No dangling resources after cleanup

## Getting Started

### Prerequisites
```bash
# Install Go 1.21+
go version

# Install kubectl
kubectl version --client

# Install Kind for local testing
kind version

# Install testing dependencies
go mod init argocd-property-testing
go get pgregory.net/rapid@latest
go get github.com/stretchr/testify@latest
go get k8s.io/api/apps/v1
go get k8s.io/api/core/v1
go get k8s.io/api/rbac/v1
go get k8s.io/apimachinery/pkg/apis/meta/v1
```

### Quick Start
```bash
# Set up test cluster
make setup-kind

# Run quick tests (PR validation)
make test-quick

# Run comprehensive test suite
make test-full

# Run security-focused tests
make test-security

# Run stress tests with chaos injection
make test-stress CHAOS_ENABLED=true
```

## Running Tests

### Local Development
```bash
# Run all property tests with basic fuzzing
go test ./... -v -count=100

# Run with extensive fuzzing
go test ./... -v -count=1000 -timeout=30m

# Run specific property category
go test ./security -v -count=500

# Run with chaos injection enabled
CHAOS_ENABLED=true go test ./resilience -v
```

### CI/CD Integration
```bash
# Nightly comprehensive run
make test-full

# PR validation (subset)
make test-quick

# Stress testing
make test-stress
```

## Test Configuration

### Environment Variables
- `CHAOS_ENABLED`: Enable chaos injection for resilience tests
- `STRESS_LEVEL`: Set to "high" for 1000+ concurrent Applications
- `TEST_DURATION`: Duration for soak tests (e.g., "24h")
- `CLUSTER_TYPE`: "kind", "k3d", "aks", "eks", "gke"
- `SHRINK_FAILURES`: Auto-minimize failing test cases
- `TEST_ITERATIONS`: Number of test iterations (default: 100)
- `TEST_TIMEOUT`: Test timeout duration (default: 5m)

### Test Fixtures
- `/fixtures/manifests/`: Invalid YAML manifests for negative testing
- `/fixtures/rbac/`: RBAC configurations for privilege escalation tests
- `/fixtures/secrets/`: Malformed secrets and SOPS configs
- `/fixtures/images/`: Container image variations (unsigned, :latest tags)

## Test Implementation

### Generators
Property tests use randomized input generators:
- Git repositories with malformed commits
- Kubernetes manifests with resource conflicts
- RBAC bindings with privilege escalation attempts
- Chaos events (pod kills, network partitions, API throttling)

### Assertions
Each property defines invariants that must always hold:
- Cluster state matches Git manifests after sync
- Health status accurately reflects pod status
- RBAC denies unauthorized operations
- Audit logs capture all state changes

### Counterexample Shrinking
When properties fail, the framework automatically minimizes the failing input to the smallest reproducible case for easier debugging.

## Cluster Requirements

### Local Testing
- Kind or K3d cluster
- ArgoCD installed via manifests
- kubectl configured

### Cloud Testing
- AKS/EKS/GKE cluster for scale testing
- ArgoCD Helm chart deployment
- Chaos engineering tools (Litmus/Pumba)

## Directory Structure

```
argocd-property-testing/
├── README.md                   # This file
├── Makefile                    # Test execution targets
├── go.mod                      # Go module dependencies
├── main_test.go               # Main test suite runner
├── framework/                 # Core testing framework
│   ├── property.go           # Property definitions and suite management
│   ├── generators.go         # Randomized input generators
│   ├── cluster.go           # Test cluster management
│   ├── argocd.go            # ArgoCD instance management
│   └── report.go            # Test report generation
├── core/                     # Core state property tests
│   ├── sync_consistency_test.go
│   ├── deployment_health_test.go
│   └── rollback_correctness_test.go
├── security/                 # Security property tests
│   ├── rbac_enforcement_test.go
│   ├── secret_integrity_test.go
│   ├── webhook_safety_test.go
│   └── supply_chain_test.go
├── resilience/              # Resilience property tests
│   ├── idempotency_test.go
│   ├── concurrency_test.go
│   └── failure_recovery_test.go
└── fixtures/               # Test data and configurations
    ├── manifests/
    ├── rbac/
    ├── secrets/
    └── images/
```

## Troubleshooting

### Common Issues
- **Flaky Tests**: Check for race conditions, increase timeouts
- **Resource Exhaustion**: Use smaller test datasets or more nodes
- **Permission Errors**: Verify RBAC setup in test cluster

### Debug Mode
Set `DEBUG=true` to enable verbose logging and state snapshots.

### Test Artifacts
Failed tests generate:
- Cluster state snapshots
- ArgoCD controller logs
- Minimal reproduction cases
- Metrics and timing data

## Integration with ArgoCD Repository

This framework is designed to be used independently or integrated into the main ArgoCD repository:

1. **Independent Testing**: Run against any ArgoCD installation
2. **CI Integration**: Add to ArgoCD's GitHub Actions/GitLab CI
3. **Development Testing**: Use during ArgoCD development and testing

## Contributing

1. Add new properties to appropriate category directories
2. Update generators to cover new attack vectors
3. Extend chaos injection scenarios
4. Add new cluster management features

## License

This property-based testing framework follows the same license as ArgoCD.