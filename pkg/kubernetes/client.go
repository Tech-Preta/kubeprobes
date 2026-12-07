package kubernetes

import (
	"context"

	corev1 "k8s.io/api/core/v1"
	v1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
)

// Client wraps the Kubernetes clientset.
type Client struct {
	clientset kubernetes.Interface
}

// NewClient creates a new Kubernetes client.
//
// When neither kubeconfig nor kubeContext is given, it first tries the
// in-cluster service account, so the binary works inside a Pod without a
// mounted kubeconfig. Otherwise it falls back to the usual kubeconfig rules
// ($KUBECONFIG, ~/.kube/config, --kubeconfig).
func NewClient(kubeconfig, kubeContext string) (*Client, error) {
	config, err := restConfig(kubeconfig, kubeContext)
	if err != nil {
		return nil, err
	}

	// Larger clusters list a lot of pods; the client-go defaults (5/10) throttle
	// the scan and turn it into a slow, retry-heavy request.
	config.QPS = 50
	config.Burst = 100
	config.UserAgent = "kubeprobes"

	clientset, err := kubernetes.NewForConfig(config)
	if err != nil {
		return nil, err
	}

	return &Client{clientset: clientset}, nil
}

func restConfig(kubeconfig, kubeContext string) (*rest.Config, error) {
	if kubeconfig == "" && kubeContext == "" {
		if config, err := rest.InClusterConfig(); err == nil {
			return config, nil
		}
	}

	loadingRules := clientcmd.NewDefaultClientConfigLoadingRules()
	if kubeconfig != "" {
		loadingRules.ExplicitPath = kubeconfig
	}

	return clientcmd.NewNonInteractiveDeferredLoadingClientConfig(
		loadingRules,
		&clientcmd.ConfigOverrides{CurrentContext: kubeContext},
	).ClientConfig()
}

// GetPods returns pods from a namespace. An empty namespace lists all namespaces.
func (c *Client) GetPods(ctx context.Context, namespace string) (*corev1.PodList, error) {
	return c.clientset.CoreV1().Pods(namespace).List(ctx, v1.ListOptions{})
}

// GetPodsInAllNamespaces lists pods across the whole cluster.
func (c *Client) GetPodsInAllNamespaces(ctx context.Context) (*corev1.PodList, error) {
	return c.GetPods(ctx, "")
}
