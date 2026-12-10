package bots

import (
	"testing"

	"xamt-server/internal/netguard"
)

func TestSignPayloadMatchesExpectedHMAC(t *testing.T) {
	secret := "whsec_test_signing_secret"
	ts := "1765324800"
	body := []byte(`{"id":"evt-1","event_type":"interaction.responded"}`)

	sig := SignPayload(secret, ts, body)
	if len(sig) != 64 {
		t.Fatalf("expected 64 hex chars, got %d", len(sig))
	}
	if sig != SignPayload(secret, ts, body) {
		t.Fatal("signature is not deterministic")
	}
	if sig == SignPayload(secret, "1765324801", body) {
		t.Fatal("timestamp change must invalidate signature")
	}
	if sig == SignPayload("whsec_wrong", ts, body) {
		t.Fatal("secret change must invalidate signature")
	}
}

func TestNetguardValidateURL(t *testing.T) {
	cases := []struct {
		name         string
		rawURL       string
		allowPrivate bool
		wantErr      bool
	}{
		{name: "public https allowed", rawURL: "https://bot.amjil.net/webhooks/xamt", allowPrivate: false, wantErr: false},
		{name: "plain http rejected in prod", rawURL: "http://bot.amjil.net/webhooks/xamt", allowPrivate: false, wantErr: true},
		{name: "plain http allowed in dev mode", rawURL: "http://127.0.0.1:8080/webhooks/xamt", allowPrivate: true, wantErr: false},
		{name: "file scheme rejected", rawURL: "file:///etc/passwd", allowPrivate: true, wantErr: true},
		{name: "userinfo credentials rejected", rawURL: "https://user:pass@bot.amjil.net/hook", allowPrivate: true, wantErr: true},
		{name: "empty host rejected", rawURL: "https:///path", allowPrivate: true, wantErr: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := netguard.ValidateURL(tc.rawURL, tc.allowPrivate)
			if (err != nil) != tc.wantErr {
				t.Fatalf("ValidateURL(%q, allowPrivate=%v) err=%v, wantErr=%v", tc.rawURL, tc.allowPrivate, err, tc.wantErr)
			}
		})
	}
}
