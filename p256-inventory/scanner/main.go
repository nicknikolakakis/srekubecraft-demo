package main

import (
	"archive/tar"
	"crypto/tls"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"time"
)

func main() {
	format := flag.String("format", "json", "stdin format: json, tar or pem")
	source := flag.String("source", "cluster", "label for the first output column")
	probe := flag.String("probe", "", "host:port to handshake with instead of reading stdin")
	flag.Parse()

	var findings []Finding
	var err error
	if *probe != "" {
		findings, err = probeTLS(*probe)
	} else {
		findings, err = scan(os.Stdin, *format)
	}
	if err != nil {
		slog.Error("scan failed", "source", *source, "err", err)
		os.Exit(1)
	}
	for _, f := range findings {
		fmt.Printf("%s\t%s\t%s\t%s\t%s\t%s\n", *source, f.Location, f.Role, f.Algorithm, f.SignedWith, f.KeyID)
	}
}

func scan(r io.Reader, format string) ([]Finding, error) {
	switch format {
	case "json":
		var doc any
		if err := json.NewDecoder(r).Decode(&doc); err != nil {
			return nil, fmt.Errorf("decode json: %w", err)
		}
		return dedupe(walkJSON(doc, "")), nil
	case "tar":
		return scanTar(r)
	case "pem":
		b, err := io.ReadAll(r)
		if err != nil {
			return nil, err
		}
		return dedupe(inspectPEM("stdin", b)), nil
	}
	return nil, fmt.Errorf("unknown format %q", format)
}

func scanTar(r io.Reader) ([]Finding, error) {
	var out []Finding
	tr := tar.NewReader(r)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return dedupe(out), nil
		}
		if err != nil {
			return nil, fmt.Errorf("read tar: %w", err)
		}
		if h.Typeflag != tar.TypeReg {
			continue
		}
		b, err := io.ReadAll(tr)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", h.Name, err)
		}
		out = append(out, inspectText(h.Name, string(b))...)
	}
}

func probeTLS(addr string) ([]Finding, error) {
	d := &net.Dialer{Timeout: 5 * time.Second}
	// inventory only, nothing is sent over this connection
	conn, err := tls.DialWithDialer(d, "tcp", addr, &tls.Config{InsecureSkipVerify: true})
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	st := conn.ConnectionState()
	out := []Finding{{Location: addr, Role: "kex", Algorithm: st.CurveID.String(), SignedWith: tls.VersionName(st.Version), KeyID: "-"}}
	for _, c := range st.PeerCertificates {
		out = append(out, certFinding(addr, c))
	}
	return out, nil
}
