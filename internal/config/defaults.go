package config

const (
	defaultBindAddr        = ":8080"
	defaultMetricsBindAddr = ":9090"
	defaultNamespace       = "kube-system"
	defaultMinTTLSeconds   = 60
	defaultTTLSeconds      = 600
	defaultMaxTTLSeconds   = 3600
	defaultClusterName     = "kubernetes"
	defaultBootstrapCAFile = "/var/run/secrets/kubernetes.io/serviceaccount/ca.crt"
)
