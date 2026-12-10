package main

import (
	"archive/tar"
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/mldsa"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"math/big"
	"strings"
	"testing"
	"time"
)

func selfSigned(t *testing.T, k crypto.Signer, isCA bool) (certPEM, keyPEM []byte) {
	t.Helper()
	tpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "t"},
		NotAfter: time.Now().Add(time.Hour), IsCA: isCA, BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, k.Public(), k)
	if err != nil {
		t.Fatal(err)
	}
	kder, err := x509.MarshalPKCS8PrivateKey(k)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
		pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: kder})
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func TestAlgorithms(t *testing.T) {
	_, ed, _ := ed25519.GenerateKey(rand.Reader)
	cases := map[string]crypto.Signer{
		"ECDSA-P256": must(ecdsa.GenerateKey(elliptic.P256(), rand.Reader)),
		"ECDSA-P384": must(ecdsa.GenerateKey(elliptic.P384(), rand.Reader)),
		"RSA-2048":   must(rsa.GenerateKey(rand.Reader, 2048)),
		"Ed25519":    ed,
		"ML-DSA-65":  must(mldsa.GenerateKey(mldsa.MLDSA65())),
	}
	for want, k := range cases {
		cert, key := selfSigned(t, k, true)
		got := dedupe(inspectPEM("x", append(key, cert...)))
		if len(got) != 1 || got[0].Algorithm != want || got[0].Role != "ca" {
			t.Errorf("want one %s ca, got %+v", want, got)
		}
	}
}

func TestSecretListAndNoLeak(t *testing.T) {
	cert, key := selfSigned(t, must(ecdsa.GenerateKey(elliptic.P256(), rand.Reader)), false)
	b64 := base64.StdEncoding.EncodeToString
	doc := must(json.Marshal(map[string]any{"kind": "List", "items": []any{map[string]any{
		"kind": "Secret", "metadata": map[string]any{"name": "web", "namespace": "shop"},
		"data": map[string]string{"tls.crt": b64(cert), "tls.key": b64(key), "other": b64([]byte("hello"))},
	}}}))
	got := must(scan(bytes.NewReader(doc), "json"))
	if len(got) != 1 || got[0].Location != "Secret/shop/web" || got[0].Algorithm != "ECDSA-P256" {
		t.Fatalf("got %+v", got)
	}
	block, _ := pem.Decode(key)
	if strings.Contains(fmt.Sprintf("%+v", got), b64(block.Bytes)[:20]) {
		t.Fatal("private key material in output")
	}
}

func TestTarKubeconfigAndUnparsed(t *testing.T) {
	cert, _ := selfSigned(t, must(rsa.GenerateKey(rand.Reader, 2048)), true)
	files := map[string]string{
		"admin.conf": "clusters:\n- cluster:\n    certificate-authority-data: " + base64.StdEncoding.EncodeToString(cert) + "\n",
		"cosign.key": string(pem.EncodeToMemory(&pem.Block{Type: "ENCRYPTED SIGSTORE PRIVATE KEY", Bytes: []byte("x")})),
	}
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for n, c := range files {
		_ = tw.WriteHeader(&tar.Header{Name: n, Mode: 0o600, Size: int64(len(c)), Typeflag: tar.TypeReg})
		_, _ = tw.Write([]byte(c))
	}
	tw.Close()
	got := must(scan(&buf, "tar"))
	if len(got) != 2 || got[0].Algorithm != "RSA-2048" || got[1].Role != "unparsed" {
		t.Fatalf("got %+v", got)
	}
}
