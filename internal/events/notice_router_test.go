package events

import (
	"testing"

	"github.com/amjil/mgl-event-bus/pkg/event"
)

func TestBuildNoticeContent_GenericExtractionAndXSSGuard(t *testing.T) {
	t.Parallel()

	evt, err := event.New("mgl.app.item.submitted", "external-app", 1, map[string]any{
		"item": map[string]any{
			"title": "Sample Title",
		},
		"url": "https://example.amjil.net/review/42",
	})
	if err != nil {
		t.Fatalf("event.New: %v", err)
	}

	var data map[string]any
	_ = evt.UnmarshalData(&data)

	content := buildNoticeContent(evt, data, RouteRule{
		TitleField:   "item.title",
		BodyTemplate: "Notice for {{ item.title }}",
		LinkField:    "url",
		LinkLabel:    "Open",
	})

	if content["title"] != "Sample Title" {
		t.Fatalf("title = %v, want Sample Title", content["title"])
	}
	if content["text"] != "Notice for Sample Title" {
		t.Fatalf("text = %v, want Notice for Sample Title", content["text"])
	}
	if content["link_url"] != "https://example.amjil.net/review/42" || content["link_label"] != "Open" {
		t.Fatalf("unexpected link fields: %+v", content)
	}

	// Disallowed URL schemes (e.g. javascript:) must be stripped.
	data["url"] = "javascript:alert(1)"
	safe := buildNoticeContent(evt, data, RouteRule{LinkField: "url", LinkLabel: "Open"})
	if _, exists := safe["link_url"]; exists {
		t.Fatalf("expected unsafe link_url to be stripped, got %+v", safe)
	}
}

func TestMatchNATSSubject(t *testing.T) {
	t.Parallel()

	cases := []struct {
		subject, pattern string
		want             bool
	}{
		{"mgl.a.b.created", "mgl.a.b.created", true},
		{"mgl.a.b.created", "mgl.a.*.created", true},
		{"mgl.a.b.created", "mgl.a.>", true},
		{"mgl.a.b.created", "mgl.c.>", false},
		{"mgl.a", "mgl.a.>", false},
	}
	for _, tc := range cases {
		if got := matchNATSSubject(tc.subject, tc.pattern); got != tc.want {
			t.Fatalf("matchNATSSubject(%q, %q) = %v, want %v", tc.subject, tc.pattern, got, tc.want)
		}
	}
}
