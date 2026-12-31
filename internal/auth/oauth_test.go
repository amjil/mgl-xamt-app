package auth

import "testing"

func TestSanitizeNext(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		"":                              "/",
		"/":                             "/",
		"/servers/abc/channels/def":     "/servers/abc/channels/def",
		"/servers/abc?message_id=123":   "/servers/abc?message_id=123",
		"//evil.example.com":            "/",
		"/\\evil.example.com":           "/",
		"https://evil.example.com/path": "/",
		"/servers/../admin":             "/",
		"/servers/abc\r\nSet-Cookie: x": "/",
	}
	for input, want := range cases {
		if got := sanitizeNext(input); got != want {
			t.Errorf("sanitizeNext(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestSanitizeAvatarURL(t *testing.T) {
	t.Parallel()

	if got := sanitizeAvatarURL("https://storage.amjil.net/a.png"); got != "https://storage.amjil.net/a.png" {
		t.Fatalf("unexpected https avatar: %q", got)
	}
	if got := sanitizeAvatarURL("/api/v1/assets/1/file"); got != "/api/v1/assets/1/file" {
		t.Fatalf("unexpected relative avatar: %q", got)
	}
	if got := sanitizeAvatarURL("javascript:alert(1)"); got != "" {
		t.Fatalf("expected javascript url rejected, got %q", got)
	}
	if got := sanitizeAvatarURL("//evil.example.com/a.png"); got != "" {
		t.Fatalf("expected protocol-relative url rejected, got %q", got)
	}
}
