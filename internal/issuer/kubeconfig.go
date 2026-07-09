package issuer

import (
	"strings"

	"k8s.io/client-go/tools/clientcmd"
	clientcmdapi "k8s.io/client-go/tools/clientcmd/api"
)

func RenderBootstrapKubeconfig(cfg BootstrapKubeconfig, token string) (string, error) {
	if strings.TrimSpace(cfg.APIServer) == "" {
		return "", NewError(ErrorCodeInternal, "bootstrap api server is required")
	}
	if strings.TrimSpace(cfg.ClusterName) == "" {
		return "", NewError(ErrorCodeInternal, "bootstrap cluster name is required")
	}
	if len(cfg.CADataPEM) == 0 {
		return "", NewError(ErrorCodeInternal, "bootstrap ca data is required")
	}
	if strings.TrimSpace(token) == "" {
		return "", NewError(ErrorCodeInternal, "bootstrap token is required")
	}

	contextName := "bootstrap-token@" + cfg.ClusterName
	kubeconfig := clientcmdapi.Config{
		Kind:       "Config",
		APIVersion: "v1",
		Clusters: map[string]*clientcmdapi.Cluster{
			cfg.ClusterName: {
				Server:                   cfg.APIServer,
				CertificateAuthorityData: cfg.CADataPEM,
			},
		},
		AuthInfos: map[string]*clientcmdapi.AuthInfo{
			"bootstrap-token": {
				Token: token,
			},
		},
		Contexts: map[string]*clientcmdapi.Context{
			contextName: {
				Cluster:  cfg.ClusterName,
				AuthInfo: "bootstrap-token",
			},
		},
		CurrentContext: contextName,
	}

	rendered, err := clientcmd.Write(kubeconfig)
	if err != nil {
		return "", WrapError(ErrorCodeInternal, "render bootstrap kubeconfig", err)
	}
	return string(rendered), nil
}
