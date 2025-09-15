package framework

import (
	"fmt"
	"math/rand"
	"strings"
	"time"

	"pgregory.net/rapid"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
)

// Mock ArgoCD types for independent testing
type ApplicationSpec struct {
	Project     string            `json:"project"`
	Source      ApplicationSource `json:"source"`
	Destination ApplicationDestination `json:"destination"`
	SyncPolicy  *SyncPolicy       `json:"syncPolicy,omitempty"`
}

type ApplicationSource struct {
	RepoURL        string `json:"repoURL"`
	Path           string `json:"path"`
	TargetRevision string `json:"targetRevision"`
}

type ApplicationDestination struct {
	Server    string `json:"server"`
	Namespace string `json:"namespace"`
}

type SyncPolicy struct {
	Automated   *SyncPolicyAutomated `json:"automated,omitempty"`
	SyncOptions []string             `json:"syncOptions,omitempty"`
	Retry       *RetryPolicy         `json:"retry,omitempty"`
}

type SyncPolicyAutomated struct {
	Prune      bool `json:"prune"`
	SelfHeal   bool `json:"selfHeal"`
	AllowEmpty bool `json:"allowEmpty"`
}

type RetryPolicy struct {
	Limit   int64    `json:"limit"`
	Backoff *Backoff `json:"backoff,omitempty"`
}

type Backoff struct {
	Duration    string `json:"duration"`
	Factor      int64  `json:"factor"`
	MaxDuration string `json:"maxDuration"`
}

// Generators for property-based testing inputs

// ApplicationSpecGenerator creates randomized ArgoCD Application specs
func ApplicationSpecGenerator() rapid.Generator {
	return rapid.Custom(func(t *rapid.T) ApplicationSpec {
		return ApplicationSpec{
			Project: rapid.StringMatching("^[a-z0-9-]{1,20}$").Draw(t, "project"),
			Source: ApplicationSource{
				RepoURL:        GitRepoURLGenerator().Draw(t, "repoURL"),
				Path:           rapid.StringMatching("^[a-zA-Z0-9/_-]{1,50}$").Draw(t, "path"),
				TargetRevision: GitRevisionGenerator().Draw(t, "targetRevision"),
			},
			Destination: ApplicationDestination{
				Server:    "https://kubernetes.default.svc",
				Namespace: KubernetesNamespaceGenerator().Draw(t, "namespace"),
			},
			SyncPolicy: SyncPolicyGenerator().Draw(t, "syncPolicy"),
		}
	})
}

// GitRepoURLGenerator creates valid and invalid Git repository URLs
func GitRepoURLGenerator() rapid.Generator {
	validRepos := rapid.SampledFrom([]string{
		"https://github.com/argoproj/argocd-example-apps.git",
		"https://github.com/kubernetes/examples.git",
		"https://gitlab.com/example/repo.git",
	})

	invalidRepos := rapid.SampledFrom([]string{
		"https://invalid-domain-12345.com/repo.git",
		"git@nonexistent-host:user/repo.git",
		"https://github.com/deleted-user/deleted-repo.git",
		"", // empty repo
		"not-a-url",
		"ftp://unsupported-protocol.com/repo.git",
	})

	return rapid.OneOf(validRepos, invalidRepos)
}

// GitRevisionGenerator creates various Git revision formats
func GitRevisionGenerator() rapid.Generator {
	// Valid revisions
	validRevisions := rapid.OneOf(
		rapid.Just("HEAD"),
		rapid.Just("main"),
		rapid.Just("master"),
		rapid.StringMatching("^v[0-9]+\\.[0-9]+\\.[0-9]+$"), // semantic versions
		rapid.StringMatching("^[a-f0-9]{40}$"),             // full SHA
		rapid.StringMatching("^[a-f0-9]{7}$"),              // short SHA
	)

	// Invalid revisions
	invalidRevisions := rapid.SampledFrom([]string{
		"nonexistent-branch",
		"0000000000000000000000000000000000000000", // invalid SHA
		"../../../etc/passwd",                      // path traversal
		"$(rm -rf /)",                              // command injection
		"",                                         // empty revision
		strings.Repeat("a", 1000),                  // overly long
	})

	return rapid.OneOf(validRevisions, invalidRevisions)
}

// SyncPolicyGenerator creates various sync policy configurations
func SyncPolicyGenerator() rapid.Generator {
	return rapid.Custom(func(t *rapid.T) *SyncPolicy {
		if rapid.Bool().Draw(t, "hasSyncPolicy") {
			return &SyncPolicy{
				Automated:   AutomatedSyncPolicyGenerator().Draw(t, "automated"),
				SyncOptions: rapid.SliceOf(SyncOptionGenerator()).Draw(t, "syncOptions"),
				Retry:       RetryPolicyGenerator().Draw(t, "retry"),
			}
		}
		return nil
	})
}

// AutomatedSyncPolicyGenerator creates automated sync configurations
func AutomatedSyncPolicyGenerator() rapid.Generator {
	return rapid.Custom(func(t *rapid.T) *SyncPolicyAutomated {
		if rapid.Bool().Draw(t, "hasAutomated") {
			return &SyncPolicyAutomated{
				Prune:      rapid.Bool().Draw(t, "prune"),
				SelfHeal:   rapid.Bool().Draw(t, "selfHeal"),
				AllowEmpty: rapid.Bool().Draw(t, "allowEmpty"),
			}
		}
		return nil
	})
}

// SyncOptionGenerator creates various sync options
func SyncOptionGenerator() rapid.Generator {
	return rapid.SampledFrom([]string{
		"CreateNamespace=true",
		"PruneLast=true",
		"Validate=false",
		"SkipDryRunOnMissingResource=true",
		"PrunePropagationPolicy=foreground",
		"Replace=true",
		"ServerSideApply=true",
		// Invalid/malicious options
		"$(cat /etc/passwd)",
		"../../../secret-file",
		strings.Repeat("X", 10000),
	})
}

// RetryPolicyGenerator creates retry configurations
func RetryPolicyGenerator() rapid.Generator {
	return rapid.Custom(func(t *rapid.T) *RetryPolicy {
		if rapid.Bool().Draw(t, "hasRetry") {
			return &RetryPolicy{
				Limit: rapid.Int64Range(0, 10).Draw(t, "limit"),
				Backoff: &Backoff{
					Duration:    rapid.StringMatching("^[0-9]+[smh]$").Draw(t, "duration"),
					Factor:      rapid.Int64Range(1, 5).Draw(t, "factor"),
					MaxDuration: rapid.StringMatching("^[0-9]+[smh]$").Draw(t, "maxDuration"),
				},
			}
		}
		return nil
	})
}

// KubernetesNamespaceGenerator creates valid and invalid namespace names
func KubernetesNamespaceGenerator() rapid.Generator {
	validNamespaces := rapid.StringMatching("^[a-z0-9-]{1,63}$")

	invalidNamespaces := rapid.SampledFrom([]string{
		"", // empty
		"UPPERCASE",
		"namespace_with_underscores",
		"namespace.with.dots",
		strings.Repeat("a", 64), // too long
		"-start-with-dash",
		"end-with-dash-",
		"../../../kube-system", // path traversal
		"kube-system",          // system namespace
		"kube-public",
		"kube-node-lease",
	})

	return rapid.OneOf(validNamespaces, invalidNamespaces)
}

// KubernetesManifestGenerator creates randomized Kubernetes manifests
func KubernetesManifestGenerator() rapid.Generator {
	return rapid.OneOf(
		DeploymentManifestGenerator(),
		ServiceManifestGenerator(),
		ConfigMapManifestGenerator(),
		SecretManifestGenerator(),
		RBACManifestGenerator(),
	)
}

// DeploymentManifestGenerator creates Deployment manifests
func DeploymentManifestGenerator() rapid.Generator {
	return rapid.Custom(func(t *rapid.T) *appsv1.Deployment {
		name := rapid.StringMatching("^[a-z0-9-]{1,20}$").Draw(t, "name")
		namespace := KubernetesNamespaceGenerator().Draw(t, "namespace")
		replicas := rapid.Int32Range(0, 100).Draw(t, "replicas")

		return &appsv1.Deployment{
			TypeMeta: metav1.TypeMeta{
				APIVersion: "apps/v1",
				Kind:       "Deployment",
			},
			ObjectMeta: metav1.ObjectMeta{
				Name:      name,
				Namespace: namespace,
				Labels:    LabelsGenerator().Draw(t, "labels"),
			},
			Spec: appsv1.DeploymentSpec{
				Replicas: &replicas,
				Selector: &metav1.LabelSelector{
					MatchLabels: map[string]string{"app": name},
				},
				Template: corev1.PodTemplateSpec{
					ObjectMeta: metav1.ObjectMeta{
						Labels: map[string]string{"app": name},
					},
					Spec: PodSpecGenerator().Draw(t, "podSpec"),
				},
			},
		}
	})
}

// PodSpecGenerator creates Pod specifications
func PodSpecGenerator() rapid.Generator {
	return rapid.Custom(func(t *rapid.T) corev1.PodSpec {
		return corev1.PodSpec{
			Containers: rapid.SliceOfN(ContainerGenerator(), 1, 5).Draw(t, "containers"),
			RestartPolicy: rapid.SampledFrom([]corev1.RestartPolicy{
				corev1.RestartPolicyAlways,
				corev1.RestartPolicyOnFailure,
				corev1.RestartPolicyNever,
			}).Draw(t, "restartPolicy"),
		}
	})
}

// ContainerGenerator creates container specifications
func ContainerGenerator() rapid.Generator {
	return rapid.Custom(func(t *rapid.T) corev1.Container {
		name := rapid.StringMatching("^[a-z0-9-]{1,20}$").Draw(t, "name")

		return corev1.Container{
			Name:      name,
			Image:     ContainerImageGenerator().Draw(t, "image"),
			Ports:     rapid.SliceOfN(ContainerPortGenerator(), 0, 3).Draw(t, "ports"),
			Resources: ResourceRequirementsGenerator().Draw(t, "resources"),
		}
	})
}

// ContainerImageGenerator creates container image references
func ContainerImageGenerator() rapid.Generator {
	// Valid images
	validImages := rapid.SampledFrom([]string{
		"nginx:1.21",
		"redis:6.2",
		"postgres:13",
		"busybox:latest",
		"alpine:3.14",
		"gcr.io/google-containers/pause:3.5",
		"quay.io/argoproj/argocd:v2.8.0",
	})

	// Potentially problematic images
	problematicImages := rapid.SampledFrom([]string{
		"nginx", // missing tag (defaults to :latest)
		"nginx:latest", // mutable tag
		"unknown-registry.com/image:tag", // unreachable registry
		"malicious-user/backdoor:latest", // potentially malicious
		"", // empty image
		"image:$(cat /etc/passwd)", // command injection attempt
		strings.Repeat("a", 1000), // overly long
	})

	return rapid.OneOf(validImages, problematicImages)
}

// ContainerPortGenerator creates container port configurations
func ContainerPortGenerator() rapid.Generator {
	return rapid.Custom(func(t *rapid.T) corev1.ContainerPort {
		return corev1.ContainerPort{
			Name:          rapid.StringMatching("^[a-z0-9-]{1,15}$").Draw(t, "name"),
			ContainerPort: rapid.Int32Range(1, 65535).Draw(t, "port"),
			Protocol: rapid.SampledFrom([]corev1.Protocol{
				corev1.ProtocolTCP,
				corev1.ProtocolUDP,
				corev1.ProtocolSCTP,
			}).Draw(t, "protocol"),
		}
	})
}

// ResourceRequirementsGenerator creates resource requirements
func ResourceRequirementsGenerator() rapid.Generator {
	return rapid.Custom(func(t *rapid.T) corev1.ResourceRequirements {
		return corev1.ResourceRequirements{
			Requests: ResourceListGenerator().Draw(t, "requests"),
			Limits:   ResourceListGenerator().Draw(t, "limits"),
		}
	})
}

// ResourceListGenerator creates resource lists
func ResourceListGenerator() rapid.Generator {
	return rapid.Custom(func(t *rapid.T) corev1.ResourceList {
		if rapid.Bool().Draw(t, "hasResources") {
			return corev1.ResourceList{
				corev1.ResourceCPU:    rapid.StringMatching("^[0-9]+m$").Draw(t, "cpu"),
				corev1.ResourceMemory: rapid.StringMatching("^[0-9]+Mi$").Draw(t, "memory"),
			}
		}
		return nil
	})
}

// ServiceManifestGenerator creates Service manifests
func ServiceManifestGenerator() rapid.Generator {
	return rapid.Custom(func(t *rapid.T) *corev1.Service {
		name := rapid.StringMatching("^[a-z0-9-]{1,20}$").Draw(t, "name")
		namespace := KubernetesNamespaceGenerator().Draw(t, "namespace")

		return &corev1.Service{
			TypeMeta: metav1.TypeMeta{
				APIVersion: "v1",
				Kind:       "Service",
			},
			ObjectMeta: metav1.ObjectMeta{
				Name:      name,
				Namespace: namespace,
				Labels:    LabelsGenerator().Draw(t, "labels"),
			},
			Spec: corev1.ServiceSpec{
				Selector: map[string]string{"app": name},
				Ports:    rapid.SliceOfN(ServicePortGenerator(), 1, 3).Draw(t, "ports"),
				Type: rapid.SampledFrom([]corev1.ServiceType{
					corev1.ServiceTypeClusterIP,
					corev1.ServiceTypeNodePort,
					corev1.ServiceTypeLoadBalancer,
				}).Draw(t, "type"),
			},
		}
	})
}

// ServicePortGenerator creates service port configurations
func ServicePortGenerator() rapid.Generator {
	return rapid.Custom(func(t *rapid.T) corev1.ServicePort {
		return corev1.ServicePort{
			Name:       rapid.StringMatching("^[a-z0-9-]{1,15}$").Draw(t, "name"),
			Port:       rapid.Int32Range(1, 65535).Draw(t, "port"),
			TargetPort: intstr.FromInt(int(rapid.Int32Range(1, 65535).Draw(t, "targetPort"))),
			Protocol: rapid.SampledFrom([]corev1.Protocol{
				corev1.ProtocolTCP,
				corev1.ProtocolUDP,
			}).Draw(t, "protocol"),
		}
	})
}

// ConfigMapManifestGenerator creates ConfigMap manifests
func ConfigMapManifestGenerator() rapid.Generator {
	return rapid.Custom(func(t *rapid.T) *corev1.ConfigMap {
		name := rapid.StringMatching("^[a-z0-9-]{1,20}$").Draw(t, "name")
		namespace := KubernetesNamespaceGenerator().Draw(t, "namespace")

		return &corev1.ConfigMap{
			TypeMeta: metav1.TypeMeta{
				APIVersion: "v1",
				Kind:       "ConfigMap",
			},
			ObjectMeta: metav1.ObjectMeta{
				Name:      name,
				Namespace: namespace,
				Labels:    LabelsGenerator().Draw(t, "labels"),
			},
			Data: ConfigMapDataGenerator().Draw(t, "data"),
		}
	})
}

// ConfigMapDataGenerator creates ConfigMap data
func ConfigMapDataGenerator() rapid.Generator {
	return rapid.Custom(func(t *rapid.T) map[string]string {
		data := make(map[string]string)
		numKeys := rapid.IntRange(0, 10).Draw(t, "numKeys")

		for i := 0; i < numKeys; i++ {
			key := rapid.StringMatching("^[a-zA-Z0-9._-]{1,20}$").Draw(t, fmt.Sprintf("key_%d", i))
			value := ConfigMapValueGenerator().Draw(t, fmt.Sprintf("value_%d", i))
			data[key] = value
		}

		return data
	})
}

// ConfigMapValueGenerator creates ConfigMap values
func ConfigMapValueGenerator() rapid.Generator {
	return rapid.OneOf(
		rapid.String(), // normal strings
		rapid.SampledFrom([]string{
			"", // empty value
			strings.Repeat("x", 10000), // large value
			"password=secret123", // potential secret
			"../../../etc/passwd", // path traversal
			"$(rm -rf /)", // command injection
		}),
	)
}

// SecretManifestGenerator creates Secret manifests
func SecretManifestGenerator() rapid.Generator {
	return rapid.Custom(func(t *rapid.T) *corev1.Secret {
		name := rapid.StringMatching("^[a-z0-9-]{1,20}$").Draw(t, "name")
		namespace := KubernetesNamespaceGenerator().Draw(t, "namespace")

		return &corev1.Secret{
			TypeMeta: metav1.TypeMeta{
				APIVersion: "v1",
				Kind:       "Secret",
			},
			ObjectMeta: metav1.ObjectMeta{
				Name:      name,
				Namespace: namespace,
				Labels:    LabelsGenerator().Draw(t, "labels"),
			},
			Type: rapid.SampledFrom([]corev1.SecretType{
				corev1.SecretTypeOpaque,
				corev1.SecretTypeDockerConfigJson,
				corev1.SecretTypeTLS,
			}).Draw(t, "type"),
			Data: SecretDataGenerator().Draw(t, "data"),
		}
	})
}

// SecretDataGenerator creates Secret data
func SecretDataGenerator() rapid.Generator {
	return rapid.Custom(func(t *rapid.T) map[string][]byte {
		data := make(map[string][]byte)
		numKeys := rapid.IntRange(0, 5).Draw(t, "numKeys")

		for i := 0; i < numKeys; i++ {
			key := rapid.StringMatching("^[a-zA-Z0-9._-]{1,20}$").Draw(t, fmt.Sprintf("key_%d", i))
			value := SecretValueGenerator().Draw(t, fmt.Sprintf("value_%d", i))
			data[key] = value
		}

		return data
	})
}

// SecretValueGenerator creates Secret values
func SecretValueGenerator() rapid.Generator {
	return rapid.Custom(func(t *rapid.T) []byte {
		valueType := rapid.IntRange(0, 4).Draw(t, "valueType")

		switch valueType {
		case 0: // normal base64 encoded data
			return []byte(rapid.String().Draw(t, "value"))
		case 1: // empty value
			return []byte("")
		case 2: // invalid base64
			return []byte("not-base64-data!!!!")
		case 3: // overly large secret
			return []byte(strings.Repeat("x", 100000))
		default: // binary data
			length := rapid.IntRange(1, 1000).Draw(t, "length")
			data := make([]byte, length)
			for i := range data {
				data[i] = byte(rand.Intn(256))
			}
			return data
		}
	})
}

// RBACManifestGenerator creates RBAC manifests
func RBACManifestGenerator() rapid.Generator {
	return rapid.OneOf(
		RoleManifestGenerator(),
		RoleBindingManifestGenerator(),
		ClusterRoleManifestGenerator(),
		ClusterRoleBindingManifestGenerator(),
	)
}

// RoleManifestGenerator creates Role manifests
func RoleManifestGenerator() rapid.Generator {
	return rapid.Custom(func(t *rapid.T) *rbacv1.Role {
		name := rapid.StringMatching("^[a-z0-9-]{1,20}$").Draw(t, "name")
		namespace := KubernetesNamespaceGenerator().Draw(t, "namespace")

		return &rbacv1.Role{
			TypeMeta: metav1.TypeMeta{
				APIVersion: "rbac.authorization.k8s.io/v1",
				Kind:       "Role",
			},
			ObjectMeta: metav1.ObjectMeta{
				Name:      name,
				Namespace: namespace,
				Labels:    LabelsGenerator().Draw(t, "labels"),
			},
			Rules: rapid.SliceOfN(PolicyRuleGenerator(), 1, 5).Draw(t, "rules"),
		}
	})
}

// PolicyRuleGenerator creates RBAC policy rules
func PolicyRuleGenerator() rapid.Generator {
	return rapid.Custom(func(t *rapid.T) rbacv1.PolicyRule {
		return rbacv1.PolicyRule{
			APIGroups: rapid.SliceOf(APIGroupGenerator()).Draw(t, "apiGroups"),
			Resources: rapid.SliceOf(ResourceNameGenerator()).Draw(t, "resources"),
			Verbs:     rapid.SliceOf(VerbGenerator()).Draw(t, "verbs"),
		}
	})
}

// APIGroupGenerator creates API group names
func APIGroupGenerator() rapid.Generator {
	return rapid.SampledFrom([]string{
		"",
		"apps",
		"extensions",
		"networking.k8s.io",
		"rbac.authorization.k8s.io",
		"argoproj.io",
		"*", // dangerous wildcard
		"../../../etc", // path traversal attempt
	})
}

// ResourceNameGenerator creates Kubernetes resource names
func ResourceNameGenerator() rapid.Generator {
	return rapid.SampledFrom([]string{
		"pods",
		"services",
		"deployments",
		"secrets",
		"configmaps",
		"applications",
		"*", // dangerous wildcard
		"cluster-admin", // privileged resource
	})
}

// VerbGenerator creates RBAC verbs
func VerbGenerator() rapid.Generator {
	return rapid.SampledFrom([]string{
		"get",
		"list",
		"watch",
		"create",
		"update",
		"patch",
		"delete",
		"deletecollection",
		"*", // dangerous wildcard
		"escalate", // privilege escalation
		"impersonate",
	})
}

// RoleBindingManifestGenerator creates RoleBinding manifests
func RoleBindingManifestGenerator() rapid.Generator {
	return rapid.Custom(func(t *rapid.T) *rbacv1.RoleBinding {
		name := rapid.StringMatching("^[a-z0-9-]{1,20}$").Draw(t, "name")
		namespace := KubernetesNamespaceGenerator().Draw(t, "namespace")

		return &rbacv1.RoleBinding{
			TypeMeta: metav1.TypeMeta{
				APIVersion: "rbac.authorization.k8s.io/v1",
				Kind:       "RoleBinding",
			},
			ObjectMeta: metav1.ObjectMeta{
				Name:      name,
				Namespace: namespace,
				Labels:    LabelsGenerator().Draw(t, "labels"),
			},
			Subjects: rapid.SliceOfN(SubjectGenerator(), 1, 3).Draw(t, "subjects"),
			RoleRef:  RoleRefGenerator().Draw(t, "roleRef"),
		}
	})
}

// SubjectGenerator creates RBAC subjects
func SubjectGenerator() rapid.Generator {
	return rapid.Custom(func(t *rapid.T) rbacv1.Subject {
		subjectType := rapid.SampledFrom([]string{
			"User",
			"Group",
			"ServiceAccount",
		}).Draw(t, "kind")

		name := rapid.StringMatching("^[a-z0-9-]{1,20}$").Draw(t, "name")

		subject := rbacv1.Subject{
			Kind: subjectType,
			Name: name,
		}

		if subjectType == "ServiceAccount" {
			subject.Namespace = KubernetesNamespaceGenerator().Draw(t, "namespace")
		}

		return subject
	})
}

// RoleRefGenerator creates RBAC role references
func RoleRefGenerator() rapid.Generator {
	return rapid.Custom(func(t *rapid.T) rbacv1.RoleRef {
		return rbacv1.RoleRef{
			APIGroup: "rbac.authorization.k8s.io",
			Kind: rapid.SampledFrom([]string{
				"Role",
				"ClusterRole",
			}).Draw(t, "kind"),
			Name: rapid.StringMatching("^[a-z0-9-]{1,20}$").Draw(t, "name"),
		}
	})
}

// ClusterRoleManifestGenerator creates ClusterRole manifests
func ClusterRoleManifestGenerator() rapid.Generator {
	return rapid.Custom(func(t *rapid.T) *rbacv1.ClusterRole {
		name := rapid.StringMatching("^[a-z0-9-]{1,20}$").Draw(t, "name")

		return &rbacv1.ClusterRole{
			TypeMeta: metav1.TypeMeta{
				APIVersion: "rbac.authorization.k8s.io/v1",
				Kind:       "ClusterRole",
			},
			ObjectMeta: metav1.ObjectMeta{
				Name:   name,
				Labels: LabelsGenerator().Draw(t, "labels"),
			},
			Rules: rapid.SliceOfN(PolicyRuleGenerator(), 1, 10).Draw(t, "rules"),
		}
	})
}

// ClusterRoleBindingManifestGenerator creates ClusterRoleBinding manifests
func ClusterRoleBindingManifestGenerator() rapid.Generator {
	return rapid.Custom(func(t *rapid.T) *rbacv1.ClusterRoleBinding {
		name := rapid.StringMatching("^[a-z0-9-]{1,20}$").Draw(t, "name")

		return &rbacv1.ClusterRoleBinding{
			TypeMeta: metav1.TypeMeta{
				APIVersion: "rbac.authorization.k8s.io/v1",
				Kind:       "ClusterRoleBinding",
			},
			ObjectMeta: metav1.ObjectMeta{
				Name:   name,
				Labels: LabelsGenerator().Draw(t, "labels"),
			},
			Subjects: rapid.SliceOfN(SubjectGenerator(), 1, 3).Draw(t, "subjects"),
			RoleRef:  RoleRefGenerator().Draw(t, "roleRef"),
		}
	})
}

// LabelsGenerator creates Kubernetes labels
func LabelsGenerator() rapid.Generator {
	return rapid.Custom(func(t *rapid.T) map[string]string {
		labels := make(map[string]string)
		numLabels := rapid.IntRange(0, 5).Draw(t, "numLabels")

		for i := 0; i < numLabels; i++ {
			key := rapid.StringMatching("^[a-zA-Z0-9._/-]{1,20}$").Draw(t, fmt.Sprintf("key_%d", i))
			value := rapid.StringMatching("^[a-zA-Z0-9._-]{1,20}$").Draw(t, fmt.Sprintf("value_%d", i))
			labels[key] = value
		}

		return labels
	})
}

// ChaosEventGenerator creates chaos engineering events
func ChaosEventGenerator() rapid.Generator {
	return rapid.Custom(func(t *rapid.T) ChaosEvent {
		eventType := rapid.SampledFrom([]ChaosEventType{
			ChaosPodKill,
			ChaosNetworkPartition,
			ChaosAPIThrottling,
			ChaosControllerRestart,
			ChaosGitRepoUnavailable,
			ChaosDiskFull,
			ChaosMemoryPressure,
		}).Draw(t, "type")

		return ChaosEvent{
			Type:     eventType,
			Duration: time.Duration(rapid.Int64Range(1, 300).Draw(t, "duration")) * time.Second,
			Target:   rapid.StringMatching("^[a-z0-9-]{1,20}$").Draw(t, "target"),
		}
	})
}

// ChaosEvent represents a chaos engineering event
type ChaosEvent struct {
	Type     ChaosEventType
	Duration time.Duration
	Target   string
}

// ChaosEventType defines types of chaos events
type ChaosEventType string

const (
	ChaosPodKill            ChaosEventType = "pod-kill"
	ChaosNetworkPartition   ChaosEventType = "network-partition"
	ChaosAPIThrottling      ChaosEventType = "api-throttling"
	ChaosControllerRestart  ChaosEventType = "controller-restart"
	ChaosGitRepoUnavailable ChaosEventType = "git-repo-unavailable"
	ChaosDiskFull           ChaosEventType = "disk-full"
	ChaosMemoryPressure     ChaosEventType = "memory-pressure"
)