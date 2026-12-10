package main

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// Finding never carries key material, only public attributes.
type Finding struct {
	Location, Role, Algorithm, SignedWith, KeyID string
}

// kubeconfigs embed certificates and keys as base64 fields
var kubeconfigData = regexp.MustCompile(`(?m)^\s*(certificate-authority-data|client-certificate-data|client-key-data):\s*(\S+)\s*$`)

func walkJSON(v any, loc string) []Finding {
	var out []Finding
	switch t := v.(type) {
	case map[string]any:
		if id := objectID(t); id != "" {
			loc = id
		}
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			out = append(out, walkJSON(t[k], loc)...)
		}
	case []any:
		for _, e := range t {
			out = append(out, walkJSON(e, loc)...)
		}
	case string:
		out = append(out, inspectText(loc, t)...)
	}
	return out
}

func objectID(m map[string]any) string {
	kind, _ := m["kind"].(string)
	meta, _ := m["metadata"].(map[string]any)
	name, _ := meta["name"].(string)
	if kind == "" || name == "" {
		return ""
	}
	if ns, _ := meta["namespace"].(string); ns != "" {
		return kind + "/" + ns + "/" + name
	}
	return kind + "/" + name
}

func inspectText(loc, s string) []Finding {
	if strings.Contains(s, "-----BEGIN ") {
		return inspectPEM(loc, []byte(s))
	}
	if b, err := base64.StdEncoding.DecodeString(s); err == nil && strings.Contains(string(b), "-----BEGIN ") {
		return inspectPEM(loc, b)
	}
	var out []Finding
	for _, m := range kubeconfigData.FindAllStringSubmatch(s, -1) {
		if b, err := base64.StdEncoding.DecodeString(m[2]); err == nil {
			out = append(out, inspectPEM(loc, b)...)
		}
	}
	return out
}

func inspectPEM(loc string, b []byte) []Finding {
	var out []Finding
	for {
		var block *pem.Block
		block, b = pem.Decode(b)
		if block == nil {
			return out
		}
		out = append(out, inspectBlock(loc, block))
	}
}

func inspectBlock(loc string, b *pem.Block) Finding {
	unparsed := Finding{Location: loc, Role: "unparsed", Algorithm: b.Type, SignedWith: "-", KeyID: "-"}
	switch {
	case b.Type == "CERTIFICATE":
		c, err := x509.ParseCertificate(b.Bytes)
		if err != nil {
			return unparsed
		}
		return certFinding(loc, c)
	case strings.Contains(b.Type, "PUBLIC KEY"):
		if k, err := x509.ParsePKIXPublicKey(b.Bytes); err == nil {
			return Finding{loc, "public-key", algorithm(k), "-", keyID(k)}
		}
	case strings.Contains(b.Type, "PRIVATE KEY"):
		if k := parsePrivate(b.Bytes); k != nil {
			return Finding{loc, "private-key", algorithm(k.Public()), "-", keyID(k.Public())}
		}
	}
	return unparsed
}

func certFinding(loc string, c *x509.Certificate) Finding {
	role := "leaf"
	if c.IsCA {
		role = "ca"
	}
	return Finding{loc, role, algorithm(c.PublicKey), c.SignatureAlgorithm.String(), keyID(c.PublicKey)}
}

func parsePrivate(der []byte) crypto.Signer {
	if k, err := x509.ParsePKCS8PrivateKey(der); err == nil {
		s, _ := k.(crypto.Signer)
		return s
	}
	if k, err := x509.ParseECPrivateKey(der); err == nil {
		return k
	}
	if k, err := x509.ParsePKCS1PrivateKey(der); err == nil {
		return k
	}
	return nil
}

func algorithm(pub any) string {
	switch k := pub.(type) {
	case *ecdsa.PublicKey:
		return "ECDSA-" + strings.ReplaceAll(k.Curve.Params().Name, "-", "")
	case *rsa.PublicKey:
		return fmt.Sprintf("RSA-%d", k.N.BitLen())
	case ed25519.PublicKey:
		return "Ed25519"
	case *mldsa.PublicKey:
		return k.Parameters().String()
	}
	return fmt.Sprintf("unknown(%T)", pub)
}

func keyID(pub any) string {
	der, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		return "-"
	}
	sum := sha256.Sum256(der)
	return hex.EncodeToString(sum[:6])
}

// a key and its certificate in one object count once
func dedupe(in []Finding) []Finding {
	rank := map[string]int{"ca": 0, "leaf": 1, "public-key": 2, "private-key": 3, "unparsed": 4}
	sort.SliceStable(in, func(i, j int) bool { return rank[in[i].Role] < rank[in[j].Role] })
	seen := map[string]bool{}
	var out []Finding
	for _, f := range in {
		k := f.Location + f.KeyID
		if f.KeyID == "-" {
			k += f.Algorithm
		}
		if !seen[k] {
			seen[k] = true
			out = append(out, f)
		}
	}
	return out
}
