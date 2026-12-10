package auth

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"xamt-server/internal/config"
)

func TestHashTokenDeterministic(t *testing.T) {
	raw := "xamt_cli_example_token_value"
	h1 := HashTokenHex(raw)
	h2 := HashTokenHex(raw)

	if len(h1) != 64 {
		t.Fatalf("expected 64-char sha256 hex digest, got len=%d (%q)", len(h1), h1)
	}
	if h1 != h2 {
		t.Fatalf("hash mismatch: %q vs %q", h1, h2)
	}
	if h1 == HashTokenHex(raw+"_different") {
		t.Fatal("distinct tokens produced identical hash")
	}
}

func TestOIDCTakeTxnAtomicSingleUse(t *testing.T) {
	svc := NewMglOIDCService(&config.Config{}, nil, nil)

	state := "state-race-test-123"
	svc.putTxn(oidcTransaction{
		Purpose:     "login",
		State:       state,
		Nonce:       "nonce-1",
		Verifier:    "verifier-1",
		RedirectURI: "http://localhost:5173/auth/callback",
		ExpiresAt:   time.Now().UTC().Add(5 * time.Minute),
	})

	const workers = 16
	start := make(chan struct{})
	var okCount atomic.Int32
	var invalidCount atomic.Int32
	var wg sync.WaitGroup

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			txn, err := svc.takeTxn(state)
			if err == nil && txn.Nonce == "nonce-1" {
				okCount.Add(1)
				return
			}
			if errors.Is(err, ErrInvalidOIDCState) {
				invalidCount.Add(1)
			}
		}()
	}

	close(start)
	wg.Wait()

	if okCount.Load() != 1 {
		t.Fatalf("expected exactly 1 caller to consume OIDC state, got %d", okCount.Load())
	}
	if invalidCount.Load() != workers-1 {
		t.Fatalf("expected %d callers to receive ErrInvalidOIDCState, got %d", workers-1, invalidCount.Load())
	}
}

func TestOIDCTakeTxnExpired(t *testing.T) {
	svc := NewMglOIDCService(&config.Config{}, nil, nil)

	svc.putTxn(oidcTransaction{
		Purpose:   "login",
		State:     "expired-state",
		ExpiresAt: time.Now().UTC().Add(-1 * time.Second),
	})

	_, err := svc.takeTxn("expired-state")
	if !errors.Is(err, ErrOIDCExpired) {
		t.Fatalf("expected ErrOIDCExpired, got %v", err)
	}

	// Second lookup must report invalid state because takeTxn deleted the entry
	_, err = svc.takeTxn("expired-state")
	if !errors.Is(err, ErrInvalidOIDCState) {
		t.Fatalf("expected ErrInvalidOIDCState on replay, got %v", err)
	}
}

func TestOIDCAuthorizeURLGuards(t *testing.T) {
	disabledSvc := NewMglOIDCService(&config.Config{}, nil, nil)
	if _, _, _, err := disabledSvc.AuthorizeURL(context.Background(), "http://localhost:5173/auth/callback"); !errors.Is(err, ErrMglIDDisabled) {
		t.Fatalf("expected ErrMglIDDisabled, got %v", err)
	}

	enabledSvc := NewMglOIDCService(&config.Config{
		MglIDIssuer:         "https://id.example.test",
		MglIDClientID:       "xamt-client",
		MglIDClientSecret:   "xamt-secret",
		MglIDRedirectURI:    "http://100.64.0.8:4002/auth/mgl/callback",
		AllowedRedirectURIs: []string{"http://100.64.0.8:5173/auth/callback", "http://localhost:5173/auth/callback"},
	}, nil, nil)

	if _, _, _, err := enabledSvc.AuthorizeURL(context.Background(), "https://evil.example/callback"); !errors.Is(err, ErrInvalidRedirectURI) {
		t.Fatalf("expected ErrInvalidRedirectURI for non-whitelisted URI, got %v", err)
	}

	if !enabledSvc.IsAllowedRedirectURI("http://100.64.0.8:5173/auth/callback") {
		t.Fatal("expected Tailscale SPA callback to be allow-listed")
	}
}
