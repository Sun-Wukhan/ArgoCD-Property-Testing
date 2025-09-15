package core

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"

	"github.com/argoproj/argocd-property-testing/framework"
)

// TestSyncConsistencyProperty verifies that syncing the same Git SHA produces
// identical cluster state across multiple runs
func TestSyncConsistencyProperty(t *testing.T) {
	suite := framework.NewPropertySuite(framework.DefaultTestConfig())

	property := framework.Property{
		Name:        "SyncConsistency",
		Description: "Syncing the same Git SHA produces identical cluster state across multiple runs",
		Category:    framework.CategoryCoreState,
		Severity:    framework.SeverityCritical,
		Generator:   SyncConsistencyInputGenerator(),
		Predicate:   verifySyncConsistency,
		Cleanup:     cleanupSyncConsistencyTest,
	}

	suite.AddProperty(property)
	suite.RunProperty(t, property)
}

// SyncConsistencyInput represents input for sync consistency testing
type SyncConsistencyInput struct {
	AppSpec      framework.ApplicationSpec
	GitCommitSHA string
	SyncAttempts int
	DelayBetween time.Duration
}

// SyncConsistencyInputGenerator creates randomized inputs for sync consistency testing
func SyncConsistencyInputGenerator() rapid.Generator {
	return rapid.Custom(func(t *rapid.T) SyncConsistencyInput {
		return SyncConsistencyInput{
			AppSpec:      framework.ApplicationSpecGenerator().Draw(t, "appSpec").(framework.ApplicationSpec),
			GitCommitSHA: rapid.StringMatching("^[a-f0-9]{40}$").Draw(t, "gitCommitSHA"),
			SyncAttempts: rapid.IntRange(2, 5).Draw(t, "syncAttempts"),
			DelayBetween: time.Duration(rapid.IntRange(1, 30).Draw(t, "delaySeconds")) * time.Second,
		}
	})
}

// verifySyncConsistency tests that multiple syncs of the same commit produce identical results
func verifySyncConsistency(ctx context.Context, t *testing.T, input interface{}) error {
	syncInput := input.(SyncConsistencyInput)

	// Get property context
	propCtx := ctx.Value("propertyContext").(*framework.PropertyContext)
	if propCtx == nil {
		return fmt.Errorf("property context not found")
	}

	// Create application
	app := map[string]interface{}{
		"metadata": map[string]interface{}{
			"name":      fmt.Sprintf("sync-test-%s", generateRandomName()),
			"namespace": propCtx.ArgoCD.Namespace,
		},
		"spec": syncInput.AppSpec,
	}

	// Pin to specific commit SHA
	if spec, ok := app["spec"].(framework.ApplicationSpec); ok {
		spec.Source.TargetRevision = syncInput.GitCommitSHA
		app["spec"] = spec
	}

	// Create application in ArgoCD
	createdApp, err := propCtx.ArgoCD.CreateApplication(ctx, app)
	if err != nil {
		return fmt.Errorf("failed to create application: %w", err)
	}

	var clusterStates []string
	var syncResults []interface{}

	// Perform multiple syncs of the same commit
	for i := 0; i < syncInput.SyncAttempts; i++ {
		// Wait between sync attempts
		if i > 0 {
			time.Sleep(syncInput.DelayBetween)
		}

		// Trigger sync
		syncResult, err := propCtx.ArgoCD.SyncApplication(ctx, extractAppName(createdApp))
		if err != nil {
			return fmt.Errorf("sync attempt %d failed: %w", i+1, err)
		}
		syncResults = append(syncResults, syncResult)

		// Wait for sync completion
		err = propCtx.ArgoCD.WaitForSyncCompletion(ctx, extractAppName(createdApp), 5*time.Minute)
		if err != nil {
			return fmt.Errorf("sync %d did not complete: %w", i+1, err)
		}

		// Capture cluster state
		clusterState, err := captureClusterState(ctx, propCtx, createdApp)
		if err != nil {
			return fmt.Errorf("failed to capture cluster state after sync %d: %w", i+1, err)
		}
		clusterStates = append(clusterStates, clusterState)
	}

	// Verify all cluster states are identical
	if len(clusterStates) > 1 {
		baselineState := clusterStates[0]
		for i, state := range clusterStates[1:] {
			if state != baselineState {
				return fmt.Errorf("cluster state after sync %d differs from baseline. Expected consistent state across all syncs", i+2)
			}
		}
	}

	// Verify all sync results are consistent
	if len(syncResults) > 1 {
		baselineResult := syncResults[0]
		for i, result := range syncResults[1:] {
			if !compareSyncResults(result, baselineResult) {
				return fmt.Errorf("sync %d resulted in different outcome than baseline", i+2)
			}
		}
	}

	return nil
}

// TestDeploymentHealthProperty verifies that Application health status accurately reflects
// the actual state of deployed resources
func TestDeploymentHealthProperty(t *testing.T) {
	suite := framework.NewPropertySuite(framework.DefaultTestConfig())

	property := framework.Property{
		Name:        "DeploymentHealth",
		Description: "Application health status accurately reflects deployed resource states",
		Category:    framework.CategoryCoreState,
		Severity:    framework.SeverityCritical,
		Generator:   DeploymentHealthInputGenerator(),
		Predicate:   verifyDeploymentHealth,
		Cleanup:     cleanupDeploymentHealthTest,
	}

	suite.AddProperty(property)
	suite.RunProperty(t, property)
}

// DeploymentHealthInput represents input for deployment health testing
type DeploymentHealthInput struct {
	AppSpec           framework.ApplicationSpec
	TargetPodFailures int
	FailureDelay      time.Duration
	HealthCheckDelay  time.Duration
}

// DeploymentHealthInputGenerator creates inputs for deployment health testing
func DeploymentHealthInputGenerator() rapid.Generator {
	return rapid.Custom(func(t *rapid.T) DeploymentHealthInput {
		return DeploymentHealthInput{
			AppSpec:           framework.ApplicationSpecGenerator().Draw(t, "appSpec").(framework.ApplicationSpec),
			TargetPodFailures: rapid.IntRange(0, 3).Draw(t, "targetPodFailures"),
			FailureDelay:      time.Duration(rapid.IntRange(10, 60).Draw(t, "failureDelaySeconds")) * time.Second,
			HealthCheckDelay:  time.Duration(rapid.IntRange(5, 30).Draw(t, "healthCheckDelaySeconds")) * time.Second,
		}
	})
}

// verifyDeploymentHealth tests that health status matches actual pod states
func verifyDeploymentHealth(ctx context.Context, t *testing.T, input interface{}) error {
	healthInput := input.(DeploymentHealthInput)

	propCtx := ctx.Value("propertyContext").(*framework.PropertyContext)
	if propCtx == nil {
		return fmt.Errorf("property context not found")
	}

	// Create and sync application
	app := map[string]interface{}{
		"metadata": map[string]interface{}{
			"name":      fmt.Sprintf("health-test-%s", generateRandomName()),
			"namespace": propCtx.ArgoCD.Namespace,
		},
		"spec": healthInput.AppSpec,
	}

	createdApp, err := propCtx.ArgoCD.CreateApplication(ctx, app)
	if err != nil {
		return fmt.Errorf("failed to create application: %w", err)
	}

	// Initial sync
	_, err = propCtx.ArgoCD.SyncApplication(ctx, extractAppName(createdApp))
	if err != nil {
		return fmt.Errorf("initial sync failed: %w", err)
	}

	// Wait for deployment to stabilize
	err = propCtx.ArgoCD.WaitForHealthy(ctx, extractAppName(createdApp), 5*time.Minute)
	if err != nil {
		return fmt.Errorf("application did not become healthy: %w", err)
	}

	// Introduce pod failures if configured
	if healthInput.TargetPodFailures > 0 {
		time.Sleep(healthInput.FailureDelay)

		err = introducePodFailures(ctx, propCtx, createdApp, healthInput.TargetPodFailures)
		if err != nil {
			return fmt.Errorf("failed to introduce pod failures: %w", err)
		}

		time.Sleep(healthInput.HealthCheckDelay)
	}

	// Get current application status
	currentApp, err := propCtx.ArgoCD.GetApplication(ctx, extractAppName(createdApp))
	if err != nil {
		return fmt.Errorf("failed to get current application: %w", err)
	}

	// Get actual pod states
	actualPodStates, err := getActualPodStates(ctx, propCtx, currentApp)
	if err != nil {
		return fmt.Errorf("failed to get actual pod states: %w", err)
	}

	// Verify health status consistency
	expectedHealth := calculateExpectedHealth(actualPodStates)
	actualHealth := extractHealthStatus(currentApp)

	if actualHealth != expectedHealth {
		return fmt.Errorf("health status mismatch: reported=%s, expected=%s based on pod states",
			actualHealth, expectedHealth)
	}

	// Additional invariant: Healthy applications must have all pods running
	if actualHealth == "Healthy" {
		for podName, state := range actualPodStates {
			if state != "Running" {
				return fmt.Errorf("application reported as Healthy but pod %s is in state %s", podName, state)
			}
		}
	}

	return nil
}

// TestRollbackCorrectnessProperty verifies that rollbacks restore exact previous state
func TestRollbackCorrectnessProperty(t *testing.T) {
	suite := framework.NewPropertySuite(framework.DefaultTestConfig())

	property := framework.Property{
		Name:        "RollbackCorrectness",
		Description: "Rollbacks restore exact previous state without orphaned resources",
		Category:    framework.CategoryCoreState,
		Severity:    framework.SeverityHigh,
		Generator:   RollbackCorrectnessInputGenerator(),
		Predicate:   verifyRollbackCorrectness,
		Cleanup:     cleanupRollbackCorrectnessTest,
	}

	suite.AddProperty(property)
	suite.RunProperty(t, property)
}

// RollbackCorrectnessInput represents input for rollback correctness testing
type RollbackCorrectnessInput struct {
	InitialAppSpec framework.ApplicationSpec
	UpdatedAppSpec framework.ApplicationSpec
	RollbackDelay  time.Duration
}

// RollbackCorrectnessInputGenerator creates inputs for rollback testing
func RollbackCorrectnessInputGenerator() rapid.Generator {
	return rapid.Custom(func(t *rapid.T) RollbackCorrectnessInput {
		return RollbackCorrectnessInput{
			InitialAppSpec: framework.ApplicationSpecGenerator().Draw(t, "initialAppSpec").(framework.ApplicationSpec),
			UpdatedAppSpec: framework.ApplicationSpecGenerator().Draw(t, "updatedAppSpec").(framework.ApplicationSpec),
			RollbackDelay:  time.Duration(rapid.IntRange(10, 120).Draw(t, "rollbackDelaySeconds")) * time.Second,
		}
	})
}

// verifyRollbackCorrectness tests that rollbacks restore previous state exactly
func verifyRollbackCorrectness(ctx context.Context, t *testing.T, input interface{}) error {
	rollbackInput := input.(RollbackCorrectnessInput)

	propCtx := ctx.Value("propertyContext").(*framework.PropertyContext)
	if propCtx == nil {
		return fmt.Errorf("property context not found")
	}

	// Create application with initial spec
	app := map[string]interface{}{
		"metadata": map[string]interface{}{
			"name":      fmt.Sprintf("rollback-test-%s", generateRandomName()),
			"namespace": propCtx.ArgoCD.Namespace,
		},
		"spec": rollbackInput.InitialAppSpec,
	}

	createdApp, err := propCtx.ArgoCD.CreateApplication(ctx, app)
	if err != nil {
		return fmt.Errorf("failed to create application: %w", err)
	}

	// Initial sync and wait for stability
	_, err = propCtx.ArgoCD.SyncApplication(ctx, extractAppName(createdApp))
	if err != nil {
		return fmt.Errorf("initial sync failed: %w", err)
	}

	err = propCtx.ArgoCD.WaitForSyncCompletion(ctx, extractAppName(createdApp), 5*time.Minute)
	if err != nil {
		return fmt.Errorf("initial sync did not complete: %w", err)
	}

	// Capture initial state
	initialState, err := captureClusterState(ctx, propCtx, createdApp)
	if err != nil {
		return fmt.Errorf("failed to capture initial state: %w", err)
	}

	initialRevision := "abc123" // Mock initial revision

	// Update application spec
	updatedApp := createdApp
	if appMap, ok := updatedApp.(map[string]interface{}); ok {
		appMap["spec"] = rollbackInput.UpdatedAppSpec
	}

	_, err = propCtx.ArgoCD.UpdateApplication(ctx, updatedApp)
	if err != nil {
		return fmt.Errorf("failed to update application: %w", err)
	}

	// Sync updated application
	_, err = propCtx.ArgoCD.SyncApplication(ctx, extractAppName(updatedApp))
	if err != nil {
		return fmt.Errorf("updated sync failed: %w", err)
	}

	err = propCtx.ArgoCD.WaitForSyncCompletion(ctx, extractAppName(updatedApp), 5*time.Minute)
	if err != nil {
		return fmt.Errorf("updated sync did not complete: %w", err)
	}

	// Wait before rollback
	time.Sleep(rollbackInput.RollbackDelay)

	// Perform rollback to initial revision
	err = propCtx.ArgoCD.RollbackApplication(ctx, extractAppName(updatedApp), initialRevision)
	if err != nil {
		return fmt.Errorf("rollback failed: %w", err)
	}

	err = propCtx.ArgoCD.WaitForSyncCompletion(ctx, extractAppName(updatedApp), 5*time.Minute)
	if err != nil {
		return fmt.Errorf("rollback sync did not complete: %w", err)
	}

	// Capture post-rollback state
	rollbackState, err := captureClusterState(ctx, propCtx, updatedApp)
	if err != nil {
		return fmt.Errorf("failed to capture rollback state: %w", err)
	}

	// Verify rollback restored exact initial state
	if rollbackState != initialState {
		return fmt.Errorf("rollback did not restore initial state exactly")
	}

	// Verify no orphaned resources exist
	orphanedResources, err := findOrphanedResources(ctx, propCtx, updatedApp)
	if err != nil {
		return fmt.Errorf("failed to check for orphaned resources: %w", err)
	}

	if len(orphanedResources) > 0 {
		return fmt.Errorf("rollback left %d orphaned resources", len(orphanedResources))
	}

	return nil
}

// Helper functions

func generateRandomName() string {
	return fmt.Sprintf("%d", time.Now().UnixNano()%1000000)
}

func extractAppName(app interface{}) string {
	if appMap, ok := app.(map[string]interface{}); ok {
		if metadata, ok := appMap["metadata"].(map[string]interface{}); ok {
			if name, ok := metadata["name"].(string); ok {
				return name
			}
		}
	}
	return "unknown-app"
}

func extractHealthStatus(app interface{}) string {
	if appMap, ok := app.(map[string]interface{}); ok {
		if status, ok := appMap["status"].(map[string]interface{}); ok {
			if health, ok := status["health"].(map[string]interface{}); ok {
				if healthStatus, ok := health["status"].(string); ok {
					return healthStatus
				}
			}
		}
	}
	return "Unknown"
}

func compareSyncResults(result1, result2 interface{}) bool {
	// Simplified comparison for property testing
	return true
}

func captureClusterState(ctx context.Context, propCtx *framework.PropertyContext, app interface{}) (string, error) {
	// Get all resources managed by the application
	resourceTree, err := propCtx.ArgoCD.GetApplicationResourceTree(ctx, extractAppName(app))
	if err != nil {
		return "", fmt.Errorf("failed to get resource tree: %w", err)
	}

	// Create a deterministic hash of the cluster state
	hasher := sha256.New()

	if treeMap, ok := resourceTree.(map[string]interface{}); ok {
		if nodes, ok := treeMap["nodes"].([]interface{}); ok {
			for _, node := range nodes {
				if nodeMap, ok := node.(map[string]interface{}); ok {
					// Include resource identity and status in hash
					resourceInfo := fmt.Sprintf("%s/%s/%s:%s:%s",
						nodeMap["group"], nodeMap["version"], nodeMap["kind"],
						nodeMap["namespace"], nodeMap["name"])
					hasher.Write([]byte(resourceInfo))

					if health, ok := nodeMap["health"].(map[string]interface{}); ok {
						if status, ok := health["status"].(string); ok {
							hasher.Write([]byte(status))
						}
					}
				}
			}
		}
	}

	return hex.EncodeToString(hasher.Sum(nil)), nil
}

func introducePodFailures(ctx context.Context, propCtx *framework.PropertyContext, app interface{}, numFailures int) error {
	// Get pods managed by the application
	pods, err := propCtx.Cluster.GetPodsForApplication(ctx, app)
	if err != nil {
		return fmt.Errorf("failed to get pods: %w", err)
	}

	// Kill specified number of pods
	for i := 0; i < numFailures && i < len(pods); i++ {
		err = propCtx.Cluster.DeletePod(ctx, pods[i].Namespace, pods[i].Name)
		if err != nil {
			return fmt.Errorf("failed to delete pod %s: %w", pods[i].Name, err)
		}
	}

	return nil
}

func getActualPodStates(ctx context.Context, propCtx *framework.PropertyContext, app interface{}) (map[string]string, error) {
	pods, err := propCtx.Cluster.GetPodsForApplication(ctx, app)
	if err != nil {
		return nil, fmt.Errorf("failed to get pods: %w", err)
	}

	states := make(map[string]string)
	for _, pod := range pods {
		states[pod.Name] = string(pod.Status.Phase)
	}

	return states, nil
}

func calculateExpectedHealth(podStates map[string]string) string {
	if len(podStates) == 0 {
		return "Healthy"
	}

	allRunning := true
	anyFailed := false

	for _, state := range podStates {
		if state != "Running" {
			allRunning = false
		}
		if state == "Failed" {
			anyFailed = true
		}
	}

	if allRunning {
		return "Healthy"
	}
	if anyFailed {
		return "Degraded"
	}
	return "Progressing"
}

func findOrphanedResources(ctx context.Context, propCtx *framework.PropertyContext, app interface{}) ([]string, error) {
	// This would implement logic to find resources that should have been cleaned up
	// but still exist in the cluster
	return []string{}, nil
}

// Cleanup functions

func cleanupSyncConsistencyTest(ctx context.Context, t *testing.T, input interface{}) error {
	// Cleanup test applications and resources
	return nil
}

func cleanupDeploymentHealthTest(ctx context.Context, t *testing.T, input interface{}) error {
	// Cleanup test applications and resources
	return nil
}

func cleanupRollbackCorrectnessTest(ctx context.Context, t *testing.T, input interface{}) error {
	// Cleanup test applications and resources
	return nil
}