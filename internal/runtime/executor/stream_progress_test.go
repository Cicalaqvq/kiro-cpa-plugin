package executor

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	cliproxyexecutor "github.com/router-for-me/CLIProxyAPI/v7/sdk/cliproxy/executor"
	sdktranslator "github.com/router-for-me/CLIProxyAPI/v7/sdk/translator"
	log "github.com/sirupsen/logrus"
)

func TestStreamProgressLogsPeriodicallyAndStopsCleanly(t *testing.T) {
	originalInterval := streamProgressLogInterval
	streamProgressLogInterval = 25 * time.Millisecond
	t.Cleanup(func() { streamProgressLogInterval = originalInterval })

	originalLevel := log.GetLevel()
	log.SetLevel(log.InfoLevel)
	t.Cleanup(func() { log.SetLevel(originalLevel) })

	logged := captureLog(t)

	upstream, writer := io.Pipe()
	out := make(chan cliproxyexecutor.StreamChunk, 64)
	done := make(chan bool, 1)
	go func() {
		defer close(out)
		done <- (&KiroExecutor{}).streamToChannel(
			withStreamTraceLabel(context.Background(), "cred-progress.json"),
			upstream, out, sdktranslator.FormatClaude, "claude-opus-5-5", nil, nil, 0,
		)
	}()

	go func() {
		defer writer.Close()
		_, _ = writer.Write(kiroEvent("reasoningContentEvent", `{"reasoningContentEvent":{"text":"SECRET_THOUGHT"}}`))
		time.Sleep(75 * time.Millisecond)
		_, _ = writer.Write(kiroEvent("reasoningContentEvent", `{"reasoningContentEvent":{"signature":"sig-123"}}`))
		_, _ = writer.Write(kiroEvent("assistantResponseEvent", `{"assistantResponseEvent":{"content":"SECRET_ANSWER"}}`))
	}()

	for chunk := range out {
		if chunk.Err != nil {
			t.Fatalf("unexpected chunk error: %v", chunk.Err)
		}
	}
	if ok := <-done; !ok {
		t.Fatal("streamToChannel returned false for a valid stream")
	}

	output := logged.String()
	for _, want := range []string{
		"kiro: stream progress",
		"credential=cred-progress.json",
		"model=claude-opus-5-5",
		"phase=thinking",
		"kiro: stream finished",
		"outcome=completed",
		"thinking_bytes=14",
		"text_bytes=13",
	} {
		if !strings.Contains(output, want) {
			t.Fatalf("log missing %q:\n%s", want, output)
		}
	}
	for _, secret := range []string{"SECRET_THOUGHT", "SECRET_ANSWER", "sig-123"} {
		if strings.Contains(output, secret) {
			t.Fatalf("log leaked generated content %q:\n%s", secret, output)
		}
	}
}

func TestStreamCancelLogsSummary(t *testing.T) {
	originalInterval := streamProgressLogInterval
	streamProgressLogInterval = 10 * time.Second
	t.Cleanup(func() { streamProgressLogInterval = originalInterval })

	originalLevel := log.GetLevel()
	log.SetLevel(log.InfoLevel)
	t.Cleanup(func() { log.SetLevel(originalLevel) })

	logged := captureLog(t)

	ctx, cancel := context.WithCancel(withStreamTraceLabel(context.Background(), "cred-cancel.json"))
	upstream, writer := io.Pipe()
	defer writer.Close()

	out := make(chan cliproxyexecutor.StreamChunk, 64)
	done := make(chan bool, 1)
	go func() {
		defer close(out)
		done <- (&KiroExecutor{}).streamToChannel(ctx, upstream, out, sdktranslator.FormatClaude, "claude-opus-5-5", nil, nil, 0)
	}()

	_, _ = writer.Write(kiroEvent("reasoningContentEvent", `{"reasoningContentEvent":{"text":"thinking..."}}`))
	// Wait for at least one chunk so the frame has been processed, then cancel.
	select {
	case <-out:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for initial chunk")
	}
	cancel()
	_ = upstream.CloseWithError(context.Canceled)
	for range out {
	}

	if ok := <-done; ok {
		t.Fatal("streamToChannel returned true for a canceled stream")
	}

	output := logged.String()
	for _, want := range []string{
		"kiro: stream finished",
		"outcome=canceled",
		"credential=cred-cancel.json",
	} {
		if !strings.Contains(output, want) {
			t.Fatalf("log missing %q:\n%s", want, output)
		}
	}
}

func TestStreamUnknownEventLoggedOnceWithKeysOnly(t *testing.T) {
	originalInterval := streamProgressLogInterval
	streamProgressLogInterval = 10 * time.Second
	t.Cleanup(func() { streamProgressLogInterval = originalInterval })

	originalLevel := log.GetLevel()
	log.SetLevel(log.InfoLevel)
	t.Cleanup(func() { log.SetLevel(originalLevel) })

	logged := captureLog(t)

	body := kiroEventStream(
		kiroEvent("futureProgressEvent", `{"secretField":"DO_NOT_LOG","step":1}`),
		kiroEvent("futureProgressEvent", `{"secretField":"DO_NOT_LOG","step":2}`),
		kiroEvent("assistantResponseEvent", `{"assistantResponseEvent":{"content":"ok"}}`),
	)

	out := make(chan cliproxyexecutor.StreamChunk, 64)
	ok := (&KiroExecutor{}).streamToChannel(
		withStreamTraceLabel(context.Background(), "cred-unknown.json"),
		bytes.NewReader(body), out, sdktranslator.FormatClaude, "claude-opus-5-5", nil, nil, 0,
	)
	close(out)
	if !ok {
		t.Fatal("streamToChannel returned false")
	}

	output := logged.String()
	if got := strings.Count(output, "unrecognized event"); got != 1 {
		t.Fatalf("unrecognized event logged %d times, want 1:\n%s", got, output)
	}
	for _, want := range []string{
		"event_type=futureProgressEvent",
		"keys=[secretField step]",
	} {
		if !strings.Contains(output, want) {
			t.Fatalf("log missing %q:\n%s", want, output)
		}
	}
	if strings.Contains(output, "DO_NOT_LOG") {
		t.Fatalf("log leaked unknown event payload value:\n%s", output)
	}
}

func TestStreamToolCallSilenceResetProducesActionableError(t *testing.T) {
	originalThreshold := toolSilenceResetHintThreshold
	toolSilenceResetHintThreshold = 30 * time.Millisecond
	t.Cleanup(func() { toolSilenceResetHintThreshold = originalThreshold })

	originalInterval := streamProgressLogInterval
	streamProgressLogInterval = 10 * time.Second
	t.Cleanup(func() { streamProgressLogInterval = originalInterval })

	upstream, writer := io.Pipe()
	out := make(chan cliproxyexecutor.StreamChunk, 64)
	done := make(chan bool, 1)
	go func() {
		defer close(out)
		done <- (&KiroExecutor{}).streamToChannel(
			withStreamTraceLabel(context.Background(), "cred-tool-reset.json"),
			upstream, out, sdktranslator.FormatClaude, "claude-opus-5.5", nil, nil, 0,
		)
	}()

	go func() {
		_, _ = writer.Write(kiroEvent("toolUseEvent", `{"toolUseEvent":{"toolUseId":"call_write_1","name":"write","input":"{\"filePath\":\"pelican.html\""}}`))
		time.Sleep(50 * time.Millisecond)
		_ = writer.CloseWithError(errors.New("stream error: stream ID 9; INTERNAL_ERROR; received from peer"))
	}()

	var gotErr error
	for chunk := range out {
		if chunk.Err != nil {
			gotErr = chunk.Err
		}
	}
	if ok := <-done; ok {
		t.Fatal("streamToChannel returned true after mid-tool stream reset")
	}
	if gotErr == nil {
		t.Fatal("expected stream error, got nil")
	}
	msg := gotErr.Error()
	for _, want := range []string{
		`during tool call "write"`,
		"Kiro buffers large tool parameters server-side",
		"split large file writes into smaller incremental chunks",
		"INTERNAL_ERROR",
	} {
		if !strings.Contains(msg, want) {
			t.Fatalf("error %q missing %q", msg, want)
		}
	}
}
