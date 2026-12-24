package keys

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha3"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"fmt"
	"math/big"
	"net"
	"time"
)

func (sk SK) TLS() (cert tls.Certificate, err error) {
	// fuck the secret key, as long as it's d e t e r m i n i s t i c
	// (ecdsa.GenerateKey ignores its reader since Go 1.26)
	raw := sha3.Sum384(sk[:])

	esk, err := ecdsa.ParseRawPrivateKey(elliptic.P384(), raw[:])
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("derive ECDSA key: %v", err)
	}

	notBefore := time.Now()
	notAfter := notBefore.Add(24 * time.Hour) // 1 day validity

	serialNumber, err := rand.Int(rand.Reader, (&big.Int{}).Lsh(big.NewInt(1), 128))
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("generate serial number: %v", err)
	}

	template := &x509.Certificate{
		SerialNumber: serialNumber,
		Subject: pkix.Name{
			Organization: []string{"wallflower"},
		},
		NotBefore: notBefore,
		NotAfter: notAfter,
		KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IPAddresses: []net.IP{net.IPv6loopback},
	}

	der, err := x509.CreateCertificate(rand.Reader, template, template, &esk.PublicKey, esk)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("create X.509 certificate: %v", err)
	}

	return tls.Certificate{
		Certificate: [][]byte{der},
		PrivateKey: esk,
	}, nil
}
