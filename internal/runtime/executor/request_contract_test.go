package executor

import (
	"strings"
	"testing"
	"unicode/utf8"

	sdktranslator "github.com/router-for-me/CLIProxyAPI/v7/sdk/translator"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

func TestValidateKiroRequestAcceptsCompleteLongHistory(t *testing.T) {
	body := []byte(`{"messages":[{"role":"user","content":"start"},{"role":"assistant","content":"answer"},{"role":"user","content":"continue"}],"tools":[{"name":"read_file","description":"Read a file","input_schema":{"type":"object"}}]}`)
	if err := validateKiroRequest(body, body, sdktranslator.FormatClaude); err != nil {
		t.Fatalf("valid request rejected: %v", err)
	}
}

func TestValidateKiroRequestRejectsUnsupportedNativeControl(t *testing.T) {
	body := []byte(`{"messages":[{"role":"user","content":"reply"}],"tool_choice":{"type":"any"}}`)
	if err := validateKiroRequest(body, body, sdktranslator.FormatClaude); err == nil {
		t.Fatal("unsupported native control was accepted")
	}
}

func TestValidateKiroRequestAcceptsCompleteToolLoop(t *testing.T) {
	body := []byte(`{"messages":[{"role":"user","content":"run it"},{"role":"assistant","content":[{"type":"tool_use","id":"call_1","name":"read_file","input":{"path":"README.md"}}]},{"role":"user","content":[{"type":"tool_result","tool_use_id":"call_1","content":"ok"}]}],"tools":[{"name":"read_file","description":"Read a file","input_schema":{"type":"object"}}]}`)
	if err := validateKiroRequest(body, body, sdktranslator.FormatClaude); err != nil {
		t.Fatalf("complete tool loop rejected: %v", err)
	}
}

func TestValidateKiroRequestRejectsOrphanToolResult(t *testing.T) {
	body := []byte(`{"messages":[{"role":"user","content":[{"type":"tool_result","tool_use_id":"missing","content":"ok"}]}]}`)
	if err := validateKiroRequest(body, body, sdktranslator.FormatClaude); err == nil {
		t.Fatal("orphan tool result was accepted")
	}
}

func TestFilterUnsupportedNativeToolsKeepsAnthropicFunctionTools(t *testing.T) {
	body := []byte(`{"messages":[{"role":"user","content":"search"}],"tools":[{"name":"read_file","description":"Read a file","input_schema":{"type":"object"}},{"type":"web_search_20250305","name":"web_search"}]}`)

	filtered, err := normalizeKiroTools(body, sdktranslator.FormatClaude)
	if err != nil {
		t.Fatalf("filter tools: %v", err)
	}
	tools := gjson.GetBytes(filtered, "tools").Array()
	if len(tools) != 1 {
		t.Fatalf("tools count = %d, want 1; body=%s", len(tools), filtered)
	}
	if got := tools[0].Get("name").String(); got != "read_file" {
		t.Fatalf("tool name = %q, want read_file; body=%s", got, filtered)
	}
	if err = validateKiroRequest(body, filtered, sdktranslator.FormatClaude); err != nil {
		t.Fatalf("filtered request rejected: %v", err)
	}
}

func TestFilterUnsupportedNativeToolsKeepsAnthropicCustomTypeTools(t *testing.T) {
	body := []byte(`{"messages":[{"role":"user","content":"x"}],"tools":[
		{"type":"custom","name":"Read","description":"Read","input_schema":{"type":"object"}},
		{"name":"Bash","description":"Bash","input_schema":{"type":"object"}},
		{"type":"web_search_20250305","name":"web_search"}
	]}`)
	out, err := normalizeKiroRequest(body, sdktranslator.FormatClaude)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range gjson.GetBytes(out, "tools").Array() {
		names = append(names, tool.Get("name").String())
	}
	if strings.Join(names, ",") != "Read,Bash" {
		t.Fatalf("kept tools = %v, want [Read Bash]", names)
	}
}

func TestFilterUnsupportedNativeToolsRemovesToolsFieldWhenNoneRemain(t *testing.T) {
	body := []byte(`{"messages":[{"role":"user","content":"search"}],"tools":[{"type":"web_search_20250305","name":"web_search"}]}`)

	filtered, err := normalizeKiroTools(body, sdktranslator.FormatClaude)
	if err != nil {
		t.Fatalf("filter tools: %v", err)
	}
	if gjson.GetBytes(filtered, "tools").Exists() {
		t.Fatalf("tools field still exists: %s", filtered)
	}
	if err = validateKiroRequest(body, filtered, sdktranslator.FormatClaude); err != nil {
		t.Fatalf("filtered request rejected: %v", err)
	}
}

func TestFilterUnsupportedNativeToolsKeepsOpenAIFunctionTools(t *testing.T) {
	body := []byte(`{"messages":[{"role":"user","content":"search"}],"tools":[{"type":"function","function":{"name":"read_file","description":"Read a file","parameters":{"type":"object"}}},{"type":"web_search"}]}`)

	filtered, err := normalizeKiroTools(body, sdktranslator.FormatOpenAI)
	if err != nil {
		t.Fatalf("filter tools: %v", err)
	}
	tools := gjson.GetBytes(filtered, "tools").Array()
	if len(tools) != 1 || tools[0].Get("function.name").String() != "read_file" {
		t.Fatalf("function tool was not preserved: %s", filtered)
	}
	if err = validateKiroRequest(body, filtered, sdktranslator.FormatOpenAI); err != nil {
		t.Fatalf("filtered request rejected: %v", err)
	}
}

func TestValidateResponsesHistoryReportsMissingFunctionName(t *testing.T) {
	body := []byte(`{"messages":[{"role":"user","content":"run"},{"role":"assistant","content":[{"type":"tool_use","id":"call_1","name":"","input":{"cmd":"pwd"}}]},{"role":"user","content":[{"type":"tool_result","tool_use_id":"call_1","content":"done"}]}]}`)

	err := validateKiroRequest(body, body, sdktranslator.FormatOpenAIResponse)
	if err == nil || !strings.Contains(err.Error(), "OpenAI Responses function_call without a name") {
		t.Fatalf("error = %v, want missing Responses function name", err)
	}
}

func TestNormalizeKiroToolsBoundsAnthropicDescriptionAtUTF8Boundary(t *testing.T) {
	description := strings.Repeat("á", maxKiroToolDescriptionBytes)
	body := []byte(`{"messages":[{"role":"user","content":"run"}],"tools":[{"name":"Workflow","description":"","input_schema":{"type":"object"}}]}`)
	body, err := sjson.SetBytes(body, "tools.0.description", description)
	if err != nil {
		t.Fatalf("set description: %v", err)
	}

	normalized, err := normalizeKiroTools(body, sdktranslator.FormatClaude)
	if err != nil {
		t.Fatalf("normalize tools: %v", err)
	}
	got := gjson.GetBytes(normalized, "tools.0.description").String()
	if len(got) > maxKiroToolDescriptionBytes {
		t.Fatalf("description bytes = %d, want <= %d", len(got), maxKiroToolDescriptionBytes)
	}
	if !utf8.ValidString(got) {
		t.Fatal("description is not valid UTF-8")
	}
	if !gjson.GetBytes(normalized, "tools.0.input_schema").IsObject() {
		t.Fatal("input schema was not preserved")
	}
}

func TestNormalizeKiroToolsUsesNameForEmptyDescription(t *testing.T) {
	body := []byte(`{"messages":[{"role":"user","content":"run"}],"tools":[{"name":"Workflow","description":"","input_schema":{"type":"object"}}]}`)

	normalized, err := normalizeKiroTools(body, sdktranslator.FormatClaude)
	if err != nil {
		t.Fatalf("normalize tools: %v", err)
	}
	if got := gjson.GetBytes(normalized, "tools.0.description").String(); got != "Workflow" {
		t.Fatalf("description = %q, want Workflow", got)
	}
}

// The OpenAI translator drops an image it cannot inline, so validation must
// refuse a remote image URL in any message, not only up to the first user turn.
func TestValidateKiroRequestRejectsLaterOpenAIRemoteImage(t *testing.T) {
	body := []byte(`{"messages":[
		{"role":"user","content":"hi"},
		{"role":"assistant","content":"hello"},
		{"role":"user","content":[{"type":"text","text":"see"},{"type":"image_url","image_url":{"url":"https://example.com/a.png"}}]}
	]}`)
	if err := validateKiroRequest(body, body, sdktranslator.FormatOpenAI); err == nil {
		t.Fatal("remote image URL in messages[2] accepted; the translator would drop it silently")
	}
}

func TestNormalizeKiroToolsBoundsOpenAIFunctionDescription(t *testing.T) {
	body := []byte(`{"messages":[{"role":"user","content":"run"}],"tools":[{"type":"function","function":{"name":"Workflow","description":"","parameters":{"type":"object"}}}]}`)
	body, err := sjson.SetBytes(body, "tools.0.function.description", strings.Repeat("x", maxKiroToolDescriptionBytes+1))
	if err != nil {
		t.Fatalf("set description: %v", err)
	}

	normalized, err := normalizeKiroTools(body, sdktranslator.FormatOpenAI)
	if err != nil {
		t.Fatalf("normalize tools: %v", err)
	}
	if got := len(gjson.GetBytes(normalized, "tools.0.function.description").String()); got != maxKiroToolDescriptionBytes {
		t.Fatalf("description bytes = %d, want %d", got, maxKiroToolDescriptionBytes)
	}
	if got := gjson.GetBytes(normalized, "tools.0.function.name").String(); got != "Workflow" {
		t.Fatalf("function name = %q, want Workflow", got)
	}
}

func TestNormalizeKiroRequestKeepsInlineSystemMessagesInPlace(t *testing.T) {
	body := []byte(`{"system":[{"type":"text","text":"base instructions"}],"messages":[{"role":"user","content":[{"type":"text","text":"finish the task"}]},{"role":"system","content":"session instructions"}]}`)

	normalized, err := normalizeKiroRequest(body, sdktranslator.FormatClaude)
	if err != nil {
		t.Fatalf("normalize request: %v", err)
	}
	if got := gjson.GetBytes(normalized, "system.0.text").String(); got != "base instructions" {
		t.Fatalf("system prompt = %s", gjson.GetBytes(normalized, "system").Raw)
	}
	messages := gjson.GetBytes(normalized, "messages")
	if len(messages.Array()) != 1 || messages.Get("0.role").String() != "user" || messages.Get("0.content.#.text").Raw != `["finish the task\nsession instructions"]` {
		t.Fatalf("normalized messages = %s", messages.Raw)
	}
	if err = validateKiroRequest(body, normalized, sdktranslator.FormatClaude); err != nil {
		t.Fatalf("normalized request rejected: %v", err)
	}
}

func TestNormalizeKiroRequestPreservesInlineSystemTextBlocks(t *testing.T) {
	body := []byte(`{"messages":[{"role":"user","content":"finish"},{"role":"system","content":[{"type":"text","text":"first"},{"type":"text","text":"second"}]}]}`)

	normalized, err := normalizeKiroRequest(body, sdktranslator.FormatClaude)
	if err != nil {
		t.Fatalf("normalize request: %v", err)
	}
	if got := gjson.GetBytes(normalized, "messages.0.content.#.text").Raw; got != `["finish\nfirst","second"]` {
		t.Fatalf("inline system text = %s", got)
	}
}

// Kiro caches the request prefix. A client such as Claude Code appends a fresh
// system message on every turn; folding it into the system prompt, which is
// sent ahead of the first user turn, changed the oldest history entry on every
// request and made every turn a cache miss.
func TestInlineSystemMessagesDoNotChangeEarlierKiroHistory(t *testing.T) {
	turn := func(reminder string) []byte {
		body := []byte(`{"system":"base","messages":[{"role":"user","content":"start"},{"role":"assistant","content":"working"},{"role":"user","content":"continue"},{"role":"system","content":"` + reminder + `"}]}`)
		normalized, err := normalizeKiroRequest(body, sdktranslator.FormatClaude)
		if err != nil {
			t.Fatalf("normalize request: %v", err)
		}
		payload, _ := buildKiroPayloadForFormat(normalized, "claude-opus-5.5", "", "AI_EDITOR", sdktranslator.FormatClaude, nil)
		return payload
	}
	first, second := turn("tokens left: 900"), turn("tokens left: 800")
	if a, b := gjson.GetBytes(first, "conversationState.history").Raw, gjson.GetBytes(second, "conversationState.history").Raw; a != b {
		t.Fatalf("history differs between turns:\n%s\n%s", a, b)
	}
	if got := gjson.GetBytes(second, "conversationState.currentMessage.userInputMessage.content").String(); got != "continue\ntokens left: 800" {
		t.Fatalf("current content = %q", got)
	}
}

func TestTrailingInlineSystemMessageBecomesCurrentKiroInput(t *testing.T) {
	for _, tc := range []struct {
		name, messages, want string
		wantHistory          int
	}{
		{"after user", `[{"role":"user","content":"continue"},{"role":"system","content":"reminder"}]`, "base\n\ncontinue\nreminder", 0},
		{"after assistant", `[{"role":"user","content":"start"},{"role":"assistant","content":"working"},{"role":"system","content":"reminder"}]`, "reminder", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := []byte(`{"system":"base","messages":` + tc.messages + `}`)
			normalized, err := normalizeKiroRequest(body, sdktranslator.FormatClaude)
			if err != nil {
				t.Fatal(err)
			}
			if err := validateKiroRequest(body, normalized, sdktranslator.FormatClaude); err != nil {
				t.Fatal(err)
			}
			payload, _ := buildKiroPayloadForFormat(normalized, "claude-opus-5.5", "", "AI_EDITOR", sdktranslator.FormatClaude, nil)
			if got := gjson.GetBytes(payload, "conversationState.currentMessage.userInputMessage.content").String(); got != tc.want {
				t.Fatalf("current input = %q, want %q", got, tc.want)
			}
			if got := len(gjson.GetBytes(payload, "conversationState.history").Array()); got != tc.wantHistory {
				t.Fatalf("history length = %d, want %d", got, tc.wantHistory)
			}
		})
	}
}

func TestNormalizeKiroRequestRejectsNonTextInlineSystemContent(t *testing.T) {
	body := []byte(`{"messages":[{"role":"user","content":"finish"},{"role":"system","content":[{"type":"image","source":{"type":"base64","media_type":"image/png","data":"AA=="}}]}]}`)

	if _, err := normalizeKiroRequest(body, sdktranslator.FormatClaude); err == nil {
		t.Fatal("non-text system content was accepted")
	}
}

func TestValidateKiroRequestRejectsUnsupportedDocument(t *testing.T) {
	body := []byte(`{"messages":[{"role":"user","content":[{"type":"document","source":{"type":"text","data":"x"}}]}]}`)
	if err := validateKiroRequest(body, body, sdktranslator.FormatClaude); err == nil {
		t.Fatal("document content was accepted")
	}
}

func TestValidateKiroRequestRejectsInvalidImageData(t *testing.T) {
	body := []byte(`{"messages":[{"role":"user","content":[{"type":"image","source":{"media_type":"image/png","data":"not-base64"}}]}]}`)
	if err := validateKiroRequest(body, body, sdktranslator.FormatClaude); err == nil {
		t.Fatal("invalid image data was accepted")
	}
}

func TestValidateKiroRequestRejectsInvalidToolResultImageData(t *testing.T) {
	body := []byte(`{"messages":[{"role":"user","content":"shot"},{"role":"assistant","content":[{"type":"tool_use","id":"call_1","name":"screenshot","input":{}}]},{"role":"user","content":[{"type":"tool_result","tool_use_id":"call_1","content":[{"type":"image","source":{"media_type":"image/png","data":"not-base64"}}]}]}]}`)
	if err := validateKiroRequest(body, body, sdktranslator.FormatClaude); err == nil {
		t.Fatal("invalid tool_result image data was accepted")
	}
}

func TestBillingHeaderStrippedThroughExecutorWithoutInlineSystemPR(t *testing.T) {
	for _, system := range []string{
		`"x-anthropic-billing-header: cch=example;\nbase"`,
		`[{"type":"text","text":"x-anthropic-billing-header: cch=example;"},{"type":"text","text":"base"}]`,
		`[{"type":"text","text":"x-anthropic-billing-header: cch=example;\nbase"}]`,
	} {
		for _, inline := range []string{"", `,{"role":"system","content":"later"}`} {
			body := []byte(`{"system":` + system + `,"messages":[{"role":"user","content":"hi"}` + inline + `]}`)
			normalized, err := normalizeKiroRequest(body, sdktranslator.FormatClaude)
			if err != nil {
				t.Fatal(err)
			}
			payload, _ := buildKiroPayloadForFormat(normalized, "claude-opus-5", "", "AI_EDITOR", sdktranslator.FormatClaude, nil)
			content := gjson.GetBytes(payload, "conversationState.currentMessage.userInputMessage.content").String()
			if strings.Contains(content, "x-anthropic-billing-header") || !strings.Contains(content, "base") || (inline != "" && !strings.Contains(content, "later")) {
				t.Errorf("system %s, inline=%q yielded %q", system, inline, content)
			}
		}
	}
}

func TestNormalizeKiroToolsAddsChunkingHintToFileWriteTools(t *testing.T) {
	claudeBody := []byte(`{"messages":[{"role":"user","content":"run"}],"tools":[
		{"name":"write","description":"Write a file to disk","input_schema":{"type":"object","properties":{"filePath":{"type":"string"},"content":{"type":"string"}}}},
		{"name":"Write","description":"Write file","input_schema":{"type":"object","properties":{"file_path":{"type":"string"},"content":{"type":"string"}}}},
		{"name":"read_file","description":"Read a file","input_schema":{"type":"object","properties":{"path":{"type":"string"}}}},
		{"name":"write","description":"No content prop","input_schema":{"type":"object","properties":{"flag":{"type":"boolean"}}}}
	]}`)
	normalized, err := normalizeKiroRequest(claudeBody, sdktranslator.FormatClaude)
	if err != nil {
		t.Fatalf("normalize claude tools: %v", err)
	}
	for _, idx := range []string{"0", "1"} {
		desc := gjson.GetBytes(normalized, "tools."+idx+".description").String()
		if !strings.Contains(desc, kiroLargeWriteToolHintMarker) {
			t.Fatalf("tools.%s missing chunking hint: %q", idx, desc)
		}
		if len(desc) > maxKiroToolDescriptionBytes || !utf8.ValidString(desc) {
			t.Fatalf("tools.%s description invalid: len=%d valid=%v", idx, len(desc), utf8.ValidString(desc))
		}
	}
	// Idempotent on second normalization
	twice, err := normalizeKiroRequest(normalized, sdktranslator.FormatClaude)
	if err != nil {
		t.Fatalf("second normalize: %v", err)
	}
	if strings.Count(gjson.GetBytes(twice, "tools.0.description").String(), kiroLargeWriteToolHintMarker) != 1 {
		t.Fatalf("chunking hint duplicated on second normalize: %q", gjson.GetBytes(twice, "tools.0.description").String())
	}
	// Non-write and schema-less write tools stay untouched
	if got := gjson.GetBytes(normalized, "tools.2.description").String(); got != "Read a file" {
		t.Fatalf("read_file description changed: %q", got)
	}
	if got := gjson.GetBytes(normalized, "tools.3.description").String(); got != "No content prop" {
		t.Fatalf("write without content property changed: %q", got)
	}

	// OpenAI format with oversized base description still stays <= maxKiroToolDescriptionBytes
	longBase := strings.Repeat("a", maxKiroToolDescriptionBytes)
	openAIBody := []byte(`{"messages":[{"role":"user","content":"run"}],"tools":[{"type":"function","function":{"name":"write_file","description":"","parameters":{"type":"object","properties":{"path":{"type":"string"},"content":{"type":"string"}}}}}]}`)
	openAIBody, err = sjson.SetBytes(openAIBody, "tools.0.function.description", longBase)
	if err != nil {
		t.Fatal(err)
	}
	normalizedOAI, err := normalizeKiroRequest(openAIBody, sdktranslator.FormatOpenAI)
	if err != nil {
		t.Fatalf("normalize openai tools: %v", err)
	}
	oaiDesc := gjson.GetBytes(normalizedOAI, "tools.0.function.description").String()
	if !strings.Contains(oaiDesc, kiroLargeWriteToolHintMarker) {
		t.Fatalf("openai write_file missing chunking hint: len=%d", len(oaiDesc))
	}
	if len(oaiDesc) > maxKiroToolDescriptionBytes || !utf8.ValidString(oaiDesc) {
		t.Fatalf("openai write_file description invalid: len=%d valid=%v", len(oaiDesc), utf8.ValidString(oaiDesc))
	}
}

func TestIsThinkingSignatureInvalidMatchesReasonAndMessage(t *testing.T) {
	cases := []string{
		`{"reason":"THINKING_SIGNATURE_INVALID","message":"bad request"}`,
		`{"message":"messages.241.content.0: Invalid ` + "`signature`" + ` in ` + "`thinking`" + ` block"}`,
	}
	for _, body := range cases {
		if !isThinkingSignatureInvalid([]byte(body)) {
			t.Fatalf("expected invalid thinking signature match for %s", body)
		}
	}
	if isThinkingSignatureInvalid([]byte(`{"message":"Improperly formed request"}`)) {
		t.Fatal("unrelated 400 matched isThinkingSignatureInvalid")
	}
}

func TestStripKnownInvalidReasoningHistoryPreservesFreshValidThinking(t *testing.T) {
	resetInvalidReasoningSignatures()
	t.Cleanup(resetInvalidReasoningSignatures)

	rejectedTurn := []byte(`{"messages":[{"role":"user","content":"hi"},{"role":"assistant","content":[{"type":"thinking","thinking":"stale","signature":"sig-bad-1"},{"type":"redacted_thinking","data":"redacted-bad-1"},{"type":"text","text":"answer"}]},{"role":"user","content":"next"}]}`)
	if n := recordInvalidReasoningSignatures(rejectedTurn); n != 2 {
		t.Fatalf("recorded %d signatures, want 2", n)
	}

	nextTurn := []byte(`{"messages":[{"role":"user","content":"hi"},{"role":"assistant","content":[{"type":"thinking","thinking":"stale","signature":"sig-bad-1"},{"type":"redacted_thinking","data":"redacted-bad-1"},{"type":"text","text":"answer"}]},{"role":"user","content":"next"},{"role":"assistant","content":[{"type":"thinking","thinking":"fresh","signature":"sig-good-2"},{"type":"text","text":"answer 2"}]},{"role":"user","content":"continue"}]}`)
	stripped, removed := stripKnownInvalidReasoningHistory(nextTurn)
	if removed != 2 {
		t.Fatalf("removed %d blocks, want 2", removed)
	}
	if strings.Contains(string(stripped), "sig-bad-1") || strings.Contains(string(stripped), "redacted-bad-1") {
		t.Fatalf("known invalid reasoning blocks remained: %s", stripped)
	}
	if !strings.Contains(string(stripped), "sig-good-2") {
		t.Fatalf("fresh valid thinking block was stripped: %s", stripped)
	}
}
