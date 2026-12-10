package preview

import (
	"context"
	"encoding/json"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"xamt-server/internal/netguard"
	"xamt-server/internal/ws"
)

var (
	urlExtractRe = regexp.MustCompile(`https?://[^\s<>"']+`)
	metaTagRe    = regexp.MustCompile(`(?is)<meta\s+[^>]+>`)
	attrRe       = regexp.MustCompile(`(?is)(property|name|content)\s*=\s*["']([^"']*)["']`)
	titleTagRe   = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
	bvidRe       = regexp.MustCompile(`BV[0-9A-Za-z]{10}`)
)

type Fetcher struct {
	pool   *pgxpool.Pool
	hub    *ws.Hub
	client *http.Client
	sem    chan struct{}
}

func NewFetcher(pool *pgxpool.Pool, hub *ws.Hub) *Fetcher {
	return &Fetcher{
		pool:   pool,
		hub:    hub,
		client: netguard.NewSafeClient(6*time.Second, false),
		sem:    make(chan struct{}, 8),
	}
}

// Enqueue inspects plainText for the first URL and enriches link_preview asynchronously.
func (f *Fetcher) Enqueue(channelID, messageID, plainText string, onUpdated func(ctx context.Context, msgID string)) {
	rawURL := urlExtractRe.FindString(plainText)
	if rawURL == "" {
		return
	}
	rawURL = strings.TrimRight(rawURL, ".,!?;:)")

	go func() {
		f.sem <- struct{}{}
		defer func() { <-f.sem }()

		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()

		preview := f.fetchPreview(ctx, rawURL)
		if preview == nil {
			return
		}
		rawJSON, err := json.Marshal(preview)
		if err != nil {
			return
		}

		if _, err := f.pool.Exec(ctx, `
			UPDATE messages SET link_preview = $2, updated_at = NOW()
			WHERE id = $1 AND deleted_at IS NULL
		`, messageID, rawJSON); err != nil {
			return
		}
		if onUpdated != nil {
			onUpdated(ctx, messageID)
		}
	}()
}

func (f *Fetcher) fetchPreview(ctx context.Context, rawURL string) map[string]any {
	parsed, err := netguard.ValidateURL(rawURL, false)
	if err != nil {
		return nil
	}

	preview := map[string]any{
		"url":           parsed.String(),
		"safe_page_url": parsed.String(),
	}

	if iframe := detectVideoIframe(parsed); iframe != "" {
		preview["iframe_src"] = iframe
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil
	}
	req.Header.Set("User-Agent", "Xamt-LinkPreview/1.0")
	req.Header.Set("Accept", "text/html,application/xhtml+xml")

	resp, err := f.client.Do(req)
	if err != nil {
		if _, hasVideo := preview["iframe_src"]; hasVideo {
			return preview
		}
		return nil
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil
	}
	if !strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "text/html") {
		return nil
	}

	bodyBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
	body := string(bodyBytes)

	og := parseOpenGraph(body)
	if og["title"] != "" {
		preview["title"] = og["title"]
	}
	if og["description"] != "" {
		preview["description"] = og["description"]
	}
	if img := og["image"]; img != "" {
		if abs := resolveMaybeRelative(parsed, img); abs != "" {
			if _, err := netguard.ValidateURL(abs, false); err == nil {
				preview["image"] = abs
				preview["safe_image_url"] = abs
			}
		}
	}

	if preview["title"] == nil && preview["iframe_src"] == nil {
		return nil
	}
	return preview
}

func resolveMaybeRelative(base *url.URL, ref string) string {
	u, err := url.Parse(ref)
	if err != nil {
		return ""
	}
	return base.ResolveReference(u).String()
}

func detectVideoIframe(u *url.URL) string {
	host := strings.ToLower(u.Hostname())
	switch {
	case host == "youtu.be":
		vid := strings.Trim(u.Path, "/")
		if vid != "" {
			return "https://www.youtube-nocookie.com/embed/" + url.PathEscape(vid)
		}
	case strings.HasSuffix(host, "youtube.com"):
		if vid := u.Query().Get("v"); vid != "" {
			return "https://www.youtube-nocookie.com/embed/" + url.PathEscape(vid)
		}
	case strings.HasSuffix(host, "bilibili.com"):
		if bvid := bvidRe.FindString(u.Path); bvid != "" {
			return "https://player.bilibili.com/player.html?bvid=" + bvid + "&high_quality=1&autoplay=0"
		}
	}
	return ""
}

func parseOpenGraph(doc string) map[string]string {
	out := make(map[string]string)
	for _, tag := range metaTagRe.FindAllString(doc, 64) {
		var key, val string
		for _, m := range attrRe.FindAllStringSubmatch(tag, -1) {
			attrName := strings.ToLower(m[1])
			attrVal := html.UnescapeString(strings.TrimSpace(m[2]))
			if attrName == "property" || attrName == "name" {
				key = strings.ToLower(attrVal)
			} else if attrName == "content" {
				val = attrVal
			}
		}
		if key == "" || val == "" {
			continue
		}
		switch key {
		case "og:title", "twitter:title":
			if out["title"] == "" {
				out["title"] = val
			}
		case "og:description", "description", "twitter:description":
			if out["description"] == "" {
				out["description"] = val
			}
		case "og:image", "twitter:image":
			if out["image"] == "" {
				out["image"] = val
			}
		}
	}
	if out["title"] == "" {
		if m := titleTagRe.FindStringSubmatch(doc); len(m) > 1 {
			out["title"] = html.UnescapeString(strings.TrimSpace(m[1]))
		}
	}
	return out
}
