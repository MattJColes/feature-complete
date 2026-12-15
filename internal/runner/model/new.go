package model

import (
	"context"
	"fmt"

	"github.com/MattJColes/feature-complete/internal/contract"
)

// New builds the client for the run's model choice. env is os.Getenv in
// fc-runner. Gemini on Vertex is not in the MVP: vertex serves Claude.
func New(ctx context.Context, choice contract.ModelChoice, env func(string) string) (Client, error) {
	p := Provider(choice.Provider)
	auth, err := ResolveCredentials(p, choice.APIBase, env)
	if err != nil {
		return nil, err
	}
	switch p {
	case ProviderAnthropic:
		return NewAnthropic(auth.APIKey, auth.APIBase), nil
	case ProviderBedrock:
		return NewBedrock(ctx)
	case ProviderVertex:
		return NewVertex(ctx, auth.Region, auth.Project)
	case ProviderAzure:
		return NewAzure(auth)
	case ProviderOpenAI, ProviderOpenRouter, ProviderZAI, ProviderOllama, ProviderOpenAICompatible:
		return NewOpenAI(p, auth.APIKey, auth.APIBase)
	default:
		// ResolveCredentials refuses unknown providers first.
		return nil, fmt.Errorf("model provider %q is not a supported provider", p)
	}
}
