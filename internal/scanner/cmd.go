package scanner

import (
	"context"
	"fmt"
	"time"

	"github.com/spf13/cobra"
)

// NewScanCommand creates the scan command
func NewScanCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "scan",
		Short: "Scan Kubernetes workloads for probes",
		Long: `Scan Kubernetes workloads for missing liveness, readiness, or startup probes.

This command connects to your Kubernetes cluster and examines pods to identify
containers that are missing health check probes. Proper probe configuration is
essential for reliable application deployments and effective health monitoring.
It also flags probes that exist but are configured in a way that usually breaks
in practice, such as a timeout longer than the period.

Pods that already finished and pods owned by Jobs/CronJobs are skipped by
default, since missing probes there is expected. Use --include-jobs to scan them.

Exit codes:
  0: No probe issues found
  1: Probe issues detected or the scan failed`,
		Example: `  # Scan all workloads in the default namespace
  kubeprobes scan

  # Scan with recommendations for missing probes
  kubeprobes scan --recommendation

  # Scan the whole cluster and emit JSON for CI
  kubeprobes scan --all-namespaces --output json

  # POSIX syntax: grouped short flags
  kubeprobes scan -rp liveness

  # Scan using a specific kubeconfig file and context
  kubeprobes scan --kubeconfig ~/.kube/config --kubeContext production`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			kubeconfig, err := cmd.Flags().GetString("kubeconfig")
			if err != nil {
				return fmt.Errorf("failed to read kubeconfig flag: %w", err)
			}

			kubeContext, err := cmd.Flags().GetString("kubeContext")
			if err != nil {
				return fmt.Errorf("failed to read kubeContext flag: %w", err)
			}

			namespace, err := cmd.Flags().GetString("namespace")
			if err != nil {
				return fmt.Errorf("failed to read namespace flag: %w", err)
			}

			probeType, err := cmd.Flags().GetString("probe-type")
			if err != nil {
				return fmt.Errorf("failed to read probe-type flag: %w", err)
			}

			recommendation, err := cmd.Flags().GetBool("recommendation")
			if err != nil {
				return fmt.Errorf("failed to read recommendation flag: %w", err)
			}

			allNamespaces, err := cmd.Flags().GetBool("all-namespaces")
			if err != nil {
				return fmt.Errorf("failed to read all-namespaces flag: %w", err)
			}

			includeInitContainers, err := cmd.Flags().GetBool("include-init-containers")
			if err != nil {
				return fmt.Errorf("failed to read include-init-containers flag: %w", err)
			}

			includeJobs, err := cmd.Flags().GetBool("include-jobs")
			if err != nil {
				return fmt.Errorf("failed to read include-jobs flag: %w", err)
			}

			output, err := cmd.Flags().GetString("output")
			if err != nil {
				return fmt.Errorf("failed to read output flag: %w", err)
			}
			if output != "text" && output != "json" {
				return fmt.Errorf("invalid output format '%s': valid values are text and json", output)
			}

			timeout, err := cmd.Flags().GetDuration("timeout")
			if err != nil {
				return fmt.Errorf("failed to read timeout flag: %w", err)
			}

			ctx := cmd.Context()
			if ctx == nil {
				ctx = context.Background()
			}
			if timeout > 0 {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, timeout)
				defer cancel()
			}

			probeScanner, err := NewProbeScanner(kubeconfig, kubeContext, namespace, probeType, recommendation)
			if err != nil {
				return err
			}

			probeScanner.SetWriter(cmd.OutOrStdout())
			probeScanner.SetAllNamespaces(allNamespaces)
			probeScanner.SetIncludeInitContainers(includeInitContainers)
			probeScanner.SetIgnoreJobs(!includeJobs)
			probeScanner.SetOutput(output)

			return probeScanner.Scan(ctx)
		},
	}

	cmd.Flags().StringP("kubeconfig", "k", "", "Path to the kubeconfig file (defaults to $KUBECONFIG or ~/.kube/config)")
	cmd.Flags().StringP("kubeContext", "c", "", "Kubernetes context to use (defaults to current context)")
	cmd.Flags().StringP("namespace", "n", "default", "Kubernetes namespace to scan (default: default)")
	cmd.Flags().StringP("probe-type", "p", "", "Type of probe to scan for: liveness, readiness, or startup (default: all types)")
	cmd.Flags().BoolP("recommendation", "r", false, "Show actionable recommendations for missing probes")
	cmd.Flags().BoolP("all-namespaces", "A", false, "Scan pods across all namespaces")
	cmd.Flags().Bool("include-init-containers", false, "Also check init containers")
	cmd.Flags().Bool("include-jobs", false, "Include pods owned by Jobs and CronJobs (skipped by default)")
	cmd.Flags().StringP("output", "o", "text", "Output format: text or json")
	cmd.Flags().DurationP("timeout", "t", 30*time.Second, "Timeout for the whole scan (0 disables it)")

	// Add custom completion for probe-type flag
	err := cmd.RegisterFlagCompletionFunc("probe-type", func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		return []string{"liveness", "readiness", "startup"}, cobra.ShellCompDirectiveNoFileComp
	})
	if err != nil {
		// Log error but don't fail the command creation
		fmt.Printf("Warning: failed to register completion for probe-type flag: %v\n", err)
	}

	err = cmd.RegisterFlagCompletionFunc("output", func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		return []string{"text", "json"}, cobra.ShellCompDirectiveNoFileComp
	})
	if err != nil {
		fmt.Printf("Warning: failed to register completion for output flag: %v\n", err)
	}

	return cmd
}
