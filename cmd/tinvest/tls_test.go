package main

import (
	"crypto/sha256"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"net/http"
	"testing"
)

func TestEmbeddedRootCA(t *testing.T) {
	block, rest := pem.Decode(russianRootCA)
	if block == nil || block.Type != "CERTIFICATE" || len(rest) != 0 {
		t.Fatal("expected one PEM certificate")
	}
	const fingerprint = "d26d2d0231b7c39f92cc738512ba54103519e4405d68b5bd703e9788ca8ecf31"
	if fmt.Sprintf("%x", sha256.Sum256(block.Bytes)) != fingerprint {
		t.Fatal("unexpected Russian Trusted Root CA fingerprint")
	}
	root, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	client, err := apiHTTPClient()
	if err != nil {
		t.Fatal(err)
	}
	transport := client.Transport.(*http.Transport)
	cfg := transport.TLSClientConfig
	if transport == http.DefaultTransport || cfg == nil || cfg.RootCAs == nil || cfg.InsecureSkipVerify {
		t.Fatal("expected a private transport with certificate verification enabled")
	}
	if _, err := root.Verify(x509.VerifyOptions{Roots: cfg.RootCAs}); err != nil {
		t.Fatal(err)
	}
}
