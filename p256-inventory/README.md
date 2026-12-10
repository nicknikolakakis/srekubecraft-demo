# P-256 inventory

Finds every key and certificate in a Kubernetes cluster and reports its algorithm. Two Kind clusters: `baseline` runs defaults, `hardened` sets P-384 wherever a setting exists.

Versions: Kubernetes 1.37.0, cert-manager v1.21.3, Istio 1.32.1 (ambient), Go 1.27, OpenSSL 4.1 for the ML-DSA test.

```bash
task build
task up PROFILE=baseline
task inventory PROFILE=baseline
task up PROFILE=hardened
task inventory PROFILE=hardened
task mesh-check PROFILE=hardened
task ztunnel PROFILE=hardened
task mldsa PROFILE=baseline
task down PROFILE=baseline
```

The inventory reads every Secret plus `/etc/kubernetes` and `/var/lib/kubelet/pki` on each node, private keys included. Keys are piped into the scanner and never written to disk. The output holds algorithm, role and a hash of the public key. The clusters show up as `kind-p256-baseline` and `kind-p256-hardened` in your kubeconfig.

Not covered: Helm release Secrets (gzipped), JKS and PKCS#12 stores, keys in a KMS or HSM, keys inside container filesystems.
