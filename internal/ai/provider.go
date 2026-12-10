package ai

import (
	"fmt"
	"strings"
	"time"

	"workoverlord/internal/domain"
	"workoverlord/internal/repository"
)

// FromConfig builds the configured provider. Unknown providers, an invalid
// tier, or a cloud provider without an API key are configuration errors; the
// caller decides whether to fail startup or continue with AI disabled.
func FromConfig(
	provider, tier, ollamaURL, ollamaModel,
	openaiURL, openaiModel, openaiKey string,
	timeout time.Duration,
) (repository.AIClient, error) {
	name := strings.ToLower(strings.TrimSpace(provider))
	if name == "" || name == "none" {
		return nil, nil
	}

	var requested domain.AITier
	if strings.TrimSpace(tier) != "" {
		requested = domain.AITier(strings.ToLower(strings.TrimSpace(tier)))
		if !requested.Valid() {
			return nil, fmt.Errorf("invalid AI_TIER %q (want local or cloud)", tier)
		}
	}
	tierOr := func(fallback domain.AITier) domain.AITier {
		if requested.Valid() {
			return requested
		}
		return fallback
	}

	switch name {
	case "stub":
		return NewStub(tierOr(domain.AITierLocal)), nil
	case "ollama":
		return NewOllama(ollamaURL, ollamaModel, tierOr(domain.AITierLocal), timeout), nil
	case "openai":
		if strings.TrimSpace(openaiKey) == "" {
			return nil, fmt.Errorf("AI_PROVIDER=openai requires OPENAI_API_KEY")
		}
		return NewOpenAI(openaiURL, openaiModel, openaiKey, tierOr(domain.AITierCloud), timeout), nil
	default:
		return nil, fmt.Errorf("unknown AI_PROVIDER %q (want ollama, openai, stub or none)", provider)
	}
}
