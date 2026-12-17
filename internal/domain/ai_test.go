package domain

import "testing"

// TestPrivacyScopeAllowsAI locks the privacy × tier matrix. The rule is
// fail-closed: only scopes that explicitly permit a tier pass, and any
// unknown scope is treated as "no AI at all".
func TestPrivacyScopeAllowsAI(t *testing.T) {
	cases := []struct {
		name  string
		scope PrivacyScope
		tier  AITier
		allow bool
	}{
		{"public sees local", PrivacyPublic, AITierLocal, true},
		{"public sees cloud", PrivacyPublic, AITierCloud, true},
		{"local-ai sees local", PrivacyLocalAI, AITierLocal, true},
		{"local-ai is cloud-forbidden", PrivacyLocalAI, AITierCloud, false},
		{"cloud-forbidden sees local", PrivacyCloudForbidden, AITierLocal, false},
		{"cloud-forbidden sees cloud", PrivacyCloudForbidden, AITierCloud, false},
		{"unknown scope fails closed", PrivacyScope("bogus"), AITierLocal, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.scope.AllowsAI(tc.tier); got != tc.allow {
				t.Fatalf("AllowsAI(%s) = %v, want %v", tc.tier, got, tc.allow)
			}
		})
	}
}
