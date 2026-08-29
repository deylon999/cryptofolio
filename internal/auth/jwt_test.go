package auth

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

const secret = "test-secret-that-is-long-enough"

func TestTokenRoundTrip(t *testing.T) {
	issuer := NewIssuer(secret, time.Hour)
	want := uuid.New()

	token, expires, err := issuer.Sign(want, time.Now())
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	if time.Until(expires) < 59*time.Minute {
		t.Errorf("expiry is %s away, want about an hour", time.Until(expires))
	}
	got, err := issuer.UserID(token)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestTokenSignedWithAnotherSecretIsRejected(t *testing.T) {
	token, _, err := NewIssuer("a-completely-different-secret", time.Hour).Sign(uuid.New(), time.Now())
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	if _, err := NewIssuer(secret, time.Hour).UserID(token); err == nil {
		t.Fatal("a token from another issuer was accepted")
	}
}

func TestExpiredTokenIsRejected(t *testing.T) {
	issuer := NewIssuer(secret, time.Hour)
	token, _, err := issuer.Sign(uuid.New(), time.Now().Add(-2*time.Hour))
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	if _, err := issuer.UserID(token); err == nil {
		t.Fatal("an expired token was accepted")
	}
}

// классика: выкинуть подпись, поставить alg=none и понадеяться, что сервер
// поверит заголовку на слово
func TestUnsignedTokenIsRejected(t *testing.T) {
	forged, err := jwt.NewWithClaims(jwt.SigningMethodNone, jwt.RegisteredClaims{
		Subject:   uuid.NewString(),
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
	}).SignedString(jwt.UnsafeAllowNoneSignatureType)
	if err != nil {
		t.Fatalf("forge: %v", err)
	}
	if _, err := NewIssuer(secret, time.Hour).UserID(forged); err == nil {
		t.Fatal("an unsigned token was accepted")
	}
}

func TestGarbageTokenIsRejected(t *testing.T) {
	issuer := NewIssuer(secret, time.Hour)
	for _, raw := range []string{"", "not.a.token", "Bearer something", "a.b.c"} {
		if _, err := issuer.UserID(raw); err == nil {
			t.Errorf("%q was accepted as a token", raw)
		}
	}
}
