package executor

import (
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/router-for-me/CLIProxyAPI/v7/sdk/cliproxy/usage"
	log "github.com/sirupsen/logrus"
)

// streamProgressLogInterval controls how often an active stream emits an Info
// progress line so long thinking or generation phases stay visible in logs
// without enabling debug mode. Tests shorten this value.
var streamProgressLogInterval = 15 * time.Second

// toolSilenceResetHintThreshold is the minimum idle silence during an open tool
// call before a mid-stream transport reset is annotated with Kiro's server-side
// tool-argument buffering explanation. Tests shorten this value.
var toolSilenceResetHintThreshold = 2 * time.Minute

type streamProgressTracker struct {
	mu             sync.Mutex
	startedAt      time.Time
	lastFrameAt    time.Time
	credential     string
	model          string
	phase          string
	lastEvent      string
	frames         int64
	thinkingBytes  int64
	textBytes      int64
	toolCalls      int64
	toolInputBytes int64
	unknownEvents  map[string]bool

	stopOnce sync.Once
	done     chan struct{}
	wg       sync.WaitGroup
}

func newStreamProgressTracker(credential, model string) *streamProgressTracker {
	now := time.Now()
	if strings.TrimSpace(credential) == "" {
		credential = "unknown"
	}
	return &streamProgressTracker{
		startedAt:   now,
		lastFrameAt: now,
		credential:  credential,
		model:       model,
		phase:       "waiting",
		lastEvent:   "none",
	}
}

func (p *streamProgressTracker) start() {
	interval := streamProgressLogInterval
	if interval <= 0 {
		return
	}
	p.done = make(chan struct{})
	p.wg.Add(1)
	go func() {
		defer p.wg.Done()
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-p.done:
				return
			case <-ticker.C:
				p.logProgress()
			}
		}
	}()
}

func (p *streamProgressTracker) stop() {
	p.stopOnce.Do(func() {
		if p.done != nil {
			close(p.done)
		}
	})
	p.wg.Wait()
}

func (p *streamProgressTracker) recordFrame(eventType string) {
	now := time.Now()
	p.mu.Lock()
	p.frames++
	p.lastFrameAt = now
	if eventType != "" {
		p.lastEvent = eventType
	}
	p.mu.Unlock()
}

func (p *streamProgressTracker) recordThinking(bytesCount int) {
	if bytesCount <= 0 {
		return
	}
	p.mu.Lock()
	p.phase = "thinking"
	p.thinkingBytes += int64(bytesCount)
	p.mu.Unlock()
}

func (p *streamProgressTracker) recordText(bytesCount int) {
	if bytesCount <= 0 {
		return
	}
	p.mu.Lock()
	p.phase = "text"
	p.textBytes += int64(bytesCount)
	p.mu.Unlock()
}

func (p *streamProgressTracker) recordToolStart() {
	p.mu.Lock()
	p.phase = "tool_use"
	p.toolCalls++
	p.mu.Unlock()
}

func (p *streamProgressTracker) recordToolInput(bytesCount int) {
	if bytesCount <= 0 {
		return
	}
	p.mu.Lock()
	p.phase = "tool_use"
	p.toolInputBytes += int64(bytesCount)
	p.mu.Unlock()
}

// recordUnknownEvent logs each unrecognized non-empty event type once per
// stream at Info level with top-level JSON key names only, never payload values.
func (p *streamProgressTracker) recordUnknownEvent(eventType string, event map[string]interface{}) {
	eventType = strings.TrimSpace(eventType)
	if eventType == "" {
		return
	}
	p.mu.Lock()
	if p.unknownEvents == nil {
		p.unknownEvents = make(map[string]bool)
	}
	if p.unknownEvents[eventType] {
		p.mu.Unlock()
		return
	}
	p.unknownEvents[eventType] = true
	credential := p.credential
	model := p.model
	p.mu.Unlock()

	keys := make([]string, 0, len(event))
	for key := range event {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	log.Infof("kiro: stream received unrecognized event (credential=%s model=%s event_type=%s keys=%v)",
		credential, model, eventType, keys)
}

func (p *streamProgressTracker) idleDuration() time.Duration {
	p.mu.Lock()
	idle := time.Since(p.lastFrameAt)
	p.mu.Unlock()
	return idle
}

func (p *streamProgressTracker) logProgress() {
	now := time.Now()
	p.mu.Lock()
	credential := p.credential
	model := p.model
	phase := p.phase
	elapsed := now.Sub(p.startedAt).Round(100 * time.Millisecond)
	idle := now.Sub(p.lastFrameAt).Round(100 * time.Millisecond)
	frames := p.frames
	thinkingBytes := p.thinkingBytes
	textBytes := p.textBytes
	toolCalls := p.toolCalls
	toolInputBytes := p.toolInputBytes
	lastEvent := p.lastEvent
	p.mu.Unlock()

	log.Infof("kiro: stream progress (credential=%s model=%s phase=%s elapsed=%s idle=%s frames=%d thinking_bytes=%d text_bytes=%d tool_calls=%d tool_input_bytes=%d last_event=%s)",
		credential, model, phase, elapsed, idle, frames, thinkingBytes, textBytes, toolCalls, toolInputBytes, lastEvent)
}

func (p *streamProgressTracker) logSummary(outcome, stopReason string, usageInfo usage.Detail, err error) {
	now := time.Now()
	p.mu.Lock()
	credential := p.credential
	model := p.model
	phase := p.phase
	elapsed := now.Sub(p.startedAt).Round(100 * time.Millisecond)
	frames := p.frames
	thinkingBytes := p.thinkingBytes
	textBytes := p.textBytes
	toolCalls := p.toolCalls
	toolInputBytes := p.toolInputBytes
	p.mu.Unlock()

	if stopReason == "" {
		stopReason = "-"
	}
	if err != nil && outcome == "error" {
		log.Warnf("kiro: stream finished (outcome=%s credential=%s model=%s phase=%s elapsed=%s frames=%d thinking_bytes=%d text_bytes=%d tool_calls=%d tool_input_bytes=%d error=%v)",
			outcome, credential, model, phase, elapsed, frames, thinkingBytes, textBytes, toolCalls, toolInputBytes, err)
		return
	}
	log.Infof("kiro: stream finished (outcome=%s credential=%s model=%s phase=%s elapsed=%s stop_reason=%s frames=%d thinking_bytes=%d text_bytes=%d tool_calls=%d tool_input_bytes=%d input_tokens=%d output_tokens=%d)",
		outcome, credential, model, phase, elapsed, stopReason, frames, thinkingBytes, textBytes, toolCalls, toolInputBytes, usageInfo.InputTokens, usageInfo.OutputTokens)
}

func logEffortLabel(metadata map[string]any) string {
	if metadata == nil {
		return "default"
	}
	if effort, _ := metadata["reasoning_effort"].(string); strings.TrimSpace(effort) != "" {
		return strings.TrimSpace(effort)
	}
	return "default"
}

func logCredentialLabel(authID, tokenKey string) string {
	if strings.TrimSpace(authID) != "" {
		return strings.TrimSpace(authID)
	}
	if strings.TrimSpace(tokenKey) != "" {
		return strings.TrimSpace(tokenKey)
	}
	return "unknown"
}
