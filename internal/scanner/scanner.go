package scanner

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"kubeprobes/pkg/kubernetes"
	corev1 "k8s.io/api/core/v1"
)

// LearnMoreURL points to the official probe documentation.
const LearnMoreURL = "https://kubernetes.io/docs/tasks/configure-pod-container/configure-liveness-readiness-startup-probes/"

var validProbeTypes = map[string]bool{
	"liveness":  true,
	"readiness": true,
	"startup":   true,
	"":          true, // empty string means all types
}

// KubernetesClient is the slice of the Kubernetes API the scanner needs.
type KubernetesClient interface {
	GetPods(ctx context.Context, namespace string) (*corev1.PodList, error)
}

// ProbeIssuesFoundError indicates that probe issues were found during scanning.
// main uses it to exit with code 1 without printing an extra error line.
type ProbeIssuesFoundError struct {
	Message string
}

func (e *ProbeIssuesFoundError) Error() string {
	return e.Message
}

// Finding is a single probe problem found in a container.
type Finding struct {
	Namespace      string `json:"namespace"`
	Pod            string `json:"pod"`
	Container      string `json:"container"`
	Probe          string `json:"probe"`
	Status         string `json:"status"` // "missing" or "invalid"
	Message        string `json:"message"`
	Recommendation string `json:"recommendation,omitempty"`
}

// Report is the machine readable result of a scan.
type Report struct {
	Namespace         string    `json:"namespace"`
	ScannedContainers int       `json:"scannedContainers"`
	SkippedPods       int       `json:"skippedPods"`
	Findings          []Finding `json:"findings"`
}

// probeSpec describes one probe kind and the advice shown with --recommendation.
type probeSpec struct {
	name    string
	get     func(corev1.Container) *corev1.Probe
	tip     string
	example string
}

var probeSpecs = []probeSpec{
	{
		name: "liveness",
		get:  func(c corev1.Container) *corev1.Probe { return c.LivenessProbe },
		tip:  "Add a liveness probe so Kubernetes restarts the container when it becomes unresponsive.",
		example: "Example: HTTP check on /healthz, or exec a command such as 'pgrep myapp'.",
	},
	{
		name: "readiness",
		get:  func(c corev1.Container) *corev1.Probe { return c.ReadinessProbe },
		tip:  "Add a readiness probe so traffic only reaches containers that can serve requests.",
		example: "Example: HTTP check on /ready, or a TCP check on the application port.",
	},
	{
		name: "startup",
		get:  func(c corev1.Container) *corev1.Probe { return c.StartupProbe },
		tip:  "Add a startup probe for slow starts so liveness does not kill the container too early.",
		example: "Example: HTTP check with a failureThreshold high enough to cover the boot time.",
	},
}

// ProbeScanner handles the scanning logic.
type ProbeScanner struct {
	kubeClient            KubernetesClient
	namespace             string
	probeType             string
	recommendation        bool
	writer                io.Writer
	allNamespaces         bool
	includeInitContainers bool
	ignoreJobs            bool
	output                string
}

// NewProbeScanner creates a new probe scanner instance.
func NewProbeScanner(kubeconfig, kubeContext, namespace, probeType string, recommendation bool) (*ProbeScanner, error) {
	if namespace == "" {
		namespace = "default"
	}

	probeType = strings.ToLower(strings.TrimSpace(probeType))
	if !validProbeTypes[probeType] {
		return nil, fmt.Errorf("invalid probe type '%s'\n\nValid probe types are:\n  - liveness: Checks if the container is running\n  - readiness: Checks if the container is ready to accept traffic\n  - startup: Checks if the container has started successfully\n\nExample: kubeprobes scan --probe-type liveness", probeType)
	}

	kubeClient, err := kubernetes.NewClient(kubeconfig, kubeContext)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to Kubernetes cluster: %w\n\nTroubleshooting tips:\n  - Ensure kubectl is configured and working: kubectl cluster-info\n  - Check kubeconfig file exists and is readable\n  - Verify the specified context exists: kubectl config get-contexts\n  - Try without specifying kubeconfig to use default: kubeprobes scan", err)
	}

	return NewProbeScannerWithClient(kubeClient, namespace, probeType, recommendation), nil
}

// NewProbeScannerWithClient creates a new probe scanner with a given client (useful for testing).
func NewProbeScannerWithClient(kubeClient KubernetesClient, namespace, probeType string, recommendation bool) *ProbeScanner {
	if namespace == "" {
		namespace = "default"
	}

	return &ProbeScanner{
		kubeClient:     kubeClient,
		namespace:      namespace,
		probeType:      strings.ToLower(strings.TrimSpace(probeType)),
		recommendation: recommendation,
		writer:         os.Stdout,
		ignoreJobs:     true,
		output:         "text",
	}
}

// SetWriter changes where the report is written (defaults to os.Stdout).
func (ps *ProbeScanner) SetWriter(w io.Writer) {
	if w != nil {
		ps.writer = w
	}
}

// SetAllNamespaces scans every namespace instead of a single one.
func (ps *ProbeScanner) SetAllNamespaces(all bool) {
	ps.allNamespaces = all
}

// SetIncludeInitContainers also checks init containers.
func (ps *ProbeScanner) SetIncludeInitContainers(include bool) {
	ps.includeInitContainers = include
}

// SetIgnoreJobs controls whether pods owned by Jobs/CronJobs are skipped.
func (ps *ProbeScanner) SetIgnoreJobs(ignore bool) {
	ps.ignoreJobs = ignore
}

// SetOutput selects "text" (default) or "json".
func (ps *ProbeScanner) SetOutput(format string) {
	ps.output = strings.ToLower(strings.TrimSpace(format))
}

func (ps *ProbeScanner) out() io.Writer {
	if ps.writer == nil {
		return os.Stdout
	}
	return ps.writer
}

func (ps *ProbeScanner) displayNamespace() string {
	if ps.allNamespaces {
		return "all namespaces"
	}
	return ps.namespace
}

// Scan performs the probe scanning.
func (ps *ProbeScanner) Scan(ctx context.Context) error {
	namespace := ps.namespace
	if ps.allNamespaces {
		namespace = ""
	}

	pods, err := ps.kubeClient.GetPods(ctx, namespace)
	if err != nil {
		return fmt.Errorf("failed to retrieve pods from namespace '%s': %w\n\nTroubleshooting tips:\n  - Verify the namespace exists: kubectl get namespaces\n  - Check if you have permissions: kubectl auth can-i get pods --namespace %s\n  - Ensure cluster connection is working: kubectl cluster-info", ps.namespace, err, ps.namespace)
	}

	report := ps.analyze(pods)

	if ps.output == "json" {
		encoder := json.NewEncoder(ps.out())
		encoder.SetIndent("", "  ")
		if err := encoder.Encode(report); err != nil {
			return fmt.Errorf("failed to write JSON report: %w", err)
		}
	} else {
		ps.printText(report)
	}

	if len(report.Findings) > 0 {
		return &ProbeIssuesFoundError{Message: "probe issues detected"}
	}

	return nil
}

// analyze inspects every eligible container and builds the report.
func (ps *ProbeScanner) analyze(pods *corev1.PodList) Report {
	report := Report{Namespace: ps.displayNamespace()}
	if pods == nil {
		return report
	}

	for _, pod := range pods.Items {
		if ps.skipPod(pod) {
			report.SkippedPods++
			continue
		}

		containers := pod.Spec.Containers
		if ps.includeInitContainers {
			all := make([]corev1.Container, 0, len(pod.Spec.Containers)+len(pod.Spec.InitContainers))
			all = append(all, pod.Spec.Containers...)
			all = append(all, pod.Spec.InitContainers...)
			containers = all
		}

		for _, container := range containers {
			report.ScannedContainers++

			for _, spec := range probeSpecs {
				if ps.probeType != "" && ps.probeType != spec.name {
					continue
				}

				finding, found := inspectProbe(pod, container, spec)
				if !found {
					continue
				}

				if ps.recommendation {
					finding.Recommendation = spec.tip + " " + spec.example
				}

				report.Findings = append(report.Findings, finding)
			}
		}
	}

	return report
}

// skipPod filters out pods where a missing probe is expected rather than a problem.
func (ps *ProbeScanner) skipPod(pod corev1.Pod) bool {
	switch pod.Status.Phase {
	case corev1.PodSucceeded, corev1.PodFailed:
		return true
	}

	if !ps.ignoreJobs {
		return false
	}

	for _, ref := range pod.OwnerReferences {
		if ref.Kind == "Job" {
			return true
		}
	}

	return false
}

// inspectProbe reports a missing probe or an invalid probe configuration.
func inspectProbe(pod corev1.Pod, container corev1.Container, spec probeSpec) (Finding, bool) {
	probe := spec.get(container)

	finding := Finding{
		Namespace: pod.Namespace,
		Pod:       pod.Name,
		Container: container.Name,
		Probe:     spec.name,
	}

	if probe == nil {
		finding.Status = "missing"
		finding.Message = fmt.Sprintf("no %s probe configured", spec.name)
		return finding, true
	}

	if problem := validateProbe(spec.name, probe); problem != "" {
		finding.Status = "invalid"
		finding.Message = problem
		return finding, true
	}

	return Finding{}, false
}

// validateProbe checks settings the API server accepts but that usually break in practice.
func validateProbe(kind string, probe *corev1.Probe) string {
	if probe.Exec == nil && probe.HTTPGet == nil && probe.TCPSocket == nil && probe.GRPC == nil {
		return "probe has no handler: set one of exec, httpGet, tcpSocket or grpc"
	}

	if kind != "readiness" && probe.SuccessThreshold > 1 {
		return fmt.Sprintf("successThreshold must be 1 for a %s probe, got %d", kind, probe.SuccessThreshold)
	}

	if probe.PeriodSeconds > 0 && probe.TimeoutSeconds > 0 && probe.TimeoutSeconds >= probe.PeriodSeconds {
		return fmt.Sprintf("timeoutSeconds (%d) must be lower than periodSeconds (%d)", probe.TimeoutSeconds, probe.PeriodSeconds)
	}

	if kind == "liveness" && probe.InitialDelaySeconds > 60 {
		return fmt.Sprintf("initialDelaySeconds (%d) is too long for a liveness probe; use a startupProbe instead", probe.InitialDelaySeconds)
	}

	return ""
}

func (ps *ProbeScanner) printText(report Report) {
	w := ps.out()

	if report.ScannedContainers == 0 && len(report.Findings) == 0 {
		fmt.Fprintf(w, "No pods found in namespace '%s'\n", report.Namespace)
		return
	}

	for _, finding := range report.Findings {
		label := "MISSING"
		if finding.Status == "invalid" {
			label = "INVALID"
		}

		fmt.Fprintf(w, "⚠️  [%s %s PROBE] Pod %s/%s (container: %s)\n",
			label, strings.ToUpper(finding.Probe), finding.Namespace, finding.Pod, finding.Container)

		if finding.Status == "invalid" {
			fmt.Fprintf(w, "   ❌ %s\n", finding.Message)
		}

		if finding.Recommendation != "" {
			fmt.Fprintf(w, "   💡 Recommendation: %s\n", finding.Recommendation)
		}
	}

	if len(report.Findings) == 0 {
		fmt.Fprintf(w, "✅ No probe issues found in namespace '%s' (scanned %d containers)\n", report.Namespace, report.ScannedContainers)
		return
	}

	fmt.Fprintf(w, "\n📊 Summary: %d issue(s) in namespace '%s' (scanned %d containers)\n",
		len(report.Findings), report.Namespace, report.ScannedContainers)

	if !ps.recommendation {
		fmt.Fprintf(w, "💡 Tip: run with --recommendation for actionable suggestions, or --output json for CI\n")
	}

	fmt.Fprintf(w, "📚 Learn more: %s\n", LearnMoreURL)
}
