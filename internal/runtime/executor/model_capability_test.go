package executor

import (
	"encoding/json"
	"io"
	"net/http"
	"testing"

	"github.com/tidwall/gjson"

	"github.com/nguyenha935/kiro-cpa-plugin/internal/modelcapabilities"
	cliproxyauth "github.com/router-for-me/CLIProxyAPI/v7/sdk/cliproxy/auth"
	cliproxyexecutor "github.com/router-for-me/CLIProxyAPI/v7/sdk/cliproxy/executor"
	sdktranslator "github.com/router-for-me/CLIProxyAPI/v7/sdk/translator"
)

func TestMapModelToKiroNeverSubstitutesAnotherModel(t *testing.T) {
	executor := NewKiroExecutor(nil)
	tests := map[string]string{
		"claude-opus-5(max)": "claude-opus-5",
		"gpt-5.6-sol":        "gpt-5.6-sol",
		"future-model":       "future-model",
		"kiro/future-model":  "future-model",
	}
	for input, want := range tests {
		if got := executor.mapModelToKiro(input); got != want {
			t.Errorf("mapModelToKiro(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestPrepareModelCapabilityAllowsClientMaxTokens(t *testing.T) {
	auth := &cliproxyauth.Auth{ID: "auth-max-tokens-test"}
	modelcapabilities.ReplaceForAuth(auth.ID, []modelcapabilities.Capability{{
		ModelID: "claude-opus-5", SupportsMaxTokens: true,
		MinimumOutputTokens: 1024, MaximumOutputTokens: 128000,
	}})
	opts := cliproxyexecutor.Options{
		SourceFormat:    sdktranslator.FromString("openai-response"),
		OriginalRequest: []byte(`{"max_output_tokens":512}`),
	}
	if err := prepareModelCapability(auth, "claude-opus-5", nil, &opts); err != nil {
		t.Fatalf("client max_output_tokens was rejected by plugin: %v", err)
	}
}

func TestPrepareModelCapabilityClampsUnsupportedEffort(t *testing.T) {
	auth := &cliproxyauth.Auth{ID: "auth-capability-test"}
	modelcapabilities.ReplaceForAuth(auth.ID, []modelcapabilities.Capability{{
		ModelID: "claude-opus-5", EffortPath: modelcapabilities.EffortPathOutputConfig,
		EffortLevels: []string{"low", "high"},
	}})
	opts := cliproxyexecutor.Options{Metadata: map[string]any{cliproxyexecutor.ReasoningEffortMetadataKey: "max"}}
	if err := prepareModelCapability(auth, "claude-opus-5", nil, &opts); err != nil {
		t.Fatalf("an effort above the schema's range was rejected instead of clamped: %v", err)
	}
	if got := opts.Metadata[cliproxyexecutor.ReasoningEffortMetadataKey]; got != "high" {
		t.Fatalf("effort = %#v, want the highest declared level high", got)
	}
}

// Claude Code sends thinking:{type:"enabled"} without a budget, which CPA
// reports as effort "auto". A model without an effort schema (on 2026-10-25,
// claude-haiku-4.5 and claude-sonnet-4.5 among the nine Builder ID models) must
// degrade to "no effort field" rather than fail the request.
func TestPrepareModelCapabilityNeverRejectsOverEffort(t *testing.T) {
	withSchema := &cliproxyauth.Auth{ID: "auth-auto-effort"}
	modelcapabilities.ReplaceForAuth(withSchema.ID, []modelcapabilities.Capability{{
		ModelID: "claude-opus-5", EffortPath: modelcapabilities.EffortPathOutputConfig,
		EffortLevels: []string{"low", "medium", "high"}, DefaultEffort: "medium",
	}})
	withoutSchema := &cliproxyauth.Auth{ID: "auth-no-schema"}
	modelcapabilities.ReplaceForAuth(withoutSchema.ID, []modelcapabilities.Capability{{ModelID: "claude-opus-5"}})
	unknownAccount := &cliproxyauth.Auth{ID: "auth-never-discovered"}

	for _, test := range []struct {
		name      string
		auth      *cliproxyauth.Auth
		requested string
		want      any
	}{
		{"auto uses the schema default", withSchema, "auto", "medium"},
		{"auto without a schema omits the field", withoutSchema, "auto", nil},
		{"auto on an undiscovered account omits the field", unknownAccount, "auto", nil},
		{"level without a schema omits the field", withoutSchema, "high", nil},
		{"level on an undiscovered account omits the field", unknownAccount, "high", nil},
		{"disabled without a schema omits the field", withoutSchema, "none", nil},
		{"garbage is dropped", withSchema, "turbo", nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			opts := cliproxyexecutor.Options{Metadata: map[string]any{cliproxyexecutor.ReasoningEffortMetadataKey: test.requested}}
			if err := prepareModelCapability(test.auth, "claude-opus-5", nil, &opts); err != nil {
				t.Fatalf("request rejected over reasoning effort: %v", err)
			}
			got, exists := opts.Metadata[cliproxyexecutor.ReasoningEffortMetadataKey]
			if test.want == nil && exists {
				t.Fatalf("effort metadata = %#v, want it omitted", got)
			}
			if test.want != nil && got != test.want {
				t.Fatalf("effort metadata = %#v, want %#v", got, test.want)
			}
		})
	}
}

func TestPrepareModelCapabilityTreatsDisabledAsNoEffort(t *testing.T) {
	auth := &cliproxyauth.Auth{ID: "auth-disabled-thinking"}
	modelcapabilities.ReplaceForAuth(auth.ID, []modelcapabilities.Capability{{
		ModelID: "claude-opus-5", EffortPath: modelcapabilities.EffortPathOutputConfig,
		EffortLevels: []string{"low", "medium", "high"},
	}})
	opts := cliproxyexecutor.Options{Metadata: map[string]any{cliproxyexecutor.ReasoningEffortMetadataKey: "none"}}
	if err := prepareModelCapability(auth, "claude-opus-5", nil, &opts); err != nil {
		t.Fatalf("disabled thinking was rejected: %v", err)
	}
	if _, exists := opts.Metadata[cliproxyexecutor.ReasoningEffortMetadataKey]; exists {
		t.Fatal("disabled thinking should omit the effort metadata")
	}
}

func TestIdentityCenterProfileIsSentUpstream(t *testing.T) {
	const profile = "arn:aws:codewhisperer:us-east-1:123456789012:profile/test"
	auth := &cliproxyauth.Auth{Metadata: map[string]any{"auth_method": "idc"}}
	if got := effectiveGenerateProfileARN(auth, profile); got != profile {
		t.Fatalf("profile ARN = %q, want %q", got, profile)
	}
}

// generateAssistantResponse rejects an empty profileArn, so a Builder ID or
// social credential without a profile of its own is sent with the public
// profile the Kiro clients use for that login type. A stored profile always
// wins, API-key credentials never carry one, and no other type gets one
// invented for it.
func TestGenerateProfileContractMatchesCredentialType(t *testing.T) {
	const accountProfile = "arn:aws:codewhisperer:eu-west-1:123456789012:profile/account"
	tests := []struct {
		method   string
		stored   string
		expected string
	}{
		{method: "builder-id", expected: kiroBuilderIDProfileARN},
		{method: "Builder-ID", expected: kiroBuilderIDProfileARN},
		{method: "builder-id", stored: accountProfile, expected: accountProfile},
		{method: "social", expected: kiroSocialProfileARN},
		{method: "social", stored: accountProfile, expected: accountProfile},
		{method: "idc", expected: ""},
		{method: "idc", stored: accountProfile, expected: accountProfile},
		{method: "external_idp", stored: accountProfile, expected: accountProfile},
		{method: "imported", stored: accountProfile, expected: accountProfile},
		{method: "api_key", expected: ""},
		{method: "api_key", stored: accountProfile, expected: ""},
	}
	for _, test := range tests {
		t.Run(test.method+"/"+test.stored, func(t *testing.T) {
			auth := &cliproxyauth.Auth{Metadata: map[string]any{"access_token": "token", "auth_method": test.method, "profile_arn": test.stored}}
			if got := effectiveGenerateProfileARN(auth, test.stored); got != test.expected {
				t.Fatalf("generate profile = %q, want %q", got, test.expected)
			}
			token, profile := kiroRuntimeCredentials(auth)
			if token != "token" || profile != test.expected {
				t.Fatalf("runtime credentials = %q/%q, want token/%q", token, profile, test.expected)
			}
		})
	}
}

func TestNormalizeKiroPayloadDropsMaxTokensWhenSchemaOmitsIt(t *testing.T) {
	payload := []byte(`{"additionalModelRequestFields":{"max_tokens":64,"output_config":{"effort":"high"}}}`)
	observed := modelcapabilities.Capability{ModelID: "m", SchemaObserved: true}
	updated := normalizeKiroPayloadMaxTokens(payload, observed)
	var root map[string]any
	if err := json.Unmarshal(updated, &root); err != nil {
		t.Fatal(err)
	}
	fields, _ := root["additionalModelRequestFields"].(map[string]any)
	if _, exists := fields["max_tokens"]; exists {
		t.Fatalf("max_tokens survived an observed schema without it: %s", updated)
	}
	if _, exists := fields["output_config"]; !exists {
		t.Fatalf("the effort field was collateral damage: %s", updated)
	}
}

func TestNormalizeKiroPayloadRemovesTheContainerWhenNoSchemaWasObserved(t *testing.T) {
	// Kiro answers a budget on a schema-less model with HTTP 400
	// "additionalModelRequestFields is not supported for this model", and answers
	// the resulting empty object with the same error, so both have to go.
	payload := []byte(`{"conversationState":{},"additionalModelRequestFields":{"max_tokens":64}}`)
	updated := normalizeKiroPayloadMaxTokens(payload, modelcapabilities.Capability{ModelID: "m"})
	var root map[string]any
	if err := json.Unmarshal(updated, &root); err != nil {
		t.Fatal(err)
	}
	if _, exists := root["additionalModelRequestFields"]; exists {
		t.Fatalf("additionalModelRequestFields survived a schema-less model: %s", updated)
	}
	if _, exists := root["conversationState"]; !exists {
		t.Fatalf("the conversation was collateral damage: %s", updated)
	}
}

func TestNormalizeKiroPayloadRemovesAnAlreadyEmptyContainer(t *testing.T) {
	payload := []byte(`{"conversationState":{},"additionalModelRequestFields":{}}`)
	updated := normalizeKiroPayloadMaxTokens(payload, modelcapabilities.Capability{ModelID: "m", SupportsMaxTokens: true})
	var root map[string]any
	if err := json.Unmarshal(updated, &root); err != nil {
		t.Fatal(err)
	}
	if _, exists := root["additionalModelRequestFields"]; exists {
		t.Fatalf("an empty container survived: %s", updated)
	}
}

func TestNormalizeKiroPayloadKeepsAcceptedBudgetsAndSiblings(t *testing.T) {
	payload := []byte(`{"additionalModelRequestFields":{"max_tokens":64,"output_config":{"effort":"high"}}}`)
	capability := modelcapabilities.Capability{ModelID: "m", SchemaObserved: true, SupportsMaxTokens: true, MinimumOutputTokens: 1024, MaximumOutputTokens: 128000}
	updated := normalizeKiroPayloadMaxTokens(payload, capability)
	var root map[string]any
	if err := json.Unmarshal(updated, &root); err != nil {
		t.Fatal(err)
	}
	fields, _ := root["additionalModelRequestFields"].(map[string]any)
	if fields["max_tokens"] != float64(1024) {
		t.Fatalf("max_tokens = %#v, want 1024", fields["max_tokens"])
	}
	if _, exists := fields["output_config"]; !exists {
		t.Fatalf("the effort field was collateral damage: %s", updated)
	}
}

func TestNormalizeKiroPayloadDropsAnUnusableBudget(t *testing.T) {
	// A zero or non-numeric budget cannot satisfy the schema minimum, so it is
	// removed rather than forwarded as-is.
	for _, body := range []string{
		`{"additionalModelRequestFields":{"max_tokens":0,"output_config":{"effort":"high"}}}`,
		`{"additionalModelRequestFields":{"max_tokens":"4096","output_config":{"effort":"high"}}}`,
	} {
		capability := modelcapabilities.Capability{ModelID: "m", SchemaObserved: true, SupportsMaxTokens: true, MinimumOutputTokens: 1024}
		updated := normalizeKiroPayloadMaxTokens([]byte(body), capability)
		var root map[string]any
		if err := json.Unmarshal(updated, &root); err != nil {
			t.Fatal(err)
		}
		fields, _ := root["additionalModelRequestFields"].(map[string]any)
		if _, exists := fields["max_tokens"]; exists {
			t.Fatalf("an unusable budget survived: %s", updated)
		}
		if _, exists := fields["output_config"]; !exists {
			t.Fatalf("the effort field was collateral damage: %s", updated)
		}
	}
}

// CPA before 8.0.42 leaves the effort metadata empty for an Anthropic request
// that sets output_config.effort itself, so the plugin reads it from the body.
func TestPrepareModelCapabilityReadsClaudeOutputConfigEffort(t *testing.T) {
	auth := &cliproxyauth.Auth{ID: "auth-claude-body-effort"}
	modelcapabilities.ReplaceForAuth(auth.ID, []modelcapabilities.Capability{{
		ModelID: "claude-opus-5", EffortPath: modelcapabilities.EffortPathOutputConfig,
		EffortLevels: []string{"low", "medium", "high"},
	}})
	body := []byte(`{"model":"claude-opus-5","output_config":{"effort":"high"},"messages":[]}`)
	for _, test := range []struct {
		name     string
		format   string
		body     []byte
		metadata string
		want     any
	}{
		{"claude body without metadata", "claude", body, "", "high"},
		{"claude body above the schema is clamped", "claude", []byte(`{"output_config":{"effort":"max"}}`), "", "high"},
		{"host metadata wins over the body", "claude", body, "low", "low"},
		{"claude body without an effort", "claude", []byte(`{"messages":[]}`), "", nil},
		{"other formats ignore the body", "openai", body, "", nil},
		{"responses requests ignore the body", "openai-response", body, "", nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			opts := cliproxyexecutor.Options{SourceFormat: sdktranslator.FromString(test.format), Metadata: map[string]any{}}
			if test.metadata != "" {
				opts.Metadata[cliproxyexecutor.ReasoningEffortMetadataKey] = test.metadata
			}
			if err := prepareModelCapability(auth, "claude-opus-5", test.body, &opts); err != nil {
				t.Fatal(err)
			}
			got, exists := opts.Metadata[cliproxyexecutor.ReasoningEffortMetadataKey]
			if test.want == nil && exists {
				t.Fatalf("effort metadata = %#v, want it omitted", got)
			}
			if test.want != nil && got != test.want {
				t.Fatalf("effort metadata = %#v, want %#v", got, test.want)
			}
		})
	}
}

// The effort read from an Anthropic body must reach the payload sent to Kiro
// through both entry points, not only the helper.
func TestClaudeOutputConfigEffortReachesKiro(t *testing.T) {
	var sent []byte
	stubUpstream(t, func(request *http.Request) (*http.Response, error) {
		sent, _ = io.ReadAll(request.Body)
		return upstreamStatus(http.StatusBadRequest, nil, `{"message":"stop"}`), nil
	})
	body := []byte(`{"model":"claude-opus-5","max_tokens":1024,"messages":[{"role":"user","content":"hi"}],"output_config":{"effort":"high"}}`)
	for _, stream := range []bool{false, true} {
		auth := builderIDAuth("auth-claude-effort-e2e")
		modelcapabilities.ReplaceForAuth(auth.ID, []modelcapabilities.Capability{{
			ModelID: "claude-opus-5", EffortPath: modelcapabilities.EffortPathOutputConfig,
			EffortLevels: []string{"low", "medium", "high"}, SchemaObserved: true,
		}})
		sent = nil
		request := cliproxyexecutor.Request{Model: "claude-opus-5", Payload: body, Format: sdktranslator.FromString("claude")}
		options := cliproxyexecutor.Options{Stream: stream, SourceFormat: sdktranslator.FromString("claude"), OriginalRequest: body, Metadata: map[string]any{}}
		if stream {
			_, _ = NewKiroExecutor(nil).ExecuteStream(t.Context(), auth, request, options)
		} else {
			_, _ = NewKiroExecutor(nil).Execute(t.Context(), auth, request, options)
		}
		if got := gjson.GetBytes(sent, "additionalModelRequestFields.output_config.effort").String(); got != "high" {
			t.Fatalf("stream=%v: Kiro received output_config.effort %q, want high; payload %s", stream, got, sent)
		}
	}
}

func TestMapModelToKiroStrips1MSuffixAndEffortSuffix(t *testing.T) {
	executor := NewKiroExecutor(nil)
	tests := map[string]string{
		"claude-sonnet-5.6[1m]":            "claude-sonnet-5.6",
		"claude-sonnet-5.6[1M]":            "claude-sonnet-5.6",
		"claude-sonnet-5.6[1m](high)":      "claude-sonnet-5.6",
		"claude-sonnet-5.6(high)[1m]":      "claude-sonnet-5.6",
		"kiro/claude-opus-4.5[1m](medium)": "claude-opus-4.5",
	}
	for input, want := range tests {
		if got := executor.mapModelToKiro(input); got != want {
			t.Errorf("mapModelToKiro(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestPrepareModelCapabilityReadsClaudeDirectivesBudgetsAndDisable(t *testing.T) {
	auth := &cliproxyauth.Auth{ID: "auth-claude-full-effort"}
	modelcapabilities.ReplaceForAuth(auth.ID, []modelcapabilities.Capability{{
		ModelID:       "claude-opus-5",
		EffortPath:    modelcapabilities.EffortPathOutputConfig,
		EffortLevels:  []string{"low", "medium", "high", "xhigh", "max"},
		DefaultEffort: "medium",
		ThinkingTypes: []string{"adaptive", "disabled"},
	}})

	cases := []struct {
		name     string
		format   string
		payload  string
		original string
		metadata string
		want     any
	}{
		{
			name:    "mid-conversation effort directive overrides frozen top-level output_config",
			format:  "claude",
			payload: `{"output_config":{"effort":"low"},"messages":[{"role":"user","content":"hi"},{"role":"system","content":[],"output_config":{"effort":"xhigh"}},{"role":"user","content":"think harder"}]}`,
			want:    "xhigh",
		},
		{
			name:    "claude thinking budget maps to effort",
			format:  "claude",
			payload: `{"thinking":{"type":"enabled","budget_tokens":16000},"messages":[{"role":"user","content":"hi"}]}`,
			want:    "high",
		},
		{
			name:    "claude thinking disabled maps to none when schema allows disabled",
			format:  "claude",
			payload: `{"thinking":{"type":"disabled"},"output_config":{"effort":"high"},"messages":[{"role":"user","content":"hi"}]}`,
			want:    "none",
		},
		{
			name:    "claude between_tools maps to none",
			format:  "claude",
			payload: `{"thinking":{"type":"between_tools"},"messages":[{"role":"user","content":"hi"}]}`,
			want:    "none",
		},
		{
			name:     "host auto metadata upgrades to explicit claude output_config effort",
			format:   "claude",
			payload:  `{"thinking":{"type":"adaptive"},"output_config":{"effort":"high"},"messages":[{"role":"user","content":"hi"}]}`,
			metadata: "auto",
			want:     "high",
		},
		{
			name:     "explicit host metadata still wins over claude body",
			format:   "claude",
			payload:  `{"output_config":{"effort":"high"},"messages":[{"role":"user","content":"hi"}]}`,
			metadata: "low",
			want:     "low",
		},
		{
			name:    "openai reasoning_effort body fallback",
			format:  "openai",
			payload: `{"reasoning_effort":"high","messages":[{"role":"user","content":"hi"}]}`,
			want:    "high",
		},
		{
			name:     "responses configuration_update overrides top-level reasoning effort",
			format:   "openai-response",
			payload:  `{"messages":[{"role":"user","content":"hi"}]}`,
			original: `{"reasoning":{"effort":"low"},"input":[{"type":"configuration_update","reasoning":{"effort":"max"}}]}`,
			want:     "max",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := cliproxyexecutor.Options{
				SourceFormat:    sdktranslator.FromString(tc.format),
				OriginalRequest: []byte(tc.original),
				Metadata:        map[string]any{},
			}
			if tc.metadata != "" {
				opts.Metadata[cliproxyexecutor.ReasoningEffortMetadataKey] = tc.metadata
			}
			if err := prepareModelCapability(auth, "claude-opus-5", []byte(tc.payload), &opts); err != nil {
				t.Fatal(err)
			}
			got, exists := opts.Metadata[cliproxyexecutor.ReasoningEffortMetadataKey]
			if tc.want == nil && exists {
				t.Fatalf("effort = %#v, want omitted", got)
			}
			if tc.want != nil && got != tc.want {
				t.Fatalf("effort = %#v, want %#v", got, tc.want)
			}
		})
	}
}

func TestClaudeThinkingDisabledAndModelSuffixReachKiro(t *testing.T) {
	var sent []byte
	stubUpstream(t, func(request *http.Request) (*http.Response, error) {
		sent, _ = io.ReadAll(request.Body)
		return upstreamStatus(http.StatusBadRequest, nil, `{"message":"stop"}`), nil
	})

	auth := builderIDAuth("auth-claude-disable-and-suffix")
	modelcapabilities.ReplaceForAuth(auth.ID, []modelcapabilities.Capability{{
		ModelID:        "claude-sonnet-5.6",
		EffortPath:     modelcapabilities.EffortPathOutputConfig,
		EffortLevels:   []string{"low", "medium", "high", "max"},
		ThinkingTypes:  []string{"adaptive", "disabled"},
		SchemaObserved: true,
	}})

	disabledBody := []byte(`{"model":"claude-sonnet-5.6[1m]","max_tokens":1024,"thinking":{"type":"disabled"},"messages":[{"role":"user","content":"hi"}]}`)
	_, _ = NewKiroExecutor(nil).Execute(t.Context(), auth,
		cliproxyexecutor.Request{Model: "claude-sonnet-5.6[1m]", Payload: disabledBody, Format: sdktranslator.FromString("claude")},
		cliproxyexecutor.Options{SourceFormat: sdktranslator.FromString("claude"), OriginalRequest: disabledBody, Metadata: map[string]any{}},
	)
	if got := gjson.GetBytes(sent, "additionalModelRequestFields.thinking.type").String(); got != "disabled" {
		t.Fatalf("thinking.type = %q, want disabled; payload=%s", got, sent)
	}
	if got := gjson.GetBytes(sent, "conversationState.currentMessage.userInputMessage.modelId").String(); got != "claude-sonnet-5.6" {
		t.Fatalf("modelId = %q, want claude-sonnet-5.6; payload=%s", got, sent)
	}

	sent = nil
	suffixBody := []byte(`{"model":"claude-sonnet-5.6[1m](max)","max_tokens":1024,"messages":[{"role":"user","content":"hi"}]}`)
	_, _ = NewKiroExecutor(nil).ExecuteStream(t.Context(), auth,
		cliproxyexecutor.Request{Model: "claude-sonnet-5.6[1m](max)", Payload: suffixBody, Format: sdktranslator.FromString("claude")},
		cliproxyexecutor.Options{Stream: true, SourceFormat: sdktranslator.FromString("claude"), OriginalRequest: suffixBody, Metadata: map[string]any{}},
	)
	if got := gjson.GetBytes(sent, "additionalModelRequestFields.output_config.effort").String(); got != "max" {
		t.Fatalf("output_config.effort = %q, want max; payload=%s", got, sent)
	}
}

func TestMapModelToKiroCanonicalizesHyphenatedClaudeAliases(t *testing.T) {
	executor := NewKiroExecutor(nil)
	tests := map[string]string{
		"claude-sonnet-5-6":             "claude-sonnet-5.6",
		"claude-sonnet-5-6[1m]":         "claude-sonnet-5.6",
		"claude-opus-5-5(high)":         "claude-opus-5.5",
		"kiro/claude-opus-4-6[1m](max)": "claude-opus-4.6",
		"claude-sonnet-4-20250514":      "claude-sonnet-4-20250514",
		"claude-opus-5":                 "claude-opus-5",
		"gpt-5.6-sol":                   "gpt-5.6-sol",
	}
	for input, want := range tests {
		if got := executor.mapModelToKiro(input); got != want {
			t.Errorf("mapModelToKiro(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestMapModelToKiroForAuthPreservesExactCatalogMatchAndResolvesEffort(t *testing.T) {
	executor := NewKiroExecutor(nil)
	auth := builderIDAuth("auth-hyphen-alias-test")
	modelcapabilities.ReplaceForAuth(auth.ID, []modelcapabilities.Capability{
		{
			ModelID:         "claude-opus-5.5",
			EffortPath:      modelcapabilities.EffortPathOutputConfig,
			EffortLevels:    []string{"low", "medium", "high", "xhigh", "max"},
			InputTokenLimit: 1000000,
			SchemaObserved:  true,
		},
		{
			ModelID: "claude-opus-6-0",
		},
	})

	if got := executor.mapModelToKiroForAuth(auth, "claude-opus-6-0"); got != "claude-opus-6-0" {
		t.Fatalf("exact catalog match = %q, want claude-opus-6-0", got)
	}
	kiroModel := executor.mapModelToKiroForAuth(auth, "claude-opus-5-5[1m]")
	if kiroModel != "claude-opus-5.5" {
		t.Fatalf("canonicalized model = %q, want claude-opus-5.5", kiroModel)
	}

	payload := []byte(`{"model":"claude-opus-5-5","output_config":{"effort":"xhigh"},"messages":[{"role":"user","content":"hi"}]}`)
	opts := cliproxyexecutor.Options{
		SourceFormat:    sdktranslator.FromString("claude"),
		OriginalRequest: payload,
		Metadata:        map[string]any{},
	}
	if err := prepareModelCapability(auth, kiroModel, payload, &opts); err != nil {
		t.Fatalf("prepareModelCapability: %v", err)
	}
	if got := opts.Metadata[cliproxyexecutor.ReasoningEffortMetadataKey]; got != "xhigh" {
		t.Fatalf("effort = %#v, want xhigh", got)
	}
}
