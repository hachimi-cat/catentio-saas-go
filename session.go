package catentio

import (
	"sync"
	"time"
)

// ProfileData is the snapshot of an access-token profile carried by a
// Session. Mirrors @forjio/sdk's Profile shape and the Python SDK's
// ProfileData.
type ProfileData struct {
	AccessToken  string
	ExpiresAt    int64 // unix seconds; 0 = unknown/long-lived
	RefreshToken string
	Issuer       string
	ClientID     string
	Scope        string
}

// RefreshFn is the caller-supplied callable that produces a refreshed
// ProfileData from the current one. Kept pluggable so the SDK doesn't
// take a hard dependency on the huudis-go device-flow module — wire
// your own (or `huudis.Client.RefreshAccessToken`) at construction.
type RefreshFn func(current ProfileData) (ProfileData, error)

// Session is the in-memory Bearer session consumed by ApiClient. Pass
// a RefreshFn to enable proactive + reactive auto-refresh. Concurrent
// callers share a single in-flight refresh (single-flight) so the
// Huudis refresh-token family isn't burned by token reuse.
type Session struct {
	mu      sync.Mutex
	data    *ProfileData
	refresh RefreshFn

	// single-flight machinery
	inFlight chan struct{}
	lastErr  error
}

// SessionOptions configures NewSession.
type SessionOptions struct {
	AccessToken  string
	ExpiresAt    int64
	RefreshToken string
	Issuer       string
	ClientID     string
	Scope        string
	RefreshFn    RefreshFn
}

// NewSession constructs a Session. When AccessToken is empty the session
// is considered uninitialized — Data() returns nil and is_expired()
// returns true so the first request triggers a refresh (if a RefreshFn
// is wired in).
func NewSession(opts SessionOptions) *Session {
	s := &Session{refresh: opts.RefreshFn}
	if opts.AccessToken != "" {
		s.data = &ProfileData{
			AccessToken:  opts.AccessToken,
			ExpiresAt:    opts.ExpiresAt,
			RefreshToken: opts.RefreshToken,
			Issuer:       opts.Issuer,
			ClientID:     opts.ClientID,
			Scope:        opts.Scope,
		}
	}
	return s
}

// Data returns a snapshot of the current profile (or nil if none).
func (s *Session) Data() *ProfileData {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.data == nil {
		return nil
	}
	cp := *s.data
	return &cp
}

// SetData replaces the current profile snapshot.
func (s *Session) SetData(d ProfileData) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := d
	s.data = &cp
}

// IsExpired reports whether the current token is expired (or absent).
func (s *Session) IsExpired() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.data == nil {
		return true
	}
	if s.data.ExpiresAt == 0 {
		return false
	}
	return time.Now().Unix() >= s.data.ExpiresAt
}

// WillExpireSoon reports whether the token expires within bufferSec
// seconds. Empty/zero ExpiresAt is treated as long-lived (false).
func (s *Session) WillExpireSoon(bufferSec int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.data == nil {
		return true
	}
	if s.data.ExpiresAt == 0 {
		return false
	}
	return time.Now().Unix()+bufferSec >= s.data.ExpiresAt
}

// Refresh runs the wired RefreshFn under a single-flight lock so
// concurrent callers share one network roundtrip. Returns the
// RefreshFn's error verbatim if it fails. No-op when no RefreshFn
// was wired in (long-lived token mode).
func (s *Session) Refresh() error {
	s.mu.Lock()
	if s.refresh == nil {
		s.mu.Unlock()
		return nil
	}
	if s.inFlight != nil {
		ch := s.inFlight
		s.mu.Unlock()
		<-ch
		s.mu.Lock()
		err := s.lastErr
		s.mu.Unlock()
		return err
	}
	ch := make(chan struct{})
	s.inFlight = ch
	current := *s.data
	if s.data == nil {
		current = ProfileData{}
	}
	s.mu.Unlock()

	newData, err := s.refresh(current)

	s.mu.Lock()
	if err == nil {
		cp := newData
		s.data = &cp
	}
	s.lastErr = err
	s.inFlight = nil
	s.mu.Unlock()
	close(ch)
	return err
}
