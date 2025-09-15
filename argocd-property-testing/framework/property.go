package framework

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"
)

// Property represents a testable invariant that must always hold
type Property struct {
	Name        string
	Description string
	Category    PropertyCategory
	Severity    Severity
	Generator   rapid.Generator
	Predicate   PropertyPredicate
	Cleanup     CleanupFunc
}

type PropertyCategory string

const (
	CategoryCoreState       PropertyCategory = "core-state"
	CategorySecurity        PropertyCategory = "security"
	CategoryResilience      PropertyCategory = "resilience"
	CategoryAuditCompliance PropertyCategory = "audit-compliance"
)

type Severity string

const (
	SeverityCritical Severity = "critical"
	SeverityHigh     Severity = "high"
	SeverityMedium   Severity = "medium"
	SeverityLow      Severity = "low"
)

// PropertyPredicate is the function that tests if a property holds
type PropertyPredicate func(ctx context.Context, t *testing.T, input interface{}) error

// CleanupFunc performs cleanup after property testing
type CleanupFunc func(ctx context.Context, t *testing.T, input interface{}) error

// PropertyContext provides access to ArgoCD components during testing
type PropertyContext struct {
	Cluster       *TestCluster
	ArgoCD        *ArgoCDInstance
	GitRepo       *TestGitRepo
	ChaosInject   *ChaosInjector
	MetricsServer *MetricsCollector
}

// TestConfig configures property-based test execution
type TestConfig struct {
	Iterations      int
	Timeout         time.Duration
	ChaosEnabled    bool
	StressLevel     string
	ShrinkFailures  bool
	ClusterType     string
	ParallelWorkers int
}

// DefaultTestConfig returns sensible defaults for property testing
func DefaultTestConfig() *TestConfig {
	return &TestConfig{
		Iterations:      100,
		Timeout:         5 * time.Minute,
		ChaosEnabled:    false,
		StressLevel:     "low",
		ShrinkFailures:  true,
		ClusterType:     "kind",
		ParallelWorkers: 4,
	}
}

// PropertySuite manages execution of multiple properties
type PropertySuite struct {
	Properties []Property
	Config     *TestConfig
	Context    *PropertyContext
}

// NewPropertySuite creates a new property test suite
func NewPropertySuite(config *TestConfig) *PropertySuite {
	if config == nil {
		config = DefaultTestConfig()
	}

	return &PropertySuite{
		Properties: make([]Property, 0),
		Config:     config,
	}
}

// AddProperty adds a property to the test suite
func (ps *PropertySuite) AddProperty(prop Property) {
	ps.Properties = append(ps.Properties, prop)
}

// Setup initializes the test environment
func (ps *PropertySuite) Setup(ctx context.Context, t *testing.T) error {
	// Initialize test cluster
	cluster, err := NewTestCluster(ps.Config.ClusterType)
	if err != nil {
		return fmt.Errorf("failed to create test cluster: %w", err)
	}

	// Deploy ArgoCD
	argocd, err := DeployArgoCD(ctx, cluster)
	if err != nil {
		return fmt.Errorf("failed to deploy ArgoCD: %w", err)
	}

	// Setup test Git repository
	gitRepo, err := NewTestGitRepo()
	if err != nil {
		return fmt.Errorf("failed to create test git repo: %w", err)
	}

	// Initialize chaos injector if enabled
	var chaosInject *ChaosInjector
	if ps.Config.ChaosEnabled {
		chaosInject, err = NewChaosInjector(cluster)
		if err != nil {
			return fmt.Errorf("failed to setup chaos injection: %w", err)
		}
	}

	// Setup metrics collection
	metricsServer, err := NewMetricsCollector(cluster, argocd)
	if err != nil {
		return fmt.Errorf("failed to setup metrics collection: %w", err)
	}

	ps.Context = &PropertyContext{
		Cluster:       cluster,
		ArgoCD:        argocd,
		GitRepo:       gitRepo,
		ChaosInject:   chaosInject,
		MetricsServer: metricsServer,
	}

	return nil
}

// RunProperty executes a single property test with rapid framework
func (ps *PropertySuite) RunProperty(t *testing.T, prop Property) {
	t.Run(prop.Name, func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			ctx, cancel := context.WithTimeout(context.Background(), ps.Config.Timeout)
			defer cancel()

			// Add property context to context
			ctx = context.WithValue(ctx, "propertyContext", ps.Context)

			// Generate test input
			input := prop.Generator.Draw(t, prop.Name+"_input")

			// Setup property-specific context
			if err := ps.setupPropertyContext(ctx, t, prop); err != nil {
				t.Fatalf("Failed to setup property context: %v", err)
			}

			// Execute property test
			err := prop.Predicate(ctx, t, input)

			// Cleanup resources
			if prop.Cleanup != nil {
				if cleanupErr := prop.Cleanup(ctx, t, input); cleanupErr != nil {
					t.Logf("Cleanup error: %v", cleanupErr)
				}
			}

			// Assert property holds
			if err != nil {
				t.Fatalf("Property %s violated: %v", prop.Name, err)
			}
		})
	})
}

// RunAll executes all properties in the suite
func (ps *PropertySuite) RunAll(t *testing.T) {
	ctx := context.Background()

	// Setup test environment
	require.NoError(t, ps.Setup(ctx, t))
	defer ps.Teardown(ctx, t)

	// Run properties by category for better organization
	categories := ps.groupPropertiesByCategory()

	for category, properties := range categories {
		t.Run(string(category), func(t *testing.T) {
			for _, prop := range properties {
				ps.RunProperty(t, prop)
			}
		})
	}
}

// RunStressTest executes properties under high load conditions
func (ps *PropertySuite) RunStressTest(t *testing.T) {
	// Increase iterations for stress testing
	originalIterations := ps.Config.Iterations
	ps.Config.Iterations = 1000

	// Enable concurrent execution
	originalWorkers := ps.Config.ParallelWorkers
	ps.Config.ParallelWorkers = 10

	defer func() {
		ps.Config.Iterations = originalIterations
		ps.Config.ParallelWorkers = originalWorkers
	}()

	ps.RunAll(t)
}

// Teardown cleans up the test environment
func (ps *PropertySuite) Teardown(ctx context.Context, t *testing.T) {
	if ps.Context != nil {
		if ps.Context.Cluster != nil {
			ps.Context.Cluster.Cleanup(ctx)
		}
		if ps.Context.GitRepo != nil {
			ps.Context.GitRepo.Cleanup()
		}
		if ps.Context.MetricsServer != nil {
			ps.Context.MetricsServer.Shutdown(ctx)
		}
	}
}

// setupPropertyContext prepares context for specific property requirements
func (ps *PropertySuite) setupPropertyContext(ctx context.Context, t *testing.T, prop Property) error {
	// Category-specific setup
	switch prop.Category {
	case CategorySecurity:
		return ps.setupSecurityContext(ctx, t)
	case CategoryResilience:
		return ps.setupResilienceContext(ctx, t)
	case CategoryCoreState:
		return ps.setupCoreStateContext(ctx, t)
	case CategoryAuditCompliance:
		return ps.setupAuditContext(ctx, t)
	default:
		return nil
	}
}

func (ps *PropertySuite) setupSecurityContext(ctx context.Context, t *testing.T) error {
	// Setup RBAC test users, malicious manifests, etc.
	return nil
}

func (ps *PropertySuite) setupResilienceContext(ctx context.Context, t *testing.T) error {
	// Enable chaos injection if configured
	if ps.Config.ChaosEnabled && ps.Context.ChaosInject != nil {
		return ps.Context.ChaosInject.Enable(ctx)
	}
	return nil
}

func (ps *PropertySuite) setupCoreStateContext(ctx context.Context, t *testing.T) error {
	// Ensure clean state for core property testing
	return ps.Context.ArgoCD.WaitForStableState(ctx)
}

func (ps *PropertySuite) setupAuditContext(ctx context.Context, t *testing.T) error {
	// Setup audit log monitoring
	return ps.Context.MetricsServer.EnableAuditLogging(ctx)
}

// groupPropertiesByCategory organizes properties for structured execution
func (ps *PropertySuite) groupPropertiesByCategory() map[PropertyCategory][]Property {
	categories := make(map[PropertyCategory][]Property)

	for _, prop := range ps.Properties {
		categories[prop.Category] = append(categories[prop.Category], prop)
	}

	return categories
}

// PropertyTestResult captures the outcome of property testing
type PropertyTestResult struct {
	Property         Property
	Passed           bool
	Iterations       int
	Failures         []PropertyFailure
	ExecutionTime    time.Duration
	CounterExamples  []interface{}
}

// PropertyFailure represents a single property violation
type PropertyFailure struct {
	Input        interface{}
	Error        error
	ClusterState string
	Logs         []string
	Timestamp    time.Time
}

// TestReport aggregates results from property testing
type TestReport struct {
	Suite            string
	TotalProperties  int
	PassedProperties int
	FailedProperties int
	Results          []PropertyTestResult
	GeneratedAt      time.Time
	Environment      map[string]string
}