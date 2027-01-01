package server

import (
	"regexp"
	"testing"
)

func TestRandomInviteCode(t *testing.T) {
	t.Parallel()

	re := regexp.MustCompile(`^[A-Z2-7]{13}$`)
	seen := make(map[string]struct{}, 64)
	for i := 0; i < 64; i++ {
		code := randomInviteCode()
		if !re.MatchString(code) {
			t.Fatalf("unexpected invite code format: %q", code)
		}
		if _, dup := seen[code]; dup {
			t.Fatalf("duplicate invite code generated: %q", code)
		}
		seen[code] = struct{}{}
	}
}
