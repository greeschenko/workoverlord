package domain

// AITier identifies where an AI model runs. Privacy-scoped context assembly
// prunes notes by how much the user trusts each tier with their content: a
// cloud tier travels to a vendor, a local tier never leaves the machine.
type AITier string

const (
	// AITierLocal is an on-device model.
	AITierLocal AITier = "local"
	// AITierCloud is a vendor-hosted model.
	AITierCloud AITier = "cloud"
)

// Valid reports whether t is a known AI tier.
func (t AITier) Valid() bool { return t == AITierLocal || t == AITierCloud }

// AllowsAI reports whether a note carrying this scope may be included in a
// prompt sent to the given AI tier. The rule is fail-closed: only scopes that
// explicitly permit a tier pass, and any unknown scope is treated as "no AI at
// all".
//
//	public          → any tier (local and cloud)
//	local-ai        → local only
//	cloud-forbidden → no AI tier
func (p PrivacyScope) AllowsAI(tier AITier) bool {
	switch p {
	case PrivacyPublic:
		return true
	case PrivacyLocalAI:
		return tier == AITierLocal
	default:
		return false
	}
}
