package auth

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

func newTestKeyManager(t *testing.T) (*KeyManager, ed25519.PrivateKey, string) {
	t.Helper()

	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("GenerateKey failed: %v", err)
	}
	der, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		t.Fatalf("MarshalPKIXPublicKey failed: %v", err)
	}
	pubB64 := base64.StdEncoding.EncodeToString(der)
	keyID, err := computeKeyID(pubB64)
	if err != nil {
		t.Fatalf("computeKeyID failed: %v", err)
	}

	km := &KeyManager{
		keyRingPath:   t.TempDir() + "/public_keys.json",
		principalPath: t.TempDir() + "/authorized_principal.json",
	}
	if _, err := km.SetPublicKey(pubB64); err != nil {
		t.Fatalf("SetPublicKey failed: %v", err)
	}
	return km, priv, keyID
}

func signTestRequest(t *testing.T, method, target string, body []byte, priv ed25519.PrivateKey, keyID string, ts time.Time, nonce string) *http.Request {
	t.Helper()

	req := httptest.NewRequest(method, target, bytes.NewReader(body))
	timestamp := strconv.FormatInt(ts.UnixMilli(), 10)
	sum := sha256.Sum256(body)
	bodyHash := hex.EncodeToString(sum[:])

	canonical, err := buildCanonicalRequestV2(req, timestamp, nonce, keyID, bodyHash)
	if err != nil {
		t.Fatalf("buildCanonicalRequestV2 failed: %v", err)
	}
	sig := base64.StdEncoding.EncodeToString(ed25519.Sign(priv, []byte(canonical)))

	req.Header.Set("X-Auth-Version", authVersionV2)
	req.Header.Set("X-Timestamp", timestamp)
	req.Header.Set("X-Key-Id", keyID)
	req.Header.Set("X-Nonce", nonce)
	req.Header.Set("X-Content-SHA256", bodyHash)
	req.Header.Set("X-Signature", sig)
	return req
}

func TestAuthenticateV2ValidAndReplay(t *testing.T) {
	km, priv, keyID := newTestKeyManager(t)
	now := time.Now()
	nonce := "nonce-valid-and-replay-" + strconv.FormatInt(now.UnixNano(), 10)

	req1 := signTestRequest(t, http.MethodPost, "/core/start?b=2&a=1", []byte(`{"ok":true}`), priv, keyID, now, nonce)
	rec1 := httptest.NewRecorder()
	if err := authenticateV2(rec1, req1, km); err != nil {
		t.Fatalf("expected valid request to pass, got error: %v", err)
	}

	req2 := signTestRequest(t, http.MethodPost, "/core/start?b=2&a=1", []byte(`{"ok":true}`), priv, keyID, now, nonce)
	rec2 := httptest.NewRecorder()
	err := authenticateV2(rec2, req2, km)
	if err == nil {
		t.Fatal("expected replayed request to fail")
	}
}

func TestAuthenticateV2ExpiredTimestamp(t *testing.T) {
	km, priv, keyID := newTestKeyManager(t)
	expired := time.Now().Add(-(maxTimestampDriftV2 + 5*time.Second))
	req := signTestRequest(t, http.MethodGet, "/test", nil, priv, keyID, expired, "nonce-expired")
	rec := httptest.NewRecorder()
	if err := authenticateV2(rec, req, km); err == nil {
		t.Fatal("expected expired timestamp to fail")
	}
}

func TestAuthenticateV2RejectsOversizedBody(t *testing.T) {
	km, priv, keyID := newTestKeyManager(t)
	oversized := bytes.Repeat([]byte("a"), maxAuthRequestBodyBytes+1)
	req := signTestRequest(t, http.MethodPost, "/core/profile", oversized, priv, keyID, time.Now(), "nonce-oversized")
	rec := httptest.NewRecorder()
	err := authenticateV2(rec, req, km)
	if err == nil {
		t.Fatal("expected oversized body to fail")
	}
	if err.Error() != "请求体过大" {
		t.Fatalf("unexpected error for oversized body: %v", err)
	}
}
