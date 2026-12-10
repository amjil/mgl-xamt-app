import Config

# config/runtime.exs is executed for all environments, including
# during releases. It is executed after compilation and before the
# system starts, so it is typically used to load production configuration
# and secrets from environment variables or elsewhere. Do not define
# any compile-time configuration in here, as it won't be applied.
# The block below contains prod specific runtime configuration.

# ## Using releases
#
# If you use `mix release`, you need to explicitly enable the server
# by passing the PHX_SERVER=true when you start it:
#
#     PHX_SERVER=true bin/xamt start
#
# Alternatively, you can use `mix phx.gen.release` to generate a `bin/server`
# script that automatically sets the env var above.
if System.get_env("PHX_SERVER") do
  config :xamt, XamtWeb.Endpoint, server: true
end

config :xamt, XamtWeb.Endpoint, http: [port: String.to_integer(System.get_env("PORT", "4002"))]

# Object storage for /uploads (SeaweedFS S3 API or any S3-compatible endpoint).
# When unset, the Local adapter keeps files under priv/uploads.
# Tests always stay on Local so CI does not depend on SeaweedFS.
s3_endpoint = System.get_env("XAMT_S3_ENDPOINT")

if s3_endpoint && config_env() != :test do
  config :xamt, Xamt.Storage,
    adapter: Xamt.Storage.S3,
    endpoint: s3_endpoint,
    bucket: System.get_env("XAMT_S3_BUCKET") || raise("XAMT_S3_BUCKET is missing"),
    access_key: System.get_env("XAMT_S3_ACCESS_KEY") || raise("XAMT_S3_ACCESS_KEY is missing"),
    secret_key: System.get_env("XAMT_S3_SECRET_KEY") || raise("XAMT_S3_SECRET_KEY is missing"),
    region: System.get_env("XAMT_S3_REGION", "us-east-1")
end

if base_url = System.get_env("XAMT_IME_BASE_URL") do
  config :xamt, :ime_base_url, base_url
end

config :xamt,
  bot_api_enabled: System.get_env("BOT_API_ENABLED", "true") in ~w(true 1),
  bot_webhook_delivery_enabled:
    System.get_env("BOT_WEBHOOK_DELIVERY_ENABLED", "true") in ~w(true 1)

# Only apply Mgl ID env overrides when explicitly configured so
# config/test.exs (and local defaults) are not wiped to enabled: false.
if System.get_env("MGL_ID_ENABLED") || System.get_env("MGL_ID_CLIENT_ID") do
  mgl_enabled? = System.get_env("MGL_ID_ENABLED", "false") in ~w(true 1)
  mgl_client_id = System.get_env("MGL_ID_CLIENT_ID")
  mgl_client_secret = System.get_env("MGL_ID_CLIENT_SECRET")

  default_issuer =
    if config_env() == :prod, do: "https://id.amjil.net", else: "http://100.64.0.8:4004"

  default_client_redirect_uris = [
    "http://100.64.0.8:5173/auth/callback",
    "http://localhost:5173/auth/callback",
    "xamt://auth/callback"
  ]

  client_redirect_uris =
    case System.get_env("MGL_ID_CLIENT_REDIRECT_URIS") do
      nil ->
        default_client_redirect_uris

      raw ->
        raw
        |> String.split(",", trim: true)
        |> Enum.map(&String.trim/1)
        |> Enum.reject(&(&1 == ""))
        |> then(fn
          [] -> default_client_redirect_uris
          list -> list
        end)
    end

  mgl_opts =
    [
      enabled: mgl_enabled?,
      issuer: System.get_env("MGL_ID_ISSUER", default_issuer),
      client_id: mgl_client_id,
      client_secret: mgl_client_secret,
      redirect_uri:
        System.get_env(
          "MGL_ID_REDIRECT_URI",
          "http://100.64.0.8:4002/auth/mgl/callback"
        ),
      link_redirect_uri:
        System.get_env(
          "MGL_ID_LINK_REDIRECT_URI",
          "http://100.64.0.8:4002/settings/account/identities/mgl/callback"
        ),
      client_redirect_uris: client_redirect_uris,
      scopes: System.get_env("MGL_ID_SCOPES", "openid profile email")
    ]
    |> Enum.reject(fn {_k, v} -> is_nil(v) end)

  config :xamt, Xamt.MglId, mgl_opts

  if mgl_enabled? and (is_nil(mgl_client_id) or mgl_client_id == "") do
    raise "MGL_ID_ENABLED is true but MGL_ID_CLIENT_ID is missing"
  end

  if mgl_enabled? and (is_nil(mgl_client_secret) or mgl_client_secret == "") do
    raise "MGL_ID_ENABLED is true but MGL_ID_CLIENT_SECRET is missing"
  end
end

if max_attempts = System.get_env("BOT_WEBHOOK_MAX_ATTEMPTS") do
  config :xamt, Xamt.Bots.DeliveryWorker, max_attempts: String.to_integer(max_attempts)
end

if timeout = System.get_env("BOT_WEBHOOK_TIMEOUT") do
  config :xamt, Xamt.Bots.DeliveryWorker, timeout_ms: String.to_integer(timeout)
end

if System.get_env("BOT_WEBHOOK_ALLOW_PRIVATE_HOSTS") in ~w(true 1) do
  config :xamt, Xamt.Bots.DeliveryWorker, allow_private_hosts: true
end

vapid_public_key = System.get_env("VAPID_PUBLIC_KEY")
vapid_private_key = System.get_env("VAPID_PRIVATE_KEY")

cond do
  vapid_public_key && vapid_private_key ->
    config :web_push_ex, :vapid,
      subject: System.get_env("VAPID_SUBJECT") || "mailto:admin@xamt.app",
      public_key: vapid_public_key,
      private_key: vapid_private_key

  config_env() == :prod ->
    raise """
    environment variables VAPID_PUBLIC_KEY and VAPID_PRIVATE_KEY are missing.
    Generate a pair with: mix web_push_ex.vapid
    """

  true ->
    :ok
end

if config_env() == :prod do
  unless s3_endpoint do
    raise """
    environment variable XAMT_S3_ENDPOINT is missing.
    Production stores uploads on S3-compatible storage (SeaweedFS).
    Also set XAMT_S3_BUCKET, XAMT_S3_ACCESS_KEY, and XAMT_S3_SECRET_KEY.
    """
  end

  database_url =
    System.get_env("DATABASE_URL") ||
      raise """
      environment variable DATABASE_URL is missing.
      For example: ecto://USER:PASS@HOST/DATABASE
      """

  maybe_ipv6 = if System.get_env("ECTO_IPV6") in ~w(true 1), do: [:inet6], else: []

  # TLS on by default. Set DATABASE_SSL=false only for a local Postgres
  # that does not speak TLS (docker-compose on a private network).
  use_db_ssl? = System.get_env("DATABASE_SSL", "true") not in ~w(false 0)

  config :xamt, Xamt.Repo,
    ssl: use_db_ssl?,
    url: database_url,
    pool_size: String.to_integer(System.get_env("POOL_SIZE") || "10"),
    # For machines with several cores, consider starting multiple pools of `pool_size`
    # pool_count: 4,
    socket_options: maybe_ipv6

  # The secret key base is used to sign/encrypt cookies and other secrets.
  # A default value is used in config/dev.exs and config/test.exs but you
  # want to use a different value for prod and you most likely don't want
  # to check this value into version control, so we use an environment
  # variable instead.
  secret_key_base =
    System.get_env("SECRET_KEY_BASE") ||
      raise """
      environment variable SECRET_KEY_BASE is missing.
      You can generate one by calling: mix phx.gen.secret
      """

  host = System.get_env("PHX_HOST") || "example.com"

  config :xamt, :dns_cluster_query, System.get_env("DNS_CLUSTER_QUERY")

  config :xamt, XamtWeb.Endpoint,
    url: [host: host, port: 443, scheme: "https"],
    http: [
      # Enable IPv6 and bind on all interfaces.
      # Set it to  {0, 0, 0, 0, 0, 0, 0, 1} for local network only access.
      # See the documentation on https://hexdocs.pm/bandit/Bandit.html#t:options/0
      # for details about using IPv6 vs IPv4 and loopback vs public addresses.
      ip: {0, 0, 0, 0, 0, 0, 0, 0}
    ],
    secret_key_base: secret_key_base

  # ## SSL Support
  #
  # To get SSL working, you will need to add the `https` key
  # to your endpoint configuration:
  #
  #     config :xamt, XamtWeb.Endpoint,
  #       https: [
  #         ...,
  #         port: 443,
  #         cipher_suite: :strong,
  #         keyfile: System.get_env("SOME_APP_SSL_KEY_PATH"),
  #         certfile: System.get_env("SOME_APP_SSL_CERT_PATH")
  #       ]
  #
  # The `cipher_suite` is set to `:strong` to support only the
  # latest and more secure SSL ciphers. This means old browsers
  # and clients may not be supported. You can set it to
  # `:compatible` for wider support.
  #
  # `:keyfile` and `:certfile` expect an absolute path to the key
  # and cert in disk or a relative path inside priv, for example
  # "priv/ssl/server.key". For all supported SSL configuration
  # options, see https://hexdocs.pm/plug/Plug.SSL.html#configure/1
  #
  # We also recommend setting `force_ssl` in your config/prod.exs,
  # ensuring no data is ever sent via http, always redirecting to https:
  #
  #     config :xamt, XamtWeb.Endpoint,
  #       force_ssl: [hsts: true]
  #
  # Check `Plug.SSL` for all available options in `force_ssl`.

  # ## Configuring the mailer
  #
  # In production you need to configure the mailer to use a different adapter.
  # Here is an example configuration for Mailgun:
  #
  #     config :xamt, Xamt.Mailer,
  #       adapter: Swoosh.Adapters.Mailgun,
  #       api_key: System.get_env("MAILGUN_API_KEY"),
  #       domain: System.get_env("MAILGUN_DOMAIN")
  #
  # Most non-SMTP adapters require an API client. Swoosh supports Req, Hackney,
  # and Finch out-of-the-box. This configuration is typically done at
  # compile-time in your config/prod.exs:
  #
  #     config :swoosh, :api_client, Swoosh.ApiClient.Req
  #
  # See https://hexdocs.pm/swoosh/Swoosh.html#module-installation for details.
end
