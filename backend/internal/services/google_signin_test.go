package services

import "testing"

func TestGoogleSignInAllowsOnlyVerifiedConfiguredGoogleIdentity(t *testing.T) {
	for _, tc := range []struct {
		name, email string
		identity    googleSignInIdentity
		allowed     bool
	}{
		{"gmail", "demo@gmail.com", googleSignInIdentity{"id", "demo@gmail.com", true, ""}, true},
		{"workspace", "demo@example.com", googleSignInIdentity{"id", "demo@example.com", true, "example.com"}, true},
		{"external email", "demo@example.com", googleSignInIdentity{"id", "demo@example.com", true, ""}, false},
		{"unverified", "demo@gmail.com", googleSignInIdentity{"id", "demo@gmail.com", false, ""}, false},
		{"wrong account", "demo@gmail.com", googleSignInIdentity{"id", "other@gmail.com", true, ""}, false},
		{"missing subject", "demo@gmail.com", googleSignInIdentity{"", "demo@gmail.com", true, ""}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			signIn := GoogleSignIn{allowedEmail: tc.email}
			if got := signIn.permits(tc.identity); got != tc.allowed {
				t.Fatalf("allowed = %t, want %t", got, tc.allowed)
			}
		})
	}
}
