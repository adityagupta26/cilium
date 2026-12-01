// SPDX-License-Identifier: Apache-2.0
// Copyright Authors of Cilium

package install

import (
	"context"
	"io"
	"testing"

	"github.com/blang/semver/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"helm.sh/helm/v4/pkg/cli"
	"helm.sh/helm/v4/pkg/cli/values"
	"helm.sh/helm/v4/pkg/getter"
	appsv1 "k8s.io/api/apps/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/cilium/cilium/cilium-cli/k8s"
)

func Test_getClusterName(t *testing.T) {
	assert.Empty(t, getClusterName(nil))

	opts := values.Options{}
	vals, err := opts.MergeValues(getter.All(cli.New()))
	assert.NoError(t, err)
	assert.Empty(t, getClusterName(vals))

	opts = values.Options{JSONValues: []string{"cluster={}"}}
	vals, err = opts.MergeValues(getter.All(cli.New()))
	assert.NoError(t, err)
	assert.Empty(t, getClusterName(vals))

	opts = values.Options{Values: []string{"cluster.name=my-cluster"}}
	vals, err = opts.MergeValues(getter.All(cli.New()))
	assert.NoError(t, err)
	assert.Equal(t, "my-cluster", getClusterName(vals))
}

func Test_trimEKSClusterName(t *testing.T) {
	vals := ""
	assert.Empty(t, trimEKSClusterName(vals))

	vals = "invalid-arn-format"
	assert.Equal(t, "invalid-arn-format", trimEKSClusterName(vals))

	vals = "arn:aws:eks:region:account-id:cluster/"
	assert.Empty(t, trimEKSClusterName(vals))

	vals = "arn:aws:eks:eu-west-1:111111111111:cluster/my-cluster"
	assert.Equal(t, "my-cluster", trimEKSClusterName(vals))

	vals = "arn:aws:eks:us-west-1:123456789012:cluster/eks-my-cluster"
	assert.Equal(t, "eks-my-cluster", trimEKSClusterName(vals))

	vals = "my-cluster.eu-west-1.eksctl.io"
	assert.Equal(t, "my-cluster", trimEKSClusterName(vals))

	vals = "eks-cilium-test-1.ap-northeast-1.eksctl.io"
	assert.Equal(t, "eks-cilium-test-1", trimEKSClusterName(vals))
}

type mockAutodetectK8sClient struct {
	k8sInstallerImplementation
	apiServerHost string
	apiServerPort string
}

func (m *mockAutodetectK8sClient) AutodetectFlavor(_ context.Context) k8s.Flavor {
	return k8s.Flavor{Kind: k8s.KindUnknown}
}

func (m *mockAutodetectK8sClient) ListDaemonSet(_ context.Context, _ string, _ metav1.ListOptions) (*appsv1.DaemonSetList, error) {
	return &appsv1.DaemonSetList{}, nil
}

func (m *mockAutodetectK8sClient) GetAPIServerHostAndPort() (string, string) {
	return m.apiServerHost, m.apiServerPort
}

func Test_preinstall_ReuseValues(t *testing.T) {
	client := &mockAutodetectK8sClient{
		apiServerHost: "localhost",
		apiServerPort: "11792",
	}

	t.Run("preserves previous release values when reused", func(t *testing.T) {
		k := &K8sInstaller{
			client:       client,
			chartVersion: semver.MustParse("1.20.5"),
			params: Parameters{
				Writer:       io.Discard,
				DatapathMode: DatapathTunnel,
				HelmOpts:     values.Options{},
			},
		}
		prevValues := map[string]any{
			"k8sServiceHost":       "172.18.0.2",
			"k8sServicePort":       8443,
			"kubeProxyReplacement": true,
		}

		require.NoError(t, k.preinstall(t.Context(), prevValues))
		assert.Empty(t, k.params.HelmOpts.Values)
	})

	t.Run("autodetects unset values when no base values provided", func(t *testing.T) {
		k := &K8sInstaller{
			client:       client,
			chartVersion: semver.MustParse("1.20.5"),
			params: Parameters{
				Writer:       io.Discard,
				DatapathMode: DatapathTunnel,
				HelmOpts:     values.Options{},
			},
		}

		require.NoError(t, k.preinstall(t.Context(), nil))
		assert.Equal(t, []string{
			"kubeProxyReplacement=true",
			"k8sServiceHost=localhost",
			"k8sServicePort=11792",
		}, k.params.HelmOpts.Values)
	})
}
