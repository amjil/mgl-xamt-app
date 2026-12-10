import Config

# Configure your database
# C locale: the text-search parser treats every non-ASCII character as a letter.
# en_US.UTF-8 on macOS classifies traditional Mongolian as spaces, so to_tsvector
# stores no lexemes. template0 is required when the locale differs from template1.
config :xamt, Xamt.Repo,
  username: System.get_env("PGUSER", "amjil"),
  password: System.get_env("PGPASSWORD", ""),
  hostname: "localhost",
  database: "xamt_dev",
  stacktrace: true,
  show_sensitive_data_on_connection_error: true,
  pool_size: 10,
  template: "template0",
  lc_collate: "C",
  lc_ctype: "C"

# For development, we disable any cache and enable
# debugging and code reloading.
#
# The watchers configuration can be used to run external
# watchers to your application. For example, we can use it
# to bundle .js and .css sources.
config :xamt, XamtWeb.Endpoint,
  # Bind all interfaces so other machines on the network can reach the server.
  http: [ip: {0, 0, 0, 0}, port: 4002],
  check_origin: false,
  code_reloader: true,
  debug_errors: true,
  secret_key_base: "zKZR2FJS03oxe5/aL5FJtYXV4BwvA7urvDhNg5bCblUc/5nwvpMW8ufG1hH7UHRu",
  watchers: [
    esbuild: {Esbuild, :install_and_run, [:xamt, ~w(--sourcemap=inline --watch)]},
    tailwind: {Tailwind, :install_and_run, [:xamt, ~w(--watch)]}
  ]

# Reload browser tabs when matching files change.
config :xamt, XamtWeb.Endpoint,
  live_reload: [
    web_console_logger: true,
    patterns: [
      # Static assets, except user uploads
      ~r"priv/static/(?!uploads/).*\.(js|css|png|jpeg|jpg|gif|svg)$",
      # Gettext translations
      ~r"priv/gettext/.*\.po$",
      # Router, Controllers, LiveViews and LiveComponents
      ~r"lib/xamt_web/router\.ex$",
      ~r"lib/xamt_web/(controllers|live|components)/.*\.(ex|heex)$"
    ]
  ]

# Enable dev routes for dashboard and mailbox
config :xamt, dev_routes: true

# SPA / native OIDC callback allow-list (prefer Tailscale host 100.64.0.8, not 127.0.0.1).
config :xamt, Xamt.MglId,
  client_redirect_uris: [
    "http://100.64.0.8:5173/auth/callback",
    "http://localhost:5173/auth/callback",
    "xamt://auth/callback"
  ]

# Allow webhook delivery to loopback / private IPs so a local xamt-bot
# (e.g. http://127.0.0.1:4001/webhooks/xamt/:id) can receive events.
config :xamt, Xamt.Bots.DeliveryWorker, allow_private_hosts: true

# Uploads: export XAMT_S3_* then start the server, e.g.
#   export XAMT_S3_ENDPOINT=http://127.0.0.1:8333
#   export XAMT_S3_BUCKET=xamt
#   export XAMT_S3_ACCESS_KEY=...
#   export XAMT_S3_SECRET_KEY=...
#   mix phx.server
# Without them, files fall back to priv/uploads (Local adapter).

# Candidate backend for mgl-web-ime. Empty is same-origin (`baseUrl: ""`,
# so `/api/next_word/` hits the page host). Set XAMT_IME_BASE_URL to a
# full URL for a direct backend, or "local" for the bundled dictionary.
config :xamt, :ime_base_url, System.get_env("XAMT_IME_BASE_URL", "100.64.0.8:3003")

# Do not include metadata nor timestamps in development logs
config :logger, :default_formatter, format: "[$level] $message\n"

# Set a higher stacktrace during development. Avoid configuring such
# in production as building large stacktraces may be expensive.
config :phoenix, :stacktrace_depth, 20

# Initialize plugs at runtime for faster development compilation
config :phoenix, :plug_init_mode, :runtime

config :phoenix_live_view,
  # Include debug annotations and locations in rendered markup.
  # Changing this configuration will require mix clean and a full recompile.
  debug_heex_annotations: true,
  debug_attributes: true,
  # Enable helpful, but potentially expensive runtime checks
  enable_expensive_runtime_checks: true

# Disable swoosh api client as it is only required for production adapters.
config :swoosh, :api_client, false
