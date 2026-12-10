package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// ExpectedColumn describes a column and its normalized SQL type expected by backend-go.
// Allowed normalized types: "uuid", "text", "int", "bool", "bytea", "jsonb", "timestamp", "array", "any".
type ExpectedColumn struct {
	Name string
	Type string
}

// goSchemaContract lists every table/column referenced by Go SQL queries.
// Names follow the live Phoenix migrations (not the early draft aliases).
var goSchemaContract = map[string][]ExpectedColumn{
	"users": {
		{Name: "id", Type: "uuid"},
		{Name: "username", Type: "text"},
		{Name: "display_name", Type: "text"},
		{Name: "avatar", Type: "text"},
		{Name: "bio", Type: "text"},
		{Name: "status_emoji", Type: "text"},
		{Name: "status_text", Type: "text"},
		{Name: "global_role", Type: "text"},
		{Name: "is_bot", Type: "bool"},
		{Name: "confirmed_at", Type: "timestamp"},
		{Name: "inserted_at", Type: "timestamp"},
		{Name: "updated_at", Type: "timestamp"},
	},
	"users_tokens": {
		{Name: "user_id", Type: "uuid"},
		{Name: "token", Type: "bytea"},
		{Name: "context", Type: "text"},
		{Name: "authenticated_at", Type: "timestamp"},
		{Name: "inserted_at", Type: "timestamp"},
	},
	"user_identities": {
		{Name: "id", Type: "uuid"},
		{Name: "user_id", Type: "uuid"},
		{Name: "provider", Type: "text"},
		{Name: "issuer", Type: "text"},
		{Name: "subject", Type: "text"},
		{Name: "provider_username", Type: "text"},
		{Name: "inserted_at", Type: "timestamp"},
		{Name: "updated_at", Type: "timestamp"},
	},
	"servers": {
		{Name: "id", Type: "uuid"},
		{Name: "name", Type: "text"},
		{Name: "slug", Type: "text"},
		{Name: "description", Type: "text"},
		{Name: "icon", Type: "text"},
		{Name: "visibility", Type: "text"},
		{Name: "owner_id", Type: "uuid"},
		{Name: "inserted_at", Type: "timestamp"},
		{Name: "updated_at", Type: "timestamp"},
	},
	"server_members": {
		{Name: "id", Type: "uuid"},
		{Name: "server_id", Type: "uuid"},
		{Name: "user_id", Type: "uuid"},
		{Name: "role", Type: "text"},
		{Name: "nickname", Type: "text"},
		{Name: "permissions", Type: "int"},
		{Name: "joined_at", Type: "timestamp"},
		{Name: "inserted_at", Type: "timestamp"},
		{Name: "updated_at", Type: "timestamp"},
	},
	"channels": {
		{Name: "id", Type: "uuid"},
		{Name: "server_id", Type: "uuid"},
		{Name: "name", Type: "text"},
		{Name: "slug", Type: "text"},
		{Name: "type", Type: "text"},
		{Name: "position", Type: "int"},
		{Name: "inserted_at", Type: "timestamp"},
		{Name: "updated_at", Type: "timestamp"},
	},
	"channel_reads": {
		{Name: "user_id", Type: "uuid"},
		{Name: "channel_id", Type: "uuid"},
		{Name: "last_read_message_id", Type: "uuid"},
		{Name: "last_read_at", Type: "timestamp"},
		{Name: "inserted_at", Type: "timestamp"},
		{Name: "updated_at", Type: "timestamp"},
	},
	"messages": {
		{Name: "id", Type: "uuid"},
		{Name: "channel_id", Type: "uuid"},
		{Name: "user_id", Type: "uuid"},
		{Name: "content", Type: "jsonb"},
		{Name: "content_type", Type: "text"},
		{Name: "content_html", Type: "text"},
		{Name: "search_text", Type: "text"},
		{Name: "link_preview", Type: "jsonb"},
		{Name: "reply_to_id", Type: "uuid"},
		{Name: "is_pinned", Type: "bool"},
		{Name: "deleted_at", Type: "timestamp"},
		{Name: "inserted_at", Type: "timestamp"},
		{Name: "updated_at", Type: "timestamp"},
	},
	"message_reactions": {
		{Name: "id", Type: "uuid"},
		{Name: "message_id", Type: "uuid"},
		{Name: "user_id", Type: "uuid"},
		{Name: "emoji", Type: "text"},
		{Name: "inserted_at", Type: "timestamp"},
		{Name: "updated_at", Type: "timestamp"},
	},
	"bookmarks": {
		{Name: "id", Type: "uuid"},
		{Name: "message_id", Type: "uuid"},
		{Name: "user_id", Type: "uuid"},
		{Name: "inserted_at", Type: "timestamp"},
		{Name: "updated_at", Type: "timestamp"},
	},
	"polls": {
		{Name: "id", Type: "uuid"},
		{Name: "message_id", Type: "uuid"},
		{Name: "question", Type: "text"},
		{Name: "allow_multiple", Type: "bool"},
		{Name: "results_open", Type: "bool"},
		{Name: "inserted_at", Type: "timestamp"},
		{Name: "updated_at", Type: "timestamp"},
	},
	"poll_options": {
		{Name: "id", Type: "uuid"},
		{Name: "poll_id", Type: "uuid"},
		{Name: "text", Type: "text"},
		{Name: "position", Type: "int"},
		{Name: "votes_count", Type: "int"},
	},
	"poll_votes": {
		{Name: "id", Type: "uuid"},
		{Name: "poll_id", Type: "uuid"},
		{Name: "poll_option_id", Type: "uuid"},
		{Name: "user_id", Type: "uuid"},
		{Name: "inserted_at", Type: "timestamp"},
	},
	"server_invites": {
		{Name: "id", Type: "uuid"},
		{Name: "server_id", Type: "uuid"},
		{Name: "created_by_id", Type: "uuid"},
		{Name: "code", Type: "text"},
		{Name: "uses", Type: "int"},
		{Name: "max_uses", Type: "int"},
		{Name: "expires_at", Type: "timestamp"},
		{Name: "inserted_at", Type: "timestamp"},
		{Name: "updated_at", Type: "timestamp"},
	},
	"upload_grants": {
		{Name: "id", Type: "uuid"},
		{Name: "filename", Type: "text"},
		{Name: "server_id", Type: "uuid"},
		{Name: "user_id", Type: "uuid"},
		{Name: "inserted_at", Type: "timestamp"},
		{Name: "updated_at", Type: "timestamp"},
	},
	"audit_logs": {
		{Name: "id", Type: "uuid"},
		{Name: "server_id", Type: "uuid"},
		{Name: "actor_id", Type: "uuid"},
		{Name: "target_user_id", Type: "uuid"},
		{Name: "target_resource_id", Type: "text"},
		{Name: "action", Type: "text"},
		{Name: "reason", Type: "text"},
		{Name: "metadata", Type: "jsonb"},
		{Name: "inserted_at", Type: "timestamp"},
	},
	"bots": {
		{Name: "id", Type: "uuid"},
		{Name: "creator_id", Type: "uuid"},
		{Name: "bot_user_id", Type: "uuid"},
		{Name: "name", Type: "text"},
		{Name: "description", Type: "text"},
		{Name: "avatar_url", Type: "text"},
		{Name: "webhook_url", Type: "text"},
		{Name: "signing_secret", Type: "text"},
		{Name: "requested_scopes", Type: "array"},
		{Name: "status", Type: "text"},
		{Name: "inserted_at", Type: "timestamp"},
		{Name: "updated_at", Type: "timestamp"},
	},
	"bot_installations": {
		{Name: "id", Type: "uuid"},
		{Name: "bot_id", Type: "uuid"},
		{Name: "server_id", Type: "uuid"},
		{Name: "installed_by_id", Type: "uuid"},
		{Name: "status", Type: "text"},
		{Name: "granted_scopes", Type: "array"},
		{Name: "allowed_channel_ids", Type: "array"},
		{Name: "uninstalled_at", Type: "timestamp"},
		{Name: "inserted_at", Type: "timestamp"},
		{Name: "updated_at", Type: "timestamp"},
	},
	"bot_subscriptions": {
		{Name: "id", Type: "uuid"},
		{Name: "bot_installation_id", Type: "uuid"},
		{Name: "event_type", Type: "text"},
		{Name: "filter", Type: "jsonb"},
		{Name: "is_enabled", Type: "bool"},
		{Name: "inserted_at", Type: "timestamp"},
		{Name: "updated_at", Type: "timestamp"},
	},
	"bot_tokens": {
		{Name: "id", Type: "uuid"},
		{Name: "bot_id", Type: "uuid"},
		{Name: "bot_installation_id", Type: "uuid"},
		{Name: "token_prefix", Type: "text"},
		{Name: "token_hash", Type: "bytea"},
		{Name: "scopes", Type: "array"},
		{Name: "last_used_at", Type: "timestamp"},
		{Name: "revoked_at", Type: "timestamp"},
		{Name: "inserted_at", Type: "timestamp"},
	},
	"bot_events": {
		{Name: "id", Type: "uuid"},
		{Name: "bot_id", Type: "uuid"},
		{Name: "bot_installation_id", Type: "uuid"},
		{Name: "server_id", Type: "uuid"},
		{Name: "channel_id", Type: "uuid"},
		{Name: "event_type", Type: "text"},
		{Name: "payload", Type: "jsonb"},
		{Name: "status", Type: "text"},
		{Name: "retry_count", Type: "int"},
		{Name: "max_retries", Type: "int"},
		{Name: "next_attempt_at", Type: "timestamp"},
		{Name: "execution_result", Type: "jsonb"},
		{Name: "delivered_at", Type: "timestamp"},
		{Name: "inserted_at", Type: "timestamp"},
		{Name: "updated_at", Type: "timestamp"},
	},
	"bot_interactions": {
		{Name: "id", Type: "uuid"},
		{Name: "bot_id", Type: "uuid"},
		{Name: "bot_installation_id", Type: "uuid"},
		{Name: "server_id", Type: "uuid"},
		{Name: "channel_id", Type: "uuid"},
		{Name: "message_id", Type: "uuid"},
		{Name: "created_by_user_id", Type: "uuid"},
		{Name: "action_key", Type: "text"},
		{Name: "label", Type: "text"},
		{Name: "payload", Type: "jsonb"},
		{Name: "status", Type: "text"},
		{Name: "expires_at", Type: "timestamp"},
		{Name: "responded_at", Type: "timestamp"},
		{Name: "response_payload", Type: "jsonb"},
		{Name: "inserted_at", Type: "timestamp"},
		{Name: "updated_at", Type: "timestamp"},
	},
}

// schemaSnapshot maps table_name -> column_name -> normalized_type.
type schemaSnapshot map[string]map[string]string

func main() {
	dbURL := flag.String("db", os.Getenv("DATABASE_URL"), "PostgreSQL connection URL (live inspection)")
	migrationsDir := flag.String("migrations", "../priv/repo/migrations", "Path to Phoenix priv/repo/migrations")
	staticOnly := flag.Bool("static", false, "Parse Ecto .exs migrations statically instead of connecting to PostgreSQL")
	flag.Parse()

	var (
		actual schemaSnapshot
		source string
		err    error
	)

	if *staticOnly || strings.TrimSpace(*dbURL) == "" {
		source = "Ecto migrations (" + *migrationsDir + ")"
		actual, err = parseEctoMigrations(*migrationsDir)
	} else {
		source = "PostgreSQL information_schema"
		actual, err = inspectPostgres(*dbURL)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "[ERROR] failed to load schema from %s: %v\n", source, err)
		os.Exit(2)
	}

	fmt.Printf("Checking Go SQL contract (%d tables) against %s...\n\n", len(goSchemaContract), source)
	issues := compareSchemas(goSchemaContract, actual)

	if issues == 0 {
		fmt.Println("[PASS] All expected tables, columns, and SQL types match.")
		os.Exit(0)
	}

	fmt.Printf("\n[FAIL] Found %d schema mismatch(es). Align SQL queries or add a migration before cutover.\n", issues)
	os.Exit(1)
}

func inspectPostgres(dbURL string) (schemaSnapshot, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		return nil, err
	}
	defer pool.Close()

	rows, err := pool.Query(ctx, `
		SELECT table_name, column_name, data_type, udt_name
		FROM information_schema.columns
		WHERE table_schema = 'public'
		ORDER BY table_name, ordinal_position
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	snap := make(schemaSnapshot)
	for rows.Next() {
		var table, col, dataType, udtName string
		if err := rows.Scan(&table, &col, &dataType, &udtName); err != nil {
			return nil, err
		}
		if snap[table] == nil {
			snap[table] = make(map[string]string)
		}
		snap[table][col] = normalizePGType(dataType, udtName)
	}
	return snap, rows.Err()
}

func normalizePGType(dataType, udtName string) string {
	dt := strings.ToLower(dataType)
	udt := strings.ToLower(udtName)
	switch {
	case dt == "array" || strings.HasPrefix(udt, "_"):
		return "array"
	case dt == "uuid":
		return "uuid"
	case dt == "bytea":
		return "bytea"
	case dt == "jsonb" || dt == "json":
		return "jsonb"
	case dt == "boolean":
		return "bool"
	case strings.Contains(dt, "int"):
		return "int"
	case strings.Contains(dt, "timestamp") || dt == "date":
		return "timestamp"
	case strings.Contains(dt, "char") || dt == "text" || udt == "citext":
		return "text"
	default:
		return dt
	}
}

var (
	tableBlockRe = regexp.MustCompile(`^\s*(create|alter)\s+table\(\s*:([a-zA-Z0-9_]+)(.*)`)
	dropTableRe  = regexp.MustCompile(`^\s*drop(?:_if_exists)?\s+table\(\s*:([a-zA-Z0-9_]+)`)
	renameColRe  = regexp.MustCompile(`^\s*rename\s+table\(\s*:([a-zA-Z0-9_]+)\s*\)\s*,\s*:([a-zA-Z0-9_]+)\s*,\s*to:\s*:([a-zA-Z0-9_]+)`)
	addColRe     = regexp.MustCompile(`^\s*(add|add_if_not_exists|modify)\s+:([a-zA-Z0-9_]+)\s*,\s*(.*)$`)
	removeColRe  = regexp.MustCompile(`^\s*remove(?:_if_exists)?\s+:([a-zA-Z0-9_]+)`)
	timestampsRe = regexp.MustCompile(`^\s*timestamps\b(.*)$`)
	defBlockRe   = regexp.MustCompile(`^\s*def\s+(change|up|down)\b`)
)

func parseEctoMigrations(dir string) (schemaSnapshot, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}

	var files []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".exs") {
			files = append(files, e.Name())
		}
	}
	sort.Strings(files)
	if len(files) == 0 {
		return nil, fmt.Errorf("no .exs migration files found in %s", dir)
	}

	snap := make(schemaSnapshot)

	for _, name := range files {
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return nil, err
		}

		currentTable := ""
		pendingCol := ""
		pendingSpec := ""
		skipDepth := 0 // >0 while inside def down do ... end
		flushPending := func() {
			if currentTable != "" && pendingCol != "" {
				snap[currentTable][pendingCol] = normalizeEctoType(pendingSpec)
			}
			pendingCol, pendingSpec = "", ""
		}
		addComplete := func(spec string) bool {
			s := strings.TrimSpace(spec)
			return s != "" && countOpenParens(s) == 0 && !strings.HasSuffix(s, ",")
		}

		for _, line := range strings.Split(string(raw), "\n") {
			trimmed := strings.TrimSpace(line)
			if trimmed == "" || strings.HasPrefix(trimmed, "#") {
				continue
			}

			if m := defBlockRe.FindStringSubmatch(line); m != nil {
				flushPending()
				currentTable = ""
				if m[1] == "down" {
					skipDepth = 1
				} else {
					skipDepth = 0
				}
				continue
			}
			if skipDepth > 0 {
				if strings.HasSuffix(trimmed, " do") || strings.Contains(trimmed, " do ") {
					skipDepth++
				}
				if trimmed == "end" {
					skipDepth--
				}
				continue
			}

			if currentTable != "" && pendingCol != "" {
				if pendingSpec == "" {
					pendingSpec = trimmed
				} else {
					pendingSpec += " " + trimmed
				}
				if addComplete(pendingSpec) {
					flushPending()
				}
				continue
			}

			if currentTable == "" {
				if m := dropTableRe.FindStringSubmatch(line); m != nil {
					delete(snap, m[1])
					continue
				}
				if m := renameColRe.FindStringSubmatch(line); m != nil {
					tbl, oldCol, newCol := m[1], m[2], m[3]
					if cols := snap[tbl]; cols != nil {
						if t, ok := cols[oldCol]; ok {
							delete(cols, oldCol)
							cols[newCol] = t
						}
					}
					continue
				}
				if m := tableBlockRe.FindStringSubmatch(line); m != nil {
					action, tbl, rest := m[1], m[2], m[3]
					currentTable = tbl
					if snap[tbl] == nil {
						snap[tbl] = make(map[string]string)
					}
					if action == "create" && !strings.Contains(rest, "primary_key: false") {
						snap[tbl]["id"] = "uuid"
					}
					continue
				}
				continue
			}

			if trimmed == "end" {
				flushPending()
				currentTable = ""
				continue
			}

			if m := addColRe.FindStringSubmatch(line); m != nil {
				colName := m[2]
				colSpec := strings.TrimSpace(m[3])
				if addComplete(colSpec) {
					snap[currentTable][colName] = normalizeEctoType(colSpec)
				} else {
					pendingCol = colName
					pendingSpec = strings.TrimSuffix(colSpec, ",")
					pendingSpec = strings.TrimSpace(pendingSpec)
					if addComplete(pendingSpec) {
						flushPending()
					}
				}
				continue
			}
			if m := removeColRe.FindStringSubmatch(line); m != nil {
				delete(snap[currentTable], m[1])
				continue
			}
			if m := timestampsRe.FindStringSubmatch(line); m != nil {
				opts := m[1]
				if !strings.Contains(opts, "inserted_at: false") {
					snap[currentTable]["inserted_at"] = "timestamp"
				}
				if !strings.Contains(opts, "updated_at: false") {
					snap[currentTable]["updated_at"] = "timestamp"
				}
			}
		}
	}

	return snap, nil
}

func countOpenParens(s string) int {
	n := 0
	for _, r := range s {
		switch r {
		case '(':
			n++
		case ')':
			n--
		}
	}
	return n
}

func normalizeEctoType(spec string) string {
	s := strings.ToLower(strings.TrimSpace(spec))
	switch {
	case strings.HasPrefix(s, "{:array"):
		return "array"
	case strings.HasPrefix(s, "references("):
		if strings.Contains(s, "type: :id") || strings.Contains(s, "type: :bigint") {
			return "int"
		}
		return "uuid"
	case strings.HasPrefix(s, ":binary_id"), strings.HasPrefix(s, ":uuid"):
		return "uuid"
	case strings.HasPrefix(s, ":binary"):
		return "bytea"
	case strings.HasPrefix(s, ":map"), strings.HasPrefix(s, ":jsonb"), strings.HasPrefix(s, ":json"):
		return "jsonb"
	case strings.HasPrefix(s, ":boolean"):
		return "bool"
	case strings.HasPrefix(s, ":integer"), strings.HasPrefix(s, ":bigint"), strings.HasPrefix(s, ":smallint"):
		return "int"
	case strings.HasPrefix(s, ":utc_datetime"), strings.HasPrefix(s, ":naive_datetime"), strings.HasPrefix(s, ":date"):
		return "timestamp"
	case strings.HasPrefix(s, ":string"), strings.HasPrefix(s, ":text"), strings.HasPrefix(s, ":citext"):
		return "text"
	default:
		return "any"
	}
}

func compareSchemas(expected map[string][]ExpectedColumn, actual schemaSnapshot) int {
	issues := 0

	tables := make([]string, 0, len(expected))
	for t := range expected {
		tables = append(tables, t)
	}
	sort.Strings(tables)

	for _, table := range tables {
		actualCols, exists := actual[table]
		if !exists {
			issues++
			fmt.Printf("[MISSING TABLE] %s\n", table)
			continue
		}

		tableIssues := 0
		for _, col := range expected[table] {
			actualType, ok := actualCols[col.Name]
			if !ok {
				issues++
				tableIssues++
				fmt.Printf("  [MISSING COL]  %s.%s (expected type: %s)\n", table, col.Name, col.Type)
				continue
			}
			if col.Type != "any" && actualType != "any" && actualType != col.Type {
				issues++
				tableIssues++
				fmt.Printf("  [TYPE DIFF]    %s.%s (Go expects %s, actual is %s)\n", table, col.Name, col.Type, actualType)
			}
		}

		if tableIssues > 0 {
			names := make([]string, 0, len(actualCols))
			for k := range actualCols {
				names = append(names, k)
			}
			slices.Sort(names)
			fmt.Printf("    -> Actual columns in %s: %s\n", table, strings.Join(names, ", "))
		}
	}

	return issues
}
