package issuer

import (
	"bytes"
	"strings"
	"testing"

	"k8s.io/client-go/tools/clientcmd"
)

func TestRenderBootstrapKubeconfigIncludesConfiguredAPIServer(t *testing.T) {
	tokenID := strings.Repeat("ab", 3)
	tokenSecret := strings.Repeat("a", 16)
	bootstrapToken := tokenID + "." + tokenSecret

	kubeconfig, err := RenderBootstrapKubeconfig(BootstrapKubeconfig{
		APIServer:   "https://10.0.0.1:6443",
		ClusterName: "kubernetes",
		CADataPEM:   []byte("ca-data"),
	}, bootstrapToken)
	if err != nil {
		t.Fatalf("RenderBootstrapKubeconfig() error = %v", err)
	}
	if !strings.Contains(kubeconfig, "server: https://10.0.0.1:6443") {
		t.Fatal("kubeconfig missing configured api server")
	}
	if !strings.Contains(kubeconfig, "token: "+bootstrapToken) {
		t.Fatal("kubeconfig missing bootstrap token")
	}
	parsed, err := clientcmd.Load([]byte(kubeconfig))
	if err != nil {
		t.Fatalf("parse rendered kubeconfig: %v", err)
	}
	if got := parsed.Clusters["kubernetes"].Server; got != "https://10.0.0.1:6443" {
		t.Fatalf("cluster server = %q", got)
	}
	if !bytes.Equal(parsed.Clusters["kubernetes"].CertificateAuthorityData, []byte("ca-data")) {
		t.Fatal("cluster ca data mismatch")
	}
}

func TestRenderBootstrapKubeconfigHandlesYAMLSpecialCharacters(t *testing.T) {
	clusterName := "prod:cluster"
	apiServer := "https://10.0.0.1:6443"
	bootstrapToken := "abcdef.aaaaaaaaaaaaaaaa"

	kubeconfig, err := RenderBootstrapKubeconfig(BootstrapKubeconfig{
		APIServer:   apiServer,
		ClusterName: clusterName,
		CADataPEM:   []byte("ca-data"),
	}, bootstrapToken)
	if err != nil {
		t.Fatalf("RenderBootstrapKubeconfig() error = %v", err)
	}
	parsed, err := clientcmd.Load([]byte(kubeconfig))
	if err != nil {
		t.Fatalf("parse rendered kubeconfig: %v", err)
	}
	if got := parsed.Clusters[clusterName].Server; got != apiServer {
		t.Fatalf("cluster server = %q", got)
	}
	if got := parsed.AuthInfos["bootstrap-token"].Token; got != bootstrapToken {
		t.Fatal("rendered kubeconfig has an unexpected token")
	}
}
