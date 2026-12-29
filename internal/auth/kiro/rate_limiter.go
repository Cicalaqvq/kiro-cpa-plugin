package kiro

import (
	"context"
	"math/rand"
	"sync"
	"time"
)

const (
	DefaultMinTokenInterval = 1 * time.Second
	DefaultMaxTokenInterval = 2 * time.Second
	DefaultJitterPercent    = 0.3
	DefaultSuspendCooldown  = 1 * time.Hour
	DefaultMaxConcurrent    = 3

	maxRateLimitStreak     = 3
	maxRateLimitMultiplier = 1 << maxRateLimitStreak
	successesToDecayStreak = 3
)

// Reasons a credential is taken out of rotation. The executor maps them to the
// status it refuses the parked credential with.
const (
	ReasonMonthlyLimit = "monthly limit reached"
	ReasonSuspended    = "account suspended"
)

// RateLimiter paces requests per credential and takes a credential out of
// rotation when Kiro reports a condition that does not survive the RPC
// boundary as a duration. Credential selection, failover and the 429 backoff
// ladder belong to CPA and are not duplicated here.
type RateLimiter struct {
	mu               sync.Mutex
	states           map[string]*tokenState
	minTokenInterval time.Duration
	maxTokenInterval time.Duration
	jitterPercent    float64
	suspendCooldown  time.Duration
	maxConcurrent    int
	rng              *rand.Rand
}

type tokenState struct {
	nextSlot          time.Time
	cooldownUntil     time.Time
	rateLimitStreak   int
	successSinceLimit int
	lastRateLimit     time.Time
	unavailableUntil  time.Time
	unavailableReason string
	// pending holds the reservations of waiters still sleeping, in slot order.
	pending []*reservation
	// inFlight tracks active upstream requests for this credential and queued waiters.
	inFlight        int
	inFlightWaiters []chan struct{}
}

type reservation struct {
	slot      time.Time
	after     time.Time
	cancelled bool
}

// RateLimiterConfig carries the plugin settings; zero fields keep the default.
// A negative MaxConcurrent disables the per-credential concurrency cap.
type RateLimiterConfig struct {
	MinTokenInterval time.Duration
	MaxTokenInterval time.Duration
	SuspendCooldown  time.Duration
	MaxConcurrent    int
}

// NewRateLimiter returns a limiter with the default configuration.
func NewRateLimiter() *RateLimiter {
	return NewRateLimiterWithConfig(RateLimiterConfig{})
}

// NewRateLimiterWithConfig returns a limiter with cfg applied over the defaults.
func NewRateLimiterWithConfig(cfg RateLimiterConfig) *RateLimiter {
	rl := &RateLimiter{
		states:        make(map[string]*tokenState),
		jitterPercent: DefaultJitterPercent,
		rng:           rand.New(rand.NewSource(time.Now().UnixNano())),
	}
	rl.Configure(cfg)
	return rl
}

// Configure applies cfg over the defaults in place. Per-credential pacing and
// out-of-rotation state survive, so a host reconfigure neither lets a burst
// through nor puts a parked credential back into rotation.
func (rl *RateLimiter) Configure(cfg RateLimiterConfig) {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	rl.minTokenInterval = DefaultMinTokenInterval
	rl.maxTokenInterval = DefaultMaxTokenInterval
	rl.suspendCooldown = DefaultSuspendCooldown
	rl.maxConcurrent = DefaultMaxConcurrent
	if cfg.MinTokenInterval > 0 {
		rl.minTokenInterval = cfg.MinTokenInterval
	}
	if cfg.MaxTokenInterval > 0 {
		rl.maxTokenInterval = cfg.MaxTokenInterval
	}
	if cfg.SuspendCooldown > 0 {
		rl.suspendCooldown = cfg.SuspendCooldown
	}
	if cfg.MaxConcurrent > 0 {
		rl.maxConcurrent = cfg.MaxConcurrent
	} else if cfg.MaxConcurrent < 0 {
		rl.maxConcurrent = 0
	}
}

func (rl *RateLimiter) state(tokenKey string) *tokenState {
	state, ok := rl.states[tokenKey]
	if !ok {
		state = &tokenState{}
		rl.states[tokenKey] = state
	}
	return state
}

// calculateInterval draws the jittered gap between two requests of one credential.
func (rl *RateLimiter) calculateInterval() time.Duration {
	interval := rl.minTokenInterval
	if spread := rl.maxTokenInterval - rl.minTokenInterval; spread > 0 {
		interval += time.Duration(rl.rng.Int63n(int64(spread)))
	}
	jitter := time.Duration(float64(interval) * rl.jitterPercent * (rl.rng.Float64()*2 - 1))
	return interval + jitter
}

// calculateIntervalFor widens the base pacing interval while the credential is
// recovering from recent 429 responses (1.5x at streak 1, 2.0x at streak 2,
// 2.5x at streak 3).
func (rl *RateLimiter) calculateIntervalFor(state *tokenState) time.Duration {
	interval := rl.calculateInterval()
	if state != nil && state.rateLimitStreak > 0 {
		multiplier := 1.0 + 0.5*float64(state.rateLimitStreak)
		interval = time.Duration(float64(interval) * multiplier)
	}
	return interval
}

// Acquire acquires a per-credential concurrency slot and then waits for the
// credential's next pacing slot. The caller must invoke the returned release
// function once the upstream request finishes.
func (rl *RateLimiter) Acquire(ctx context.Context, tokenKey string) (func(), error) {
	release, err := rl.acquireConcurrencySlot(ctx, tokenKey)
	if err != nil {
		return nil, err
	}
	if err := rl.WaitForToken(ctx, tokenKey); err != nil {
		release()
		return nil, err
	}
	return release, nil
}

func (rl *RateLimiter) acquireConcurrencySlot(ctx context.Context, tokenKey string) (func(), error) {
	for {
		rl.mu.Lock()
		limit := rl.maxConcurrent
		if limit <= 0 {
			rl.mu.Unlock()
			return func() {}, nil
		}
		state := rl.state(tokenKey)
		if state.inFlight < limit {
			state.inFlight++
			rl.mu.Unlock()
			var once sync.Once
			return func() {
				once.Do(func() {
					rl.releaseConcurrencySlot(tokenKey)
				})
			}, nil
		}
		waiter := make(chan struct{})
		state.inFlightWaiters = append(state.inFlightWaiters, waiter)
		rl.mu.Unlock()

		select {
		case <-waiter:
			continue
		case <-ctx.Done():
			rl.cancelConcurrencyWaiter(state, waiter)
			return nil, ctx.Err()
		}
	}
}

func (rl *RateLimiter) releaseConcurrencySlot(tokenKey string) {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	state, ok := rl.states[tokenKey]
	if !ok {
		return
	}
	if state.inFlight > 0 {
		state.inFlight--
	}
	rl.wakeNextConcurrencyWaiterLocked(state)
}

func (rl *RateLimiter) cancelConcurrencyWaiter(state *tokenState, waiter chan struct{}) {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	for i, ch := range state.inFlightWaiters {
		if ch == waiter {
			state.inFlightWaiters = append(state.inFlightWaiters[:i], state.inFlightWaiters[i+1:]...)
			return
		}
	}
	// Waiter was already popped and woken before ctx cancellation was handled;
	// pass the wakeup to the next waiter so a free slot is never stranded.
	rl.wakeNextConcurrencyWaiterLocked(state)
}

func (rl *RateLimiter) wakeNextConcurrencyWaiterLocked(state *tokenState) {
	if rl.maxConcurrent > 0 && state.inFlight >= rl.maxConcurrent {
		return
	}
	if len(state.inFlightWaiters) == 0 {
		return
	}
	next := state.inFlightWaiters[0]
	state.inFlightWaiters = state.inFlightWaiters[1:]
	close(next)
}

// WaitForToken blocks until the credential's next request slot or until ctx
// ends. The slot is reserved before sleeping, so concurrent callers on one
// credential queue behind each other instead of waking together. A waiter
// whose ctx ends gives its slot back once no live waiter is queued behind it,
// so abandoned requests do not push the credential's next slot into the future.
// If a 429 cooldown is recorded while a waiter is queued, the waiter re-queues
// behind the cooldown window rather than firing into an active throttle.
func (rl *RateLimiter) WaitForToken(ctx context.Context, tokenKey string) error {
	for {
		rl.mu.Lock()
		state := rl.state(tokenKey)
		now := time.Now()
		slot := state.nextSlot
		if slot.Before(now) {
			slot = now
		}
		if slot.Before(state.cooldownUntil) {
			slot = state.cooldownUntil
		}
		state.nextSlot = slot.Add(rl.calculateIntervalFor(state))
		wait := time.Until(slot)
		if wait <= 0 {
			rl.mu.Unlock()
			return ctx.Err()
		}
		reserved := &reservation{slot: slot, after: state.nextSlot}
		state.pending = append(state.pending, reserved)
		rl.mu.Unlock()

		timer := time.NewTimer(wait)
		select {
		case <-timer.C:
			timer.Stop()
			if !rl.finishAndCheckCooldown(state, reserved) {
				return nil
			}
		case <-ctx.Done():
			timer.Stop()
			rl.finish(state, reserved, true)
			return ctx.Err()
		}
	}
}

func (rl *RateLimiter) finishLocked(state *tokenState, reserved *reservation, cancelled bool) {
	if cancelled {
		reserved.cancelled = true
	} else {
		for i, pending := range state.pending {
			if pending == reserved {
				state.pending = state.pending[i+1:]
				break
			}
		}
	}
	for n := len(state.pending); n > 0 && state.pending[n-1].cancelled; n-- {
		// A later immediate grant can advance nextSlot without a reservation.
		// Only undo the update made by this reservation.
		if state.nextSlot.Equal(state.pending[n-1].after) {
			state.nextSlot = state.pending[n-1].slot
		}
		state.pending = state.pending[:n-1]
	}
}

func (rl *RateLimiter) finishAndCheckCooldown(state *tokenState, reserved *reservation) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	rl.finishLocked(state, reserved, false)
	return state.cooldownUntil.After(time.Now())
}

// finish drops a waiter's reservation. A served one also drops every
// reservation ahead of it, whose slots can no longer be given back. A
// cancelled one is only marked; the trailing run of cancelled reservations is
// then rolled back, which keeps every live waiter's slot and the gap after the
// last of them.
func (rl *RateLimiter) finish(state *tokenState, reserved *reservation, cancelled bool) {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	rl.finishLocked(state, reserved, cancelled)
}

// RecordRateLimit pushes the credential's next pacing slot back after an
// upstream 429 without taking the credential out of CPA rotation. Consecutive
// 429s escalate exponentially up to 8x maxTokenInterval and reset on the next
// successful upstream response.
func (rl *RateLimiter) RecordRateLimit(tokenKey string, retryAfter *time.Duration) time.Duration {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	state := rl.state(tokenKey)
	now := time.Now()
	base := rl.maxTokenInterval
	if base <= 0 {
		base = rl.minTokenInterval
	}
	if base <= 0 {
		base = DefaultMaxTokenInterval
	}
	maxBackoff := base * maxRateLimitMultiplier
	if !state.lastRateLimit.IsZero() && now.Sub(state.lastRateLimit) > maxBackoff*2 {
		state.rateLimitStreak = 0
	}
	if state.rateLimitStreak < maxRateLimitStreak {
		state.rateLimitStreak++
	}
	state.successSinceLimit = 0
	state.lastRateLimit = now

	delay := base << state.rateLimitStreak
	if retryAfter != nil && *retryAfter > delay {
		delay = *retryAfter
	}
	if delay > maxBackoff {
		delay = maxBackoff
	}
	if rl.jitterPercent > 0 {
		jitter := time.Duration(float64(delay) * rl.jitterPercent * 0.5 * rl.rng.Float64())
		delay += jitter
		if delay > maxBackoff {
			delay = maxBackoff
		}
	}
	target := now.Add(delay)
	if state.cooldownUntil.Before(target) {
		state.cooldownUntil = target
	}
	if state.nextSlot.Before(target) {
		state.nextSlot = target
	}
	return delay
}

// RecordSuccess gradually decays the credential's 429 backoff streak so a
// single concurrent 200 does not snap pacing back to full speed mid-throttle.
func (rl *RateLimiter) RecordSuccess(tokenKey string) {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	state, ok := rl.states[tokenKey]
	if !ok {
		return
	}
	if state.rateLimitStreak <= 0 {
		state.successSinceLimit = 0
		return
	}
	state.successSinceLimit++
	if state.successSinceLimit >= successesToDecayStreak {
		state.rateLimitStreak--
		state.successSinceLimit = 0
		if state.rateLimitStreak == 0 {
			state.lastRateLimit = time.Time{}
		}
	}
}

// MarkUnavailable takes the credential out of rotation for the given window.
func (rl *RateLimiter) MarkUnavailable(tokenKey, reason string, window time.Duration) {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	state := rl.state(tokenKey)
	state.unavailableUntil = time.Now().Add(window)
	state.unavailableReason = reason
}

// MarkSuspended applies the configured suspension cooldown to the credential.
func (rl *RateLimiter) MarkSuspended(tokenKey string) {
	rl.mu.Lock()
	cooldown := rl.suspendCooldown
	rl.mu.Unlock()
	rl.MarkUnavailable(tokenKey, ReasonSuspended, cooldown)
}

// TokenUnavailable reports why a credential is out of rotation and for how
// long. Callers hand this to CPA instead of sleeping so it can fail over to
// another credential immediately.
func (rl *RateLimiter) TokenUnavailable(tokenKey string) (reason string, retryAfter time.Duration, unavailable bool) {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	state, ok := rl.states[tokenKey]
	if !ok {
		return "", 0, false
	}
	retryAfter = time.Until(state.unavailableUntil)
	if retryAfter <= 0 {
		return "", 0, false
	}
	return state.unavailableReason, retryAfter, true
}

// UntilNextUTCDay is the window applied after a monthly-limit response: the
// credential is retried once the UTC day rolls over, the clock AWS quotas use,
// rather than every few seconds through the host's ladder.
func UntilNextUTCDay() time.Duration {
	now := time.Now().UTC()
	return time.Until(time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, time.UTC))
}
