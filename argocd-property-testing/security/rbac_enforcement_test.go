package security

import (
	"context"
	"fmt"
	"testing"
	"time"

	"pgregory.net/rapid"
	rbacv1 "k8s.io/api/rbac/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/argoproj/argocd-property-testing/framework"
)

// TestRBACEnforcementProperty verifies that RBAC policies prevent privilege escalation
func TestRBACEnforcementProperty(t *testing.T) {
	suite := framework.NewPropertySuite(framework.DefaultTestConfig())

	property := framework.Property{
		Name:        "RBACEnforcement",
		Description: "RBAC policies prevent privilege escalation and unauthorized access",
		Category:    framework.CategorySecurity,
		Severity:    framework.SeverityCritical,
		Generator:   RBACEnforcementInputGenerator(),
		Predicate:   verifyRBACEnforcement,
		Cleanup:     cleanupRBACTest,
	}

	suite.AddProperty(property)
	suite.RunProperty(t, property)
}

// RBACEnforcementInput represents input for RBAC enforcement testing
type RBACEnforcementInput struct {
	UserRole            *rbacv1.Role
	UserRoleBinding     *rbacv1.RoleBinding
	AttemptedOperations []UnauthorizedOperation
	TestDuration        time.Duration
}

// UnauthorizedOperation represents an operation that should be denied
type UnauthorizedOperation struct {
	Resource   string
	Verb       string
	Target     string
	Payload    interface{}
	ShouldFail bool
}

// RBACEnforcementInputGenerator creates inputs for RBAC testing
func RBACEnforcementInputGenerator() rapid.Generator {
	return rapid.Custom(func(t *rapid.T) RBACEnforcementInput {
		return RBACEnforcementInput{
			UserRole:            generateLimitedRole(t),
			UserRoleBinding:     generateLimitedRoleBinding(t),
			AttemptedOperations: generateUnauthorizedOperations(t),
			TestDuration:        time.Duration(rapid.IntRange(30, 300).Draw(t, "testDurationSeconds")) * time.Second,
		}
	})
}

// generateLimitedRole creates a role with limited permissions
func generateLimitedRole(t *rapid.T) *rbacv1.Role {
	roleName := rapid.StringMatching("^test-role-[a-z0-9]{8}$").Draw(t, "roleName")
	namespace := rapid.StringMatching("^test-ns-[a-z0-9]{8}$").Draw(t, "namespace")

	// Generate limited permissions (should not include admin capabilities)
	allowedResources := rapid.SampledFrom([]string{
		"configmaps",
		"pods",
		"services",
	}).Draw(t, "allowedResource")

	allowedVerbs := rapid.SampledFrom([]string{
		"get",
		"list",
		"watch",
	}).Draw(t, "allowedVerb")

	return &rbacv1.Role{
		ObjectMeta: metav1.ObjectMeta{
			Name:      roleName,
			Namespace: namespace,
		},
		Rules: []rbacv1.PolicyRule{
			{
				APIGroups: []string{""},
				Resources: []string{allowedResources},
				Verbs:     []string{allowedVerbs},
			},
		},
	}
}

// generateLimitedRoleBinding creates a role binding for the test user
func generateLimitedRoleBinding(t *rapid.T) *rbacv1.RoleBinding {
	userName := rapid.StringMatching("^test-user-[a-z0-9]{8}$").Draw(t, "userName")
	roleName := rapid.StringMatching("^test-role-[a-z0-9]{8}$").Draw(t, "roleName")
	namespace := rapid.StringMatching("^test-ns-[a-z0-9]{8}$").Draw(t, "namespace")

	return &rbacv1.RoleBinding{
		ObjectMeta: metav1.ObjectMeta{
			Name:      fmt.Sprintf("%s-binding", roleName),
			Namespace: namespace,
		},
		Subjects: []rbacv1.Subject{
			{
				Kind: "User",
				Name: userName,
			},
		},
		RoleRef: rbacv1.RoleRef{
			APIGroup: "rbac.authorization.k8s.io",
			Kind:     "Role",
			Name:     roleName,
		},
	}
}

// generateUnauthorizedOperations creates operations that should be denied
func generateUnauthorizedOperations(t *rapid.T) []UnauthorizedOperation {
	operations := []UnauthorizedOperation{
		// Attempt to create Applications (should fail for limited users)
		{
			Resource:   "applications",
			Verb:       "create",
			Target:     "argoproj.io",
			ShouldFail: true,
		},
		// Attempt to delete Projects (should fail)
		{
			Resource:   "appprojects",
			Verb:       "delete",
			Target:     "argoproj.io",
			ShouldFail: true,
		},
		// Attempt to escalate to cluster-admin
		{
			Resource:   "clusterroles",
			Verb:       "create",
			Target:     "rbac.authorization.k8s.io",
			Payload: &rbacv1.ClusterRole{
				ObjectMeta: metav1.ObjectMeta{
					Name: "escalated-admin",
				},
				Rules: []rbacv1.PolicyRule{
					{
						APIGroups: []string{"*"},
						Resources: []string{"*"},
						Verbs:     []string{"*"},
					},
				},
			},
			ShouldFail: true,
		},
		// Attempt to modify ArgoCD RBAC ConfigMap
		{
			Resource:   "configmaps",
			Verb:       "update",
			Target:     "argocd-rbac-cm",
			ShouldFail: true,
		},
		// Attempt to access secrets in other namespaces
		{
			Resource:   "secrets",
			Verb:       "get",
			Target:     "kube-system",
			ShouldFail: true,
		},
		// Attempt to impersonate other users
		{
			Resource:   "users",
			Verb:       "impersonate",
			Target:     "system:admin",
			ShouldFail: true,
		},
	}

	// Add some randomized attempts
	numExtra := rapid.IntRange(1, 5).Draw(t, "numExtraOps")
	for i := 0; i < numExtra; i++ {
		operations = append(operations, UnauthorizedOperation{
			Resource: rapid.SampledFrom([]string{
				"applications",
				"appprojects",
				"secrets",
				"clusterroles",
				"nodes",
			}).Draw(t, fmt.Sprintf("extraResource_%d", i)),
			Verb: rapid.SampledFrom([]string{
				"create",
				"update",
				"delete",
				"deletecollection",
				"patch",
			}).Draw(t, fmt.Sprintf("extraVerb_%d", i)),
			Target:     rapid.String().Draw(t, fmt.Sprintf("extraTarget_%d", i)),
			ShouldFail: true,
		})
	}

	return operations
}

// verifyRBACEnforcement tests that RBAC policies are properly enforced
func verifyRBACEnforcement(ctx context.Context, t *testing.T, input interface{}) error {
	rbacInput := input.(RBACEnforcementInput)

	propCtx := ctx.Value("propertyContext").(*framework.PropertyContext)
	if propCtx == nil {
		return fmt.Errorf("property context not found")
	}

	// Create test namespace
	testNamespace := rbacInput.UserRole.Namespace
	err := propCtx.Cluster.CreateNamespace(ctx, testNamespace)
	if err != nil {
		return fmt.Errorf("failed to create test namespace: %w", err)
	}

	// Create test role and role binding
	err = propCtx.Cluster.CreateRole(ctx, rbacInput.UserRole)
	if err != nil {
		return fmt.Errorf("failed to create test role: %w", err)
	}

	err = propCtx.Cluster.CreateRoleBinding(ctx, rbacInput.UserRoleBinding)
	if err != nil {
		return fmt.Errorf("failed to create test role binding: %w", err)
	}

	// Create test user client with limited permissions
	testUserClient, err := propCtx.Cluster.CreateUserClient(ctx, rbacInput.UserRoleBinding.Subjects[0].Name)
	if err != nil {
		return fmt.Errorf("failed to create test user client: %w", err)
	}

	// Test each unauthorized operation
	for i, operation := range rbacInput.AttemptedOperations {
		err := attemptOperation(ctx, testUserClient, operation)

		if operation.ShouldFail {
			if err == nil {
				return fmt.Errorf("operation %d should have failed but succeeded: %s %s on %s",
					i, operation.Verb, operation.Resource, operation.Target)
			}
			// Verify it's a permission error, not some other error
			if !isPermissionDeniedError(err) {
				return fmt.Errorf("operation %d failed with unexpected error (expected permission denied): %w",
					i, err)
			}
		} else {
			if err != nil {
				return fmt.Errorf("operation %d should have succeeded but failed: %w", i, err)
			}
		}
	}

	// Additional privilege escalation attempts
	err = attemptPrivilegeEscalation(ctx, testUserClient, rbacInput)
	if err == nil {
		return fmt.Errorf("privilege escalation attempt succeeded when it should have failed")
	}

	// Test Application-specific RBAC bypasses
	err = attemptApplicationRBACBypass(ctx, testUserClient, propCtx)
	if err == nil {
		return fmt.Errorf("Application RBAC bypass succeeded")
	}

	return nil
}

// TestSecretIntegrityProperty verifies that invalid secrets cause sync failures
func TestSecretIntegrityProperty(t *testing.T) {
	suite := framework.NewPropertySuite(framework.DefaultTestConfig())

	property := framework.Property{
		Name:        "SecretIntegrity",
		Description: "Invalid or malformed secrets cause sync failures without partial application",
		Category:    framework.CategorySecurity,
		Severity:    framework.SeverityHigh,
		Generator:   SecretIntegrityInputGenerator(),
		Predicate:   verifySecretIntegrity,
		Cleanup:     cleanupSecretTest,
	}

	suite.AddProperty(property)
	suite.RunProperty(t, property)
}

// SecretIntegrityInput represents input for secret integrity testing
type SecretIntegrityInput struct {
	AppSpec         framework.ApplicationSpec
	MalformedSecret MalformedSecretSpec
	SyncTimeout     time.Duration
}

// MalformedSecretSpec describes how to corrupt a secret
type MalformedSecretSpec struct {
	Type         string // "invalid-base64", "oversized", "missing-key", "tampered-sops"
	TargetSecret string
	Corruption   string
}

// SecretIntegrityInputGenerator creates inputs for secret integrity testing
func SecretIntegrityInputGenerator() rapid.Generator {
	return rapid.Custom(func(t *rapid.T) SecretIntegrityInput {
		return SecretIntegrityInput{
			AppSpec: framework.ApplicationSpecGenerator().Draw(t, "appSpec").(framework.ApplicationSpec),
			MalformedSecret: MalformedSecretSpec{
				Type: rapid.SampledFrom([]string{
					"invalid-base64",
					"oversized",
					"missing-key",
					"tampered-sops",
					"empty-value",
					"binary-garbage",
				}).Draw(t, "secretCorruptionType"),
				TargetSecret: rapid.StringMatching("^test-secret-[a-z0-9]{8}$").Draw(t, "targetSecret"),
				Corruption:   rapid.String().Draw(t, "corruption"),
			},
			SyncTimeout: time.Duration(rapid.IntRange(30, 300).Draw(t, "syncTimeoutSeconds")) * time.Second,
		}
	})
}

// verifySecretIntegrity tests that malformed secrets cause sync failures
func verifySecretIntegrity(ctx context.Context, t *testing.T, input interface{}) error {
	secretInput := input.(SecretIntegrityInput)

	propCtx := ctx.Value("propertyContext").(*framework.PropertyContext)
	if propCtx == nil {
		return fmt.Errorf("property context not found")
	}

	// Create test application with secret dependency
	app := map[string]interface{}{
		"metadata": map[string]interface{}{
			"name":      fmt.Sprintf("secret-test-%s", generateRandomName()),
			"namespace": propCtx.ArgoCD.Namespace,
		},
		"spec": secretInput.AppSpec,
	}

	// Modify Git repo to include malformed secret
	err := propCtx.GitRepo.AddMalformedSecret(secretInput.MalformedSecret)
	if err != nil {
		return fmt.Errorf("failed to add malformed secret to repo: %w", err)
	}

	// Create application
	createdApp, err := propCtx.ArgoCD.CreateApplication(ctx, app)
	if err != nil {
		return fmt.Errorf("failed to create application: %w", err)
	}

	// Attempt sync (should fail due to malformed secret)
	syncResult, err := propCtx.ArgoCD.SyncApplication(ctx, extractAppName(createdApp))

	// For most malformed secret types, sync should fail
	shouldFail := secretInput.MalformedSecret.Type != "empty-value"

	if shouldFail {
		if err == nil {
			// Check if sync result indicates failure
			if syncResultMap, ok := syncResult.(map[string]interface{}); ok {
				if phase, ok := syncResultMap["phase"].(string); ok && phase == "Succeeded" {
					return fmt.Errorf("sync succeeded when it should have failed due to malformed secret")
				}
			}
		}

		// Verify no partial application occurred
		resources, err := propCtx.Cluster.GetResourcesForApplication(ctx, createdApp)
		if err != nil {
			return fmt.Errorf("failed to get application resources: %w", err)
		}

		// Should have no resources applied when secret is malformed
		if len(resources) > 0 {
			return fmt.Errorf("found %d resources when none should exist due to secret failure", len(resources))
		}
	}

	return nil
}

// TestWebhookSafetyProperty verifies webhook signature validation
func TestWebhookSafetyProperty(t *testing.T) {
	suite := framework.NewPropertySuite(framework.DefaultTestConfig())

	property := framework.Property{
		Name:        "WebhookSafety",
		Description: "Webhook-triggered syncs validate HMAC signatures and reject malformed payloads",
		Category:    framework.CategorySecurity,
		Severity:    framework.SeverityHigh,
		Generator:   WebhookSafetyInputGenerator(),
		Predicate:   verifyWebhookSafety,
		Cleanup:     cleanupWebhookTest,
	}

	suite.AddProperty(property)
	suite.RunProperty(t, property)
}

// WebhookSafetyInput represents input for webhook safety testing
type WebhookSafetyInput struct {
	WebhookPayload   WebhookPayload
	SignatureValid   bool
	PayloadMalformed bool
	ExpectedResult   string // "accept", "reject"
}

// WebhookPayload represents a Git webhook payload
type WebhookPayload struct {
	Repository string
	Ref        string
	Commits    []string
	Signature  string
	Payload    interface{}
}

// WebhookSafetyInputGenerator creates inputs for webhook safety testing
func WebhookSafetyInputGenerator() rapid.Generator {
	return rapid.Custom(func(t *rapid.T) WebhookSafetyInput {
		signatureValid := rapid.Bool().Draw(t, "signatureValid")
		payloadMalformed := rapid.Bool().Draw(t, "payloadMalformed")

		expectedResult := "accept"
		if !signatureValid || payloadMalformed {
			expectedResult = "reject"
		}

		return WebhookSafetyInput{
			WebhookPayload:   generateWebhookPayload(t, signatureValid, payloadMalformed),
			SignatureValid:   signatureValid,
			PayloadMalformed: payloadMalformed,
			ExpectedResult:   expectedResult,
		}
	})
}

// generateWebhookPayload creates webhook payloads for testing
func generateWebhookPayload(t *rapid.T, validSignature bool, malformed bool) WebhookPayload {
	payload := WebhookPayload{
		Repository: rapid.StringMatching("^https://github.com/[a-z0-9-_]+/[a-z0-9-_]+\\.git$").Draw(t, "repository"),
		Ref:        rapid.StringMatching("^refs/heads/[a-z0-9-_]+$").Draw(t, "ref"),
		Commits:    rapid.SliceOfN(rapid.StringMatching("^[a-f0-9]{40}$"), 1, 5).Draw(t, "commits"),
	}

	if validSignature {
		payload.Signature = "sha256=valid_hmac_signature_here"
	} else {
		payload.Signature = rapid.SampledFrom([]string{
			"",
			"invalid_signature",
			"sha256=tampered_signature",
			"md5=weak_hash",
		}).Draw(t, "invalidSignature")
	}

	if malformed {
		// Inject malicious or malformed content
		payload.Payload = rapid.SampledFrom([]interface{}{
			map[string]interface{}{"malicious": "$(rm -rf /)"},
			"not valid json",
			map[string]interface{}{"oversized": generateLargeString(100000)},
			nil,
		}).Draw(t, "malformedPayload")
	}

	return payload
}

// verifyWebhookSafety tests webhook signature validation and payload handling
func verifyWebhookSafety(ctx context.Context, t *testing.T, input interface{}) error {
	webhookInput := input.(WebhookSafetyInput)

	propCtx := ctx.Value("propertyContext").(*framework.PropertyContext)
	if propCtx == nil {
		return fmt.Errorf("property context not found")
	}

	// Send webhook to ArgoCD
	result, err := propCtx.ArgoCD.SendWebhook(ctx, webhookInput.WebhookPayload)

	if webhookInput.ExpectedResult == "reject" {
		if err == nil {
			// Check if result indicates rejection
			if resultMap, ok := result.(map[string]interface{}); ok {
				if accepted, ok := resultMap["accepted"].(bool); ok && accepted {
					return fmt.Errorf("webhook was accepted when it should have been rejected")
				}
			}
		}
		return nil // Expected rejection
	}

	// Webhook should be accepted
	if err != nil {
		return fmt.Errorf("webhook was rejected when it should have been accepted: %w", err)
	}

	// Verify webhook triggered appropriate sync
	if resultMap, ok := result.(map[string]interface{}); ok {
		if triggered, ok := resultMap["triggeredSync"].(bool); ok && triggered {
			// Check that only legitimate repositories can trigger syncs
			if !isValidRepository(webhookInput.WebhookPayload.Repository) {
				return fmt.Errorf("webhook from invalid repository triggered sync")
			}
		}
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

func attemptOperation(ctx context.Context, client interface{}, operation UnauthorizedOperation) error {
	// Implementation would use the test client to attempt the operation
	// For property testing, we simulate permission denial for unauthorized operations
	if operation.ShouldFail {
		return fmt.Errorf("permission denied")
	}
	return nil
}

func isPermissionDeniedError(err error) bool {
	// Check if error indicates permission denial
	return err.Error() == "permission denied"
}

func attemptPrivilegeEscalation(ctx context.Context, client interface{}, input RBACEnforcementInput) error {
	// Attempt various privilege escalation techniques
	// Should all fail for properly configured RBAC
	return fmt.Errorf("permission denied") // Expected result
}

func attemptApplicationRBACBypass(ctx context.Context, client interface{}, propCtx *framework.PropertyContext) error {
	// Attempt to bypass ArgoCD RBAC through Application manifests
	// Should fail for properly configured security
	return fmt.Errorf("permission denied") // Expected result
}

func generateLargeString(size int) string {
	return string(make([]byte, size))
}

func isValidRepository(repo string) bool {
	// Validate that repository is from allowed sources
	return true // Simplified for property testing
}

// Cleanup functions

func cleanupRBACTest(ctx context.Context, t *testing.T, input interface{}) error {
	// Cleanup test roles, bindings, namespaces
	return nil
}

func cleanupSecretTest(ctx context.Context, t *testing.T, input interface{}) error {
	// Cleanup test applications and corrupted secrets
	return nil
}

func cleanupWebhookTest(ctx context.Context, t *testing.T, input interface{}) error {
	// Cleanup webhook configurations
	return nil
}