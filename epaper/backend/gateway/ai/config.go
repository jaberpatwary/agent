// Package ai is the e-paper's door to the AI models (Gemini, then Groq,
// Cohere, Cloudflare in turn, skipping any that is busy or out of quota):
// the AI night editor asks it. It is the portal's AI gateway, kept here so
// the e-paper runs on its own.
package ai

import (
	"os"
	"strings"
	"time"
)

// Config is the AI providers' keys and models (the same settings as the
// portal's: GEMINI_API_KEY, GROQ_API_KEY, COHERE_API_KEY, ...).
type Config struct {
	GroqAPIKey            string
	GeminiAPIKey          string
	GeminiModel           string
	CohereAPIKey          string
	CohereModel           string
	GeminiFallbackModel   string // second Gemini model tried when the first is busy
	GatewayGroqWriteModel string // larger Groq model
	GatewayGroqCheckModel string // cheaper Groq model
	CloudflareAPIToken    string
	CloudflareAccountID   string // Workers AI is used only when this is set
	CloudflareModel       string
	// Extra models tried in order when the main ones are out of quota.
	GeminiExtraModels []string // after GeminiModel, before GeminiFallbackModel
	GroqExtraModels   []string // after GatewayGroqWriteModel
}

// ConfigFromEnv reads the settings from the environment, with the
// portal's defaults.
func ConfigFromEnv() *Config {
	return &Config{
		GroqAPIKey:            os.Getenv("GROQ_API_KEY"),
		GeminiAPIKey:          os.Getenv("GEMINI_API_KEY"),
		GeminiModel:           env("GEMINI_MODEL", "gemini-3.8-flash"),
		CohereAPIKey:          os.Getenv("COHERE_API_KEY"),
		CohereModel:           env("COHERE_MODEL", "command-a-03-2025"),
		GeminiFallbackModel:   env("GEMINI_FALLBACK_MODEL", "gemini-3.1-flash-lite"),
		GatewayGroqWriteModel: env("N8N_GROQ_MODEL", "openai/gpt-oss-120b"),
		GatewayGroqCheckModel: env("N8N_CHECK_MODEL", "openai/gpt-oss-20b"),
		CloudflareAPIToken:    os.Getenv("CLOUDFLARE_API_TOKEN"),
		CloudflareAccountID:   os.Getenv("CLOUDFLARE_ACCOUNT_ID"),
		CloudflareModel:       env("CLOUDFLARE_MODEL", "@cf/openai/gpt-oss-120b"),
		GeminiExtraModels:     envList("GEMINI_EXTRA_MODELS"),
		GroqExtraModels:       envList("GROQ_EXTRA_MODELS"),
	}
}

func env(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func envList(key string) []string {
	var out []string
	for _, s := range strings.Split(os.Getenv(key), ",") {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// GeminiChain is every Gemini model to try, best first.
func (c *Config) GeminiChain() []string {
	return uniqueNonEmpty(append(append([]string{c.GeminiModel}, c.GeminiExtraModels...), c.GeminiFallbackModel))
}

// GroqChain is every Groq model to try, best first.
func (c *Config) GroqChain() []string {
	return uniqueNonEmpty(append([]string{c.GatewayGroqWriteModel}, c.GroqExtraModels...))
}

func uniqueNonEmpty(list []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(list))
	for _, s := range list {
		if s = strings.TrimSpace(s); s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

// Result is one model's answer (or its error).
type Result struct {
	Provider   string
	Model      string
	Text       string
	TokensUsed int
	Duration   time.Duration
	Err        error
}
