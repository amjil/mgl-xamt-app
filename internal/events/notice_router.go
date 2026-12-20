package events

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"regexp"
	"strings"

	busclient "github.com/amjil/mgl-event-bus/pkg/client"
	"github.com/amjil/mgl-event-bus/pkg/consumer"
	"github.com/amjil/mgl-event-bus/pkg/event"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"xamt/internal/messagingclient"
)

var templateVarRe = regexp.MustCompile(`\{\{\s*([a-zA-Z0-9_.-]+)\s*\}\}`)

// RoutesFile is the declarative JSON schema mapping external event-bus subjects to channel notices.
type RoutesFile struct {
	Routes []RouteRule `json:"routes"`
}

type RouteRule struct {
	Name             string   `json:"name"`
	Label            string   `json:"label,omitempty"`
	Stream           string   `json:"stream"`
	AdminOnly        bool     `json:"admin_only,omitempty"`
	Subjects         []string `json:"subjects"`
	TargetChannelIDs []string `json:"target_channel_ids,omitempty"`
	TitleField       string   `json:"title_field,omitempty"`
	TitleTemplate    string   `json:"title_template,omitempty"`
	BodyField        string   `json:"body_field,omitempty"`
	BodyTemplate     string   `json:"body_template,omitempty"`
	LinkField        string   `json:"link_field,omitempty"`
	LinkLabel        string   `json:"link_label,omitempty"`
}

// AvailableSubject represents a concrete event-bus subject exposed for channel binding presets.
type AvailableSubject struct {
	Subject   string `json:"subject"`
	Label     string `json:"label"`
	Stream    string `json:"stream"`
	AdminOnly bool   `json:"admin_only,omitempty"`
}

// IsAdminOnlySubject returns true if any admin_only route rule matches concreteSubject.
func (f *RoutesFile) IsAdminOnlySubject(concreteSubject string) bool {
	if f == nil || len(f.Routes) == 0 {
		return false
	}
	subj := strings.TrimSpace(concreteSubject)
	if subj == "" {
		return false
	}
	for _, r := range f.Routes {
		if r.AdminOnly && matchesAnySubject(subj, r.Subjects) {
			return true
		}
	}
	return false
}

// AvailableSubjects returns deduplicated concrete subjects visible to the caller.
// Wildcard NATS patterns ('*', '>') are skipped because channel_integrations binds concrete subjects.
func (f *RoutesFile) AvailableSubjects(isAdmin bool) []AvailableSubject {
	if f == nil || len(f.Routes) == 0 {
		return []AvailableSubject{}
	}

	seen := make(map[string]struct{})
	out := make([]AvailableSubject, 0)
	for _, r := range f.Routes {
		label := strings.TrimSpace(r.Label)
		if label == "" {
			label = strings.TrimSpace(r.Name)
		}
		stream := strings.TrimSpace(r.Stream)
		for _, raw := range r.Subjects {
			subj := strings.TrimSpace(raw)
			if subj == "" {
				continue
			}
			if err := event.ValidateSubject(subj); err != nil {
				continue
			}
			if _, exists := seen[subj]; exists {
				continue
			}
			restricted := r.AdminOnly || f.IsAdminOnlySubject(subj)
			if restricted && !isAdmin {
				continue
			}
			seen[subj] = struct{}{}
			displayLabel := label
			if displayLabel == "" {
				displayLabel = subj
			}
			out = append(out, AvailableSubject{
				Subject:   subj,
				Label:     displayLabel,
				Stream:    stream,
				AdminOnly: restricted,
			})
		}
	}
	return out
}

type compiledRule struct {
	rule           RouteRule
	staticChannels []uuid.UUID
}

func LoadRoutesFile(path string) (*RoutesFile, error) {
	if strings.TrimSpace(path) == "" {
		return &RoutesFile{}, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read event routes config %s: %w", path, err)
	}
	var cfg RoutesFile
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return nil, fmt.Errorf("parse event routes config: %w", err)
	}
	return &cfg, nil
}

// RegisterNoticeRoutes subscribes to all external streams declared in cfg and forwards matching events
// as generic clickable notices to configured and/or dynamically bound Xamt channels.
func RegisterNoticeRoutes(
	ctx context.Context,
	bus *busclient.Client,
	pool *pgxpool.Pool,
	msgCli messagingclient.Client,
	cfg *RoutesFile,
	logger *slog.Logger,
) error {
	if cfg == nil || len(cfg.Routes) == 0 {
		return nil
	}

	byStream := make(map[string][]compiledRule)
	subjectsByStream := make(map[string][]string)
	seenSubjects := make(map[string]map[string]struct{})

	for i, r := range cfg.Routes {
		stream := strings.TrimSpace(r.Stream)
		if stream == "" || len(r.Subjects) == 0 {
			return fmt.Errorf("event route[%d] (%s): stream and subjects are required", i, r.Name)
		}

		var staticIDs []uuid.UUID
		for _, rawID := range r.TargetChannelIDs {
			rawID = strings.TrimSpace(rawID)
			if rawID == "" {
				continue
			}
			uid, err := uuid.Parse(rawID)
			if err != nil {
				return fmt.Errorf("event route[%d] (%s): invalid target_channel_id %q: %w", i, r.Name, rawID, err)
			}
			staticIDs = append(staticIDs, uid)
		}

		byStream[stream] = append(byStream[stream], compiledRule{
			rule:           r,
			staticChannels: staticIDs,
		})

		if seenSubjects[stream] == nil {
			seenSubjects[stream] = make(map[string]struct{})
		}
		for _, subj := range r.Subjects {
			subj = strings.TrimSpace(subj)
			if subj == "" {
				continue
			}
			if _, ok := seenSubjects[stream][subj]; !ok {
				seenSubjects[stream][subj] = struct{}{}
				subjectsByStream[stream] = append(subjectsByStream[stream], subj)
			}
		}
	}

	for stream, rules := range byStream {
		durableName := "xamt_notice_" + strings.ToLower(stream)
		streamRules := rules

		handler := consumer.HandlerFunc(func(ctx context.Context, evt event.Event) error {
			return handleNoticeEvent(ctx, pool, durableName, evt, streamRules, msgCli, logger)
		})

		if _, err := bus.SubscribeDurable(ctx, consumer.Config{
			Stream:         stream,
			DurableName:    durableName,
			FilterSubjects: subjectsByStream[stream],
			Concurrency:    4,
		}, handler); err != nil {
			return fmt.Errorf("subscribe notice stream %s: %w", stream, err)
		}
	}

	return nil
}

// handleNoticeEvent checks idempotency, queries target channels without holding a DB transaction
// across outbound HTTP calls, sends notices with deterministic client_message_id, then marks consumed.
func handleNoticeEvent(
	ctx context.Context,
	pool *pgxpool.Pool,
	durableName string,
	evt event.Event,
	rules []compiledRule,
	msgCli messagingclient.Client,
	logger *slog.Logger,
) error {
	var alreadyConsumed bool
	if err := pool.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM consumed_events
			WHERE event_id = $1 AND consumer_name = $2
		)
	`, evt.ID, durableName).Scan(&alreadyConsumed); err != nil {
		return err
	}
	if alreadyConsumed {
		return nil
	}

	var dataMap map[string]any
	if err := evt.UnmarshalData(&dataMap); err != nil {
		return fmt.Errorf("%w: event data must be a JSON object: %v", consumer.ErrPermanent, err)
	}

	matched := make([]compiledRule, 0, len(rules))
	for _, cr := range rules {
		if matchesAnySubject(evt.Type, cr.rule.Subjects) {
			matched = append(matched, cr)
		}
	}

	if len(matched) > 0 {
		dynamicConvs, err := loadDynamicTargetConversations(ctx, pool, evt.Type)
		if err != nil {
			return err
		}

		for _, cr := range matched {
			staticConvs, err := resolveStaticChannelConversations(ctx, pool, cr.staticChannels)
			if err != nil {
				return err
			}

			// Deduplicate union of static config channels and DB-bound channels.
			targets := make(map[uuid.UUID]struct{}, len(staticConvs)+len(dynamicConvs))
			for _, id := range staticConvs {
				targets[id] = struct{}{}
			}
			for _, id := range dynamicConvs {
				targets[id] = struct{}{}
			}
			if len(targets) == 0 {
				continue
			}

			content := buildNoticeContent(evt, dataMap, cr.rule)
			for convID := range targets {
				clientMsgID := fmt.Sprintf("evt:%s:%s:%s", evt.ID, cr.rule.Name, convID.String())
				if err := msgCli.SendNotice(ctx, convID, clientMsgID, content); err != nil {
					return err
				}
			}

			logger.Info("dispatched event notice to channels",
				"rule", cr.rule.Name,
				"event_id", evt.ID,
				"event_type", evt.Type,
				"channel_count", len(targets),
			)
		}
	}

	_, err := pool.Exec(ctx, `
		INSERT INTO consumed_events (event_id, consumer_name)
		VALUES ($1, $2)
		ON CONFLICT (event_id, consumer_name) DO NOTHING
	`, evt.ID, durableName)
	return err
}

func buildNoticeContent(evt event.Event, data map[string]any, rule RouteRule) map[string]any {
	title := ""
	if rule.TitleTemplate != "" {
		title = renderTemplate(rule.TitleTemplate, data)
	} else if rule.TitleField != "" {
		title = lookupFieldString(data, rule.TitleField)
	}

	text := ""
	if rule.BodyTemplate != "" {
		text = renderTemplate(rule.BodyTemplate, data)
	} else if rule.BodyField != "" {
		text = lookupFieldString(data, rule.BodyField)
	}

	linkURL := ""
	if rule.LinkField != "" {
		candidate := strings.TrimSpace(lookupFieldString(data, rule.LinkField))
		if u, err := url.Parse(candidate); err == nil && (u.Scheme == "http" || u.Scheme == "https") {
			linkURL = candidate
		}
	}

	content := map[string]any{
		"source":     evt.Source,
		"event_type": evt.Type,
		"title":      title,
		"text":       text,
	}
	if linkURL != "" {
		content["link_url"] = linkURL
		content["link_label"] = rule.LinkLabel
	}
	return content
}

func loadDynamicTargetConversations(ctx context.Context, pool *pgxpool.Pool, eventType string) ([]uuid.UUID, error) {
	rows, err := pool.Query(ctx, `
		SELECT c.messaging_conversation_id
		FROM channel_integrations ci
		JOIN channels c ON c.channel_id = ci.channel_id
		WHERE ci.event_subject = $1
		  AND ci.enabled = TRUE
		  AND c.archived_at IS NULL
	`, eventType)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func resolveStaticChannelConversations(ctx context.Context, pool *pgxpool.Pool, channelIDs []uuid.UUID) ([]uuid.UUID, error) {
	if len(channelIDs) == 0 {
		return nil, nil
	}
	rows, err := pool.Query(ctx, `
		SELECT messaging_conversation_id
		FROM channels
		WHERE channel_id = ANY($1) AND archived_at IS NULL
	`, channelIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func renderTemplate(tmpl string, data map[string]any) string {
	return templateVarRe.ReplaceAllStringFunc(tmpl, func(match string) string {
		sub := templateVarRe.FindStringSubmatch(match)
		if len(sub) < 2 {
			return ""
		}
		return lookupFieldString(data, sub[1])
	})
}

func lookupFieldString(data map[string]any, path string) string {
	var cur any = data
	for _, seg := range strings.Split(path, ".") {
		m, ok := cur.(map[string]any)
		if !ok {
			return ""
		}
		cur, ok = m[seg]
		if !ok || cur == nil {
			return ""
		}
	}
	switch v := cur.(type) {
	case string:
		return v
	case float64, bool:
		return fmt.Sprint(v)
	default:
		raw, err := json.Marshal(v)
		if err != nil {
			return ""
		}
		return string(raw)
	}
}

func matchesAnySubject(concrete string, patterns []string) bool {
	for _, p := range patterns {
		if matchNATSSubject(concrete, p) {
			return true
		}
	}
	return false
}

// matchNATSSubject supports concrete tokens plus NATS '*' and '>' wildcards.
func matchNATSSubject(subject, pattern string) bool {
	sToks := strings.Split(subject, ".")
	pToks := strings.Split(pattern, ".")
	for i := 0; i < len(pToks); i++ {
		if pToks[i] == ">" {
			return i < len(sToks)
		}
		if i >= len(sToks) {
			return false
		}
		if pToks[i] != "*" && pToks[i] != sToks[i] {
			return false
		}
	}
	return len(sToks) == len(pToks)
}
