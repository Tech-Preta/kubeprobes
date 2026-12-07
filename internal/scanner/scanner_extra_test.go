package scanner

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// recordingClient records the namespace the scanner asked for.
type recordingClient struct {
	pods      *corev1.PodList
	namespace string
}

func (r *recordingClient) GetPods(ctx context.Context, namespace string) (*corev1.PodList, error) {
	r.namespace = namespace
	return r.pods, nil
}

func probeWithHandler() corev1.Probe {
	return corev1.Probe{
		ProbeHandler: corev1.ProbeHandler{
			HTTPGet: &corev1.HTTPGetAction{Path: "/healthz"},
		},
	}
}

func TestValidateProbe(t *testing.T) {
	tests := []struct {
		name    string
		kind    string
		probe   corev1.Probe
		wantMsg string
	}{
		{
			name:  "healthy probe",
			kind:  "liveness",
			probe: probeWithHandler(),
		},
		{
			name:    "no handler",
			kind:    "readiness",
			probe:   corev1.Probe{},
			wantMsg: "probe has no handler",
		},
		{
			name: "successThreshold above 1 on liveness",
			kind: "liveness",
			probe: func() corev1.Probe {
				p := probeWithHandler()
				p.SuccessThreshold = 2
				return p
			}(),
			wantMsg: "successThreshold must be 1",
		},
		{
			name: "successThreshold above 1 on readiness is allowed",
			kind: "readiness",
			probe: func() corev1.Probe {
				p := probeWithHandler()
				p.SuccessThreshold = 3
				return p
			}(),
		},
		{
			name: "timeout equal to period",
			kind: "readiness",
			probe: func() corev1.Probe {
				p := probeWithHandler()
				p.PeriodSeconds = 10
				p.TimeoutSeconds = 10
				return p
			}(),
			wantMsg: "must be lower than periodSeconds",
		},
		{
			name: "long initial delay on liveness",
			kind: "liveness",
			probe: func() corev1.Probe {
				p := probeWithHandler()
				p.InitialDelaySeconds = 120
				return p
			}(),
			wantMsg: "is too long for a liveness probe",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := validateProbe(tt.kind, &tt.probe)
			if tt.wantMsg == "" {
				if got != "" {
					t.Fatalf("expected no problem, got %q", got)
				}
				return
			}
			if !strings.Contains(got, tt.wantMsg) {
				t.Fatalf("expected %q in %q", tt.wantMsg, got)
			}
		})
	}
}

func TestScanSkipsFinishedAndJobPods(t *testing.T) {
	finished := createTestPod("done", "ns", false, false, false)
	finished.Status.Phase = corev1.PodSucceeded

	job := createTestPod("batch", "ns", false, false, false)
	job.OwnerReferences = []metav1.OwnerReference{{Kind: "Job", Name: "batch"}}

	broken := createTestPod("broken", "ns", false, false, false)

	client := &recordingClient{pods: &corev1.PodList{Items: []corev1.Pod{finished, job, broken}}}
	ps := NewProbeScannerWithClient(client, "ns", "", false)
	ps.SetOutput("json")

	var buf bytes.Buffer
	ps.SetWriter(&buf)

	err := ps.Scan(context.Background())
	if err == nil {
		t.Fatal("expected ProbeIssuesFoundError for the remaining pod")
	}

	var report Report
	if err := json.Unmarshal(buf.Bytes(), &report); err != nil {
		t.Fatalf("report is not valid JSON: %v\n%s", err, buf.String())
	}

	if report.ScannedContainers != 1 {
		t.Errorf("expected 1 scanned container, got %d", report.ScannedContainers)
	}
	if report.SkippedPods != 2 {
		t.Errorf("expected 2 skipped pods, got %d", report.SkippedPods)
	}
	if len(report.Findings) != 3 {
		t.Errorf("expected 3 findings, got %d", len(report.Findings))
	}
	for _, finding := range report.Findings {
		if finding.Pod != "broken" {
			t.Errorf("unexpected finding for pod %q", finding.Pod)
		}
		if finding.Status != "missing" {
			t.Errorf("expected missing status, got %q", finding.Status)
		}
	}
}

func TestScanIncludeJobs(t *testing.T) {
	job := createTestPod("batch", "ns", true, true, true)
	job.OwnerReferences = []metav1.OwnerReference{{Kind: "Job", Name: "batch"}}

	client := &recordingClient{pods: &corev1.PodList{Items: []corev1.Pod{job}}}
	ps := NewProbeScannerWithClient(client, "ns", "", false)
	ps.SetIgnoreJobs(false)

	var buf bytes.Buffer
	ps.SetWriter(&buf)

	if err := ps.Scan(context.Background()); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(buf.String(), "scanned 1 containers") {
		t.Errorf("expected the job pod to be scanned, got: %s", buf.String())
	}
}

func TestScanAllNamespaces(t *testing.T) {
	client := &recordingClient{pods: &corev1.PodList{}}
	ps := NewProbeScannerWithClient(client, "ns", "", false)
	ps.SetAllNamespaces(true)

	var buf bytes.Buffer
	ps.SetWriter(&buf)

	if err := ps.Scan(context.Background()); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if client.namespace != "" {
		t.Errorf("expected an empty namespace for all-namespaces, got %q", client.namespace)
	}
	if !strings.Contains(buf.String(), "all namespaces") {
		t.Errorf("expected the report to mention all namespaces, got: %s", buf.String())
	}
}

func TestScanRecommendationAndJSON(t *testing.T) {
	pod := createTestPod("p", "ns", false, false, false)
	client := &recordingClient{pods: &corev1.PodList{Items: []corev1.Pod{pod}}}

	ps := NewProbeScannerWithClient(client, "ns", "liveness", true)
	ps.SetOutput("json")

	var buf bytes.Buffer
	ps.SetWriter(&buf)

	if err := ps.Scan(context.Background()); err == nil {
		t.Fatal("expected ProbeIssuesFoundError")
	}

	var report Report
	if err := json.Unmarshal(buf.Bytes(), &report); err != nil {
		t.Fatalf("report is not valid JSON: %v", err)
	}
	if len(report.Findings) != 1 {
		t.Fatalf("expected 1 finding, got %d", len(report.Findings))
	}
	if report.Findings[0].Recommendation == "" {
		t.Error("expected a recommendation")
	}
	if report.Findings[0].Probe != "liveness" {
		t.Errorf("expected only the liveness probe, got %q", report.Findings[0].Probe)
	}
}

func TestScanTextOutputForInvalidProbe(t *testing.T) {
	pod := createTestPod("p", "ns", true, true, true)
	pod.Spec.Containers[0].LivenessProbe.SuccessThreshold = 2

	client := &recordingClient{pods: &corev1.PodList{Items: []corev1.Pod{pod}}}
	ps := NewProbeScannerWithClient(client, "ns", "liveness", false)

	var buf bytes.Buffer
	ps.SetWriter(&buf)

	if err := ps.Scan(context.Background()); err == nil {
		t.Fatal("expected ProbeIssuesFoundError")
	}
	if !strings.Contains(buf.String(), "INVALID LIVENESS PROBE") {
		t.Errorf("expected an INVALID finding in the text output, got: %s", buf.String())
	}
}
