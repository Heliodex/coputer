package keys

import (
	"crypto/ecdsa"
	"crypto/tls"
	"net"
	"testing"
)

func TestTLS(t *testing.T) {
	sk, err := DecodeSK(skf1)

	Assert(t, err)

	cert1, err := sk.TLS()

	Assert(t, err)

	cert2, err := sk.TLS()

	Assert(t, err)

	if !cert1.PrivateKey.(*ecdsa.PrivateKey).Equal(cert2.PrivateKey) {
		t.Error("TLS key is not deterministic")
	}

	// make sure the certificate actually works in a handshake
	c, s := net.Pipe()

	go tls.Server(s, {
		Certificates: {cert1},
	}).Handshake()

	if err = tls.Client(c, {
		InsecureSkipVerify: true,
	}).Handshake(); err != nil {
		t.Error("handshake failed:", err)
	}
}
