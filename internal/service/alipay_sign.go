package service

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"time"
)

const (
	alipayTimestampLayout = "2006-01-02 15:04:05"
)

type alipaySigner struct {
	privateKey *rsa.PrivateKey
	publicKey  *rsa.PublicKey
}

func newAlipaySigner(privateKeyPEM, publicKeyPEM string) (*alipaySigner, error) {
	privateKeyPEM = strings.TrimSpace(privateKeyPEM)
	publicKeyPEM = strings.TrimSpace(publicKeyPEM)
	if privateKeyPEM == "" {
		return nil, errors.New("alipay private key is empty")
	}
	if publicKeyPEM == "" {
		return nil, errors.New("alipay public key is empty")
	}

	priv, err := parseRSAPrivateKeyPEM(privateKeyPEM)
	if err != nil {
		return nil, fmt.Errorf("parse alipay private key: %w", err)
	}
	pub, err := parseRSAPublicKeyPEM(publicKeyPEM)
	if err != nil {
		return nil, fmt.Errorf("parse alipay public key: %w", err)
	}
	return &alipaySigner{privateKey: priv, publicKey: pub}, nil
}

func parseRSAPrivateKeyPEM(pemString string) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode([]byte(pemString))
	if block == nil {
		der, err := decodeBase64KeyString(pemString)
		if err != nil {
			return nil, errors.New("invalid private key format (expected PEM or base64 DER)")
		}

		if k, err := x509.ParsePKCS1PrivateKey(der); err == nil {
			return k, nil
		}
		if k, err := x509.ParsePKCS8PrivateKey(der); err == nil {
			priv, ok := k.(*rsa.PrivateKey)
			if !ok {
				return nil, errors.New("not an RSA private key")
			}
			return priv, nil
		}
		return nil, errors.New("invalid private key DER")
	}

	switch block.Type {
	case "RSA PRIVATE KEY":
		return x509.ParsePKCS1PrivateKey(block.Bytes)
	case "PRIVATE KEY":
		k, err := x509.ParsePKCS8PrivateKey(block.Bytes)
		if err != nil {
			return nil, err
		}
		priv, ok := k.(*rsa.PrivateKey)
		if !ok {
			return nil, errors.New("not an RSA private key")
		}
		return priv, nil
	default:
		return nil, fmt.Errorf("unsupported PEM block type %q", block.Type)
	}
}

func parseRSAPublicKeyPEM(pemString string) (*rsa.PublicKey, error) {
	block, _ := pem.Decode([]byte(pemString))
	if block == nil {
		der, err := decodeBase64KeyString(pemString)
		if err != nil {
			return nil, errors.New("invalid public key format (expected PEM or base64 DER)")
		}

		if k, err := x509.ParsePKIXPublicKey(der); err == nil {
			pub, ok := k.(*rsa.PublicKey)
			if !ok {
				return nil, errors.New("not an RSA public key")
			}
			return pub, nil
		}
		if k, err := x509.ParsePKCS1PublicKey(der); err == nil {
			return k, nil
		}
		return nil, errors.New("invalid public key DER")
	}

	switch block.Type {
	case "PUBLIC KEY":
		k, err := x509.ParsePKIXPublicKey(block.Bytes)
		if err != nil {
			return nil, err
		}
		pub, ok := k.(*rsa.PublicKey)
		if !ok {
			return nil, errors.New("not an RSA public key")
		}
		return pub, nil
	case "RSA PUBLIC KEY":
		return x509.ParsePKCS1PublicKey(block.Bytes)
	default:
		return nil, fmt.Errorf("unsupported PEM block type %q", block.Type)
	}
}

func decodeBase64KeyString(v string) ([]byte, error) {
	// Accept "raw" base64 strings from Alipay console (no PEM headers).
	// Remove whitespace/newlines to maximize compatibility.
	compact := strings.Map(func(r rune) rune {
		switch r {
		case ' ', '\t', '\n', '\r':
			return -1
		default:
			return r
		}
	}, strings.TrimSpace(v))

	if compact == "" {
		return nil, errors.New("empty key")
	}
	if b, err := base64.StdEncoding.DecodeString(compact); err == nil {
		return b, nil
	}
	return base64.RawStdEncoding.DecodeString(compact)
}

func alipaySignRSA2(privateKey *rsa.PrivateKey, baseString string) (string, error) {
	sum := sha256.Sum256([]byte(baseString))
	sig, err := rsa.SignPKCS1v15(rand.Reader, privateKey, crypto.SHA256, sum[:])
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(sig), nil
}

func alipayVerifyRSA2(publicKey *rsa.PublicKey, baseString string, signatureBase64 string) bool {
	sig, err := base64.StdEncoding.DecodeString(signatureBase64)
	if err != nil {
		return false
	}
	sum := sha256.Sum256([]byte(baseString))
	return rsa.VerifyPKCS1v15(publicKey, crypto.SHA256, sum[:], sig) == nil
}

func alipayCanonicalStringFromValues(values url.Values, excludeKeys map[string]bool) string {
	keys := make([]string, 0, len(values))
	for k := range values {
		if excludeKeys != nil && excludeKeys[k] {
			continue
		}
		if strings.TrimSpace(k) == "" {
			continue
		}
		if strings.TrimSpace(values.Get(k)) == "" {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var sb strings.Builder
	for i, k := range keys {
		if i > 0 {
			sb.WriteByte('&')
		}
		sb.WriteString(k)
		sb.WriteByte('=')
		sb.WriteString(values.Get(k))
	}
	return sb.String()
}

func alipayCanonicalStringFromMap(params map[string]string, excludeKeys map[string]bool) string {
	keys := make([]string, 0, len(params))
	for k := range params {
		if excludeKeys != nil && excludeKeys[k] {
			continue
		}
		if strings.TrimSpace(k) == "" {
			continue
		}
		if strings.TrimSpace(params[k]) == "" {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var sb strings.Builder
	for i, k := range keys {
		if i > 0 {
			sb.WriteByte('&')
		}
		sb.WriteString(k)
		sb.WriteByte('=')
		sb.WriteString(params[k])
	}
	return sb.String()
}

func alipayBuildGatewayURL(gatewayURL string, params map[string]string) (string, error) {
	gatewayURL = strings.TrimSpace(gatewayURL)
	if gatewayURL == "" {
		return "", errors.New("gateway_url is empty")
	}
	u, err := url.Parse(gatewayURL)
	if err != nil {
		return "", fmt.Errorf("parse gateway_url: %w", err)
	}

	q := u.Query()
	keys := make([]string, 0, len(params))
	for k := range params {
		if strings.TrimSpace(k) == "" {
			continue
		}
		if strings.TrimSpace(params[k]) == "" {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		q.Set(k, params[k])
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}

func alipayFormatTimestamp(t time.Time) string {
	return t.Format(alipayTimestampLayout)
}
