package auth

import (
	"github.com/golang-jwt/jwt/v5"
	"testing"
	"time"
)

func TestTokenVersionRoundTrip(t *testing.T) {
	token, err := GenerateToken("member", "talent", "test-secret", 3)
	if err != nil {
		t.Fatal(err)
	}
	claims, err := ParseToken(token, "test-secret")
	if err != nil || claims.TokenVersion != 3 || claims.UserID != "member" {
		t.Fatalf("invalid roundtrip: %#v %v", claims, err)
	}
	if _, err = ParseToken(token, "wrong-secret"); err == nil {
		t.Fatal("accepted wrong secret")
	}
}
func TestRejectsUnexpectedAlgorithmAndMissingExpiry(t *testing.T) {
	for _, method := range []jwt.SigningMethod{jwt.SigningMethodHS256, jwt.SigningMethodHS384} {
		token, _ := jwt.NewWithClaims(method, Claims{UserID: "member"}).SignedString([]byte("test-secret"))
		if _, err := ParseToken(token, "test-secret"); err == nil {
			t.Fatal("accepted token without expiry or with wrong algorithm")
		}
	}
}
func TestRejectsExpiredToken(t *testing.T) {
	token, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, Claims{UserID: "member", RegisteredClaims: jwt.RegisteredClaims{ExpiresAt: jwt.NewNumericDate(time.Now().Add(-time.Hour))}}).SignedString([]byte("test-secret"))
	if _, err := ParseToken(token, "test-secret"); err == nil {
		t.Fatal("accepted expired token")
	}
}
