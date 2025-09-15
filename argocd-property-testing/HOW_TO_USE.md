# How to Use the ArgoCD Property Testing Application

This guide provides step-by-step instructions for using the ArgoCD Property-Based Testing framework to validate ArgoCD installations and configurations.

## Prerequisites

Before using this application, ensure you have the following installed:

- **Go 1.19+**: `go version` should show 1.19 or higher
- **Docker**: Required for Kind/K3d clusters
- **kubectl**: Kubernetes command-line tool
- **Kind** (recommended) or **K3d**: For local cluster testing

### Install Prerequisites on macOS
```bash
# Install Go
brew install go

# Install Docker Desktop
# Download from https://www.docker.com/products/docker-desktop

# Install kubectl
brew install kubectl

# Install Kind
brew install kind

# Install K3d (optional)
brew install k3d
```

### Install Prerequisites on Linux
```bash
# Install Go
wget https://go.dev/dl/go1.21.0.linux-amd64.tar.gz
sudo tar -C /usr/local -xzf go1.21.0.linux-amd64.tar.gz
export PATH=$PATH:/usr/local/go/bin

# Install Docker
curl -fsSL https://get.docker.com -o get-docker.sh
sudo sh get-docker.sh

# Install kubectl
curl -LO "https://dl.k8s.io/release/$(curl -L -s https://dl.k8s.io/release/stable.txt)/bin/linux/amd64/kubectl"
sudo install -o root -g root -m 0755 kubectl /usr/local/bin/kubectl

# Install Kind
curl -Lo ./kind https://kind.sigs.k8s.io/dl/v0.20.0/kind-linux-amd64
chmod +x ./kind
sudo mv ./kind /usr/local/bin/kind
```

## Quick Start Guide

### 1. Navigate to the Application Directory
```bash
cd /Users/navid/Documents/Claude-Code/argocd-property-testing
```

### 2. Install Dependencies
```bash
make install-deps
```
This command will:
- Initialize the Go module
- Download required testing libraries (rapid, testify)
- Download Kubernetes client libraries
- Tidy up the module dependencies

### 3. Set Up Test Environment
```bash
make setup-kind
```
This command will:
- Create a Kind cluster named "argocd-property-test"
- Deploy ArgoCD to the cluster
- Wait for ArgoCD components to be ready
- Set up the testing environment

### 4. Run Basic Property Tests
```bash
make test-quick
```
This runs a subset of property tests suitable for PR validation:
- 50 test iterations per property
- 2-minute timeout
- Core and security properties only
- No chaos injection

## Detailed Usage Commands

### Testing Commands

#### Quick Validation Tests
```bash
make test-quick
```
- **Purpose**: Fast validation for development/PR checks
- **Duration**: ~5-10 minutes
- **Coverage**: Core sync properties + basic security
- **Iterations**: 50 per property

#### Comprehensive Test Suite
```bash
make test-full
```
- **Purpose**: Complete property validation
- **Duration**: ~30-60 minutes
- **Coverage**: All properties across all categories
- **Iterations**: 100 per property (configurable)

#### Security-Focused Testing
```bash
make test-security
```
- **Purpose**: RBAC, secrets, and access control validation
- **Duration**: ~15-30 minutes
- **Coverage**: Security properties only
- **Focus**: Authentication, authorization, secret handling

#### Core State Testing
```bash
make test-core
```
- **Purpose**: GitOps sync consistency validation
- **Duration**: ~15-30 minutes
- **Coverage**: Core state properties only
- **Focus**: Sync operations, health checks, rollbacks

#### Resilience Testing
```bash
make test-resilience
```
- **Purpose**: Chaos engineering and failure recovery
- **Duration**: ~45-90 minutes
- **Coverage**: Resilience properties with chaos injection
- **Focus**: Pod failures, network issues, resource constraints

#### Stress Testing
```bash
make test-stress
```
- **Purpose**: High-load validation and performance testing
- **Duration**: ~2-4 hours
- **Coverage**: All properties under stress conditions
- **Characteristics**:
  - 1000 iterations per property
  - 10 parallel workers
  - Chaos injection enabled
  - 30-minute timeout

### Environment Management Commands

#### Set Up Kind Cluster
```bash
make setup-kind
```
Creates a Kind-based test environment with ArgoCD installed.

#### Set Up K3d Cluster
```bash
make setup-k3d
```
Creates a K3d-based test environment with ArgoCD installed.

#### Set Up Local Environment
```bash
make setup-local
```
Automatically detects and sets up the configured cluster type (default: Kind).

#### Clean Up Resources
```bash
make clean
```
- Deletes test clusters (Kind and K3d)
- Removes test artifacts
- Cleans up temporary files

#### Clean Up Artifacts Only
```bash
make clean-artifacts
```
- Removes test artifacts and reports
- Keeps clusters running

### Utility Commands

#### Generate Test Report
```bash
make report
```
Displays the latest test report from `PROPERTY_TEST_REPORT.md`.

#### Check Dependencies
```bash
make check-deps
```
Validates that all required tools are installed and accessible.

#### Get Help
```bash
make help
```
Shows all available targets with descriptions and usage examples.

## Advanced Configuration

### Environment Variables

You can customize test execution using environment variables:

```bash
# Test Configuration
TEST_ITERATIONS=200        # Number of iterations per property (default: 100)
TEST_TIMEOUT=10m          # Timeout for test execution (default: 5m)
CLUSTER_TYPE=k3d          # Cluster type: kind, k3d (default: kind)
CHAOS_ENABLED=true        # Enable chaos injection (default: false)
STRESS_LEVEL=high         # Stress level: low, medium, high (default: low)
PARALLEL_WORKERS=8        # Number of parallel workers (default: 4)

# Debug Configuration
DEBUG=true                # Enable verbose debug output
SHRINK_FAILURES=true      # Enable counterexample shrinking
```

### Custom Test Execution Examples

#### High-Intensity Security Testing
```bash
make test-security TEST_ITERATIONS=500 TEST_TIMEOUT=15m CHAOS_ENABLED=true
```

#### Performance Benchmarking
```bash
make test-full TEST_ITERATIONS=1000 PARALLEL_WORKERS=12 STRESS_LEVEL=high
```

#### Development Testing with Debug Output
```bash
make dev-test
```
This runs tests with:
- Verbose output enabled
- Debug logging
- Failure shrinking enabled
- Reduced iterations for faster feedback

#### K3d-Based Testing
```bash
make setup-k3d
make test-full CLUSTER_TYPE=k3d
```

## CI/CD Integration

### GitHub Actions Integration
```bash
make ci-test
```
Optimized for CI environments:
- Sets up Kind cluster
- Runs quick property tests
- Automatically cleans up

### Nightly Comprehensive Testing
```bash
make nightly-test
```
For scheduled comprehensive validation:
- 500 iterations per property
- Full test coverage
- Generates detailed report

### Security Scanning
```bash
make security-scan
```
For security-focused CI pipelines:
- 200 iterations of security properties
- RBAC validation
- Secret handling verification

## Troubleshooting

### Common Issues and Solutions

#### "kind not found" Error
```bash
# Install Kind
brew install kind  # macOS
# or follow Linux installation instructions above
```

#### "kubectl connection refused" Error
```bash
# Check cluster status
kind get clusters
kubectl cluster-info --context kind-argocd-property-test

# Restart cluster if needed
make clean
make setup-kind
```

#### "Go module not found" Error
```bash
# Reinitialize dependencies
make install-deps
go mod tidy
```

#### Tests Timing Out
```bash
# Increase timeout
make test-quick TEST_TIMEOUT=10m
```

#### ArgoCD Not Ready
```bash
# Check ArgoCD status
kubectl get pods -n argocd
kubectl logs -n argocd -l app.kubernetes.io/name=argocd-server

# Redeploy if needed
make clean
make setup-kind
```

### Debug Mode Testing

For troubleshooting test failures:

```bash
# Run with maximum verbosity
DEBUG=true SHRINK_FAILURES=true make test-quick

# Run individual test categories
make test-core DEBUG=true
make test-security DEBUG=true
```

### Performance Profiling

```bash
make profile
```
This generates CPU and memory profiles for performance analysis:
- `cpu.prof` - CPU usage profile
- `mem.prof` - Memory allocation profile

Analyze with:
```bash
go tool pprof cpu.prof
go tool pprof mem.prof
```

## Test Reports and Analysis

After running tests, check the generated report:

```bash
cat PROPERTY_TEST_REPORT.md
```

The report includes:
- Test execution summary
- Property validation results
- Counterexample details for failures
- Performance metrics
- Recommendations for fixes

## Best Practices

### Development Workflow
1. `make install-deps` - One-time setup
2. `make setup-kind` - Create test environment
3. `make dev-test` - Quick feedback during development
4. `make test-quick` - Validation before commits
5. `make clean` - Cleanup when switching contexts

### CI/CD Workflow
1. `make ci-test` - Fast validation in pull requests
2. `make nightly-test` - Comprehensive nightly validation
3. `make security-scan` - Security-focused validation

### Production Validation
1. `make test-full` - Complete validation
2. `make test-stress` - Load testing
3. `make report` - Analysis and documentation

## Next Steps

Once you're comfortable with basic usage:

1. **Customize Properties**: Modify test properties in `framework/property.go`
2. **Add New Generators**: Extend generators in `framework/generators.go`
3. **Implement Custom Tests**: Add tests in appropriate category directories
4. **Configure Chaos**: Customize chaos injection patterns
5. **Integrate with CI**: Set up automated testing pipelines

For more detailed information, see the main `README.md` file.