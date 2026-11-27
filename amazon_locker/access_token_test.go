package main

import (
	"testing"
	"time"
)

func TestAccessTokenNotExpiredBeforeExpiry(t *testing.T) {
	restore := freezeClock(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	defer restore()

	compartment := NewCompartment("M1", Medium)
	token := NewAccessToken("123456", timeNow().Add(AccessTokenTTL), compartment)

	if token.IsExpired() {
		t.Error("a freshly issued token should not be expired")
	}
}

func TestAccessTokenExpiresAfterTTL(t *testing.T) {
	restore := freezeClock(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	defer restore()

	compartment := NewCompartment("M1", Medium)
	token := NewAccessToken("123456", timeNow().Add(AccessTokenTTL), compartment)

	advanceClock(AccessTokenTTL + time.Second)

	if !token.IsExpired() {
		t.Error("a token should be expired once its TTL has elapsed")
	}
}

func TestAccessTokenGetters(t *testing.T) {
	compartment := NewCompartment("M1", Medium)
	expiresAt := time.Now().Add(AccessTokenTTL)
	token := NewAccessToken("654321", expiresAt, compartment)

	if token.Code() != "654321" {
		t.Errorf("expected code %q, got %q", "654321", token.Code())
	}
	if token.Compartment() != compartment {
		t.Error("expected Compartment() to return the same compartment instance")
	}
	if !token.ExpiresAt().Equal(expiresAt) {
		t.Errorf("expected expiry %v, got %v", expiresAt, token.ExpiresAt())
	}
}
