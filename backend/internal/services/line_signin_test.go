package services

import (
	"testing"
	"time"
)

func TestLineSignInAcceptsVerifiedSubjects(t *testing.T) {
	now := time.Unix(100, 0)
	service := LineSignIn{channelID: "123456"}
	verified := lineSignInIdentity{
		Issuer: lineLoginIssuer, Subject: "U1234567890abcdef1234567890abcdef", Audience: service.channelID,
		Nonce: "expected", Expires: now.Unix() + 60,
	}
	if !service.permits(verified, "expected", now) {
		t.Fatal("verified LINE identity was rejected")
	}
	another := verified
	another.Subject = "U00000000000000000000000000000000"
	if !service.permits(another, "expected", now) {
		t.Fatal("a second verified LINE account was rejected")
	}
	for name, modify := range map[string]func(*lineSignInIdentity){
		"user":    func(identity *lineSignInIdentity) { identity.Subject = "invalid" },
		"channel": func(identity *lineSignInIdentity) { identity.Audience = "654321" },
		"issuer":  func(identity *lineSignInIdentity) { identity.Issuer = "https://example.invalid" },
		"nonce":   func(identity *lineSignInIdentity) { identity.Nonce = "another" },
		"expiry":  func(identity *lineSignInIdentity) { identity.Expires = now.Unix() },
	} {
		t.Run(name, func(t *testing.T) {
			identity := verified
			modify(&identity)
			if service.permits(identity, "expected", now) {
				t.Fatal("unexpected identity was accepted")
			}
		})
	}
}
