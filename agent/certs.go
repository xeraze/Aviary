// Aviary - network plugin platform for the Phoenix Discord client.
// Copyright (C) 2026 xeraze
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha1"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"math/big"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/windows/registry"
)

type CA struct {
	cert     *x509.Certificate
	key      *ecdsa.PrivateKey
	certPEM  []byte
	certDER  []byte
	thumb    string
	certPath string
	leafMu   sync.Mutex
	leaves   map[string]tls.Certificate
}

func loadOrCreateCA(dir string) (*CA, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	certPath := filepath.Join(dir, "ca.crt")
	keyPath := filepath.Join(dir, "ca.key")
	ca := &CA{certPath: certPath, leaves: map[string]tls.Certificate{}}

	if certPEM, err := os.ReadFile(certPath); err == nil {
		if keyPEM, err := os.ReadFile(keyPath); err == nil {
			if c, k, err := parseCA(certPEM, keyPEM); err == nil {
				ca.cert, ca.key = c, k
				ca.certPEM = certPEM
				ca.certDER = c.Raw
				ca.thumb = thumbprint(c.Raw)
				return ca, nil
			}
		}
	}

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	serial, _ := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	pub := key.PublicKey
	ski := sha1.Sum(elliptic.Marshal(pub.Curve, pub.X, pub.Y))
	tmpl := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: "Aviary Local CA", Organization: []string{"Aviary"}},
		NotBefore:             time.Now().Add(-24 * time.Hour),
		NotAfter:              time.Now().AddDate(10, 0, 0),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign | x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
		IsCA:                  true,
		MaxPathLenZero:        true,
		SubjectKeyId:          ski[:],
		DNSNames:              []string{"aviary.local"},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &pub, key)
	if err != nil {
		return nil, err
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, err
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, err
	}
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})
	if err := os.WriteFile(certPath, certPEM, 0o644); err != nil {
		return nil, err
	}
	if err := os.WriteFile(keyPath, keyPEM, 0o600); err != nil {
		return nil, err
	}
	_ = os.WriteFile(filepath.Join(dir, "ca.cer"), der, 0o644)
	ca.cert, ca.key = cert, key
	ca.certPEM = certPEM
	ca.certDER = der
	ca.thumb = thumbprint(der)
	return ca, nil
}

func parseCA(certPEM, keyPEM []byte) (*x509.Certificate, *ecdsa.PrivateKey, error) {
	block, _ := pem.Decode(certPEM)
	if block == nil {
		return nil, nil, fmt.Errorf("invalid CA certificate")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil, nil, err
	}
	keyBlock, _ := pem.Decode(keyPEM)
	if keyBlock == nil {
		return nil, nil, fmt.Errorf("invalid CA key")
	}
	raw, err := x509.ParsePKCS8PrivateKey(keyBlock.Bytes)
	if err != nil {
		return nil, nil, err
	}
	key, ok := raw.(*ecdsa.PrivateKey)
	if !ok {
		return nil, nil, fmt.Errorf("CA key is not ECDSA")
	}
	return cert, key, nil
}

func thumbprint(der []byte) string {
	sum := sha1.Sum(der)
	return strings.ToUpper(hex.EncodeToString(sum[:]))
}

func (ca *CA) Thumbprint() string { return ca.thumb }

func (ca *CA) leaf(host string) (tls.Certificate, error) {
	ca.leafMu.Lock()
	defer ca.leafMu.Unlock()
	if cert, ok := ca.leaves[host]; ok {
		return cert, nil
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, err
	}
	serial, _ := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: host, Organization: []string{"Aviary"}},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().AddDate(1, 0, 0),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     []string{host},
	}
	if ca.cert.SubjectKeyId != nil {
		tmpl.AuthorityKeyId = ca.cert.SubjectKeyId
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, ca.cert, &key.PublicKey, ca.key)
	if err != nil {
		return tls.Certificate{}, err
	}
	cert := tls.Certificate{Certificate: [][]byte{der, ca.cert.Raw}, PrivateKey: key}
	ca.leaves[host] = cert
	return cert, nil
}

func (ca *CA) trusted() bool {
	path := `Software\Microsoft\SystemCertificates\Root\Certificates\` + ca.thumb
	key, err := registry.OpenKey(registry.CURRENT_USER, path, registry.QUERY_VALUE)
	if err == nil {
		key.Close()
		return true
	}
	key, err = registry.OpenKey(registry.LOCAL_MACHINE, path, registry.QUERY_VALUE)
	if err == nil {
		key.Close()
		return true
	}
	return false
}

// ensureTrusted adds the local CA to the current user's trusted roots. Windows
// keeps user root certificates in the registry, and certutil adds them without
// a UI prompt for the current user.
func (ca *CA) ensureTrusted() bool {
	if ca.trusted() {
		return true
	}
	derPath := strings.TrimSuffix(ca.certPath, filepath.Ext(ca.certPath)) + ".cer"
	_ = os.WriteFile(derPath, ca.certDER, 0o644)
	cmd := exec.Command("certutil", "-user", "-addstore", "-f", "Root", derPath)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	if err := cmd.Run(); err != nil {
		agentLog("certutil addstore failed: %v", err)
	}
	return ca.trusted()
}

func (ca *CA) removeTrust() {
	if !ca.trusted() {
		return
	}
	cmd := exec.Command("certutil", "-user", "-delstore", "Root", ca.thumb)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	_ = cmd.Run()
}
