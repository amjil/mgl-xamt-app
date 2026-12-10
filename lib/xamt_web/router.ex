defmodule XamtWeb.Router do
  use XamtWeb, :router

  import XamtWeb.UserAuth

  pipeline :browser do
    plug :accepts, ["html"]
    plug :fetch_session
    plug :fetch_live_flash
    plug :put_root_layout, html: {XamtWeb.Layouts, :root}
    plug :protect_from_forgery
    plug :put_secure_browser_headers
    plug :fetch_current_scope_for_user
    plug :assign_site_settings
  end

  pipeline :api do
    plug :accepts, ["json"]
  end

  pipeline :client_api do
    plug :accepts, ["json"]
    plug XamtWeb.Plugs.ApiAuth
  end

  # Session-cookie JSON API for the Service Worker. Background Sync cannot use
  # the LiveView WebSocket, so queued messages are POSTed here with the same
  # browser session + CSRF token that LiveView already uses.
  pipeline :session_api do
    plug :accepts, ["json"]
    plug :fetch_session
    plug :protect_from_forgery
    plug :put_secure_browser_headers
    plug :fetch_current_scope_for_user
  end

  scope "/api", XamtWeb do
    pipe_through [:session_api, :require_authenticated_user_api]

    post "/messages/sync", MessageApiController, :sync
  end

  # Bot REST API — Bearer bot token auth (not user session cookies).
  # Kept under /api/v1/bot for compatibility with existing installations.
  scope "/api/v1/bot", XamtWeb do
    pipe_through :api

    get "/me", BotApiController, :me
    get "/channels", BotApiController, :list_channels
    get "/channels/:channel_id", BotApiController, :show_channel
    get "/channels/:channel_id/messages", BotApiController, :list_messages
    post "/channels/:channel_id/messages", BotApiController, :create_message
    patch "/messages/:message_id", BotApiController, :update_message
    delete "/messages/:message_id", BotApiController, :delete_message
    get "/events/subscriptions", BotApiController, :list_event_subscriptions
    post "/interactions", BotApiController, :create_interaction
    post "/interactions/respond", BotApiController, :respond_interaction
    post "/interactions/:interaction_id/respond", BotApiController, :respond_interaction
  end

  # Public client auth + WebSocket upgrade (auth happens in first WS frame)
  scope "/api/v1", XamtWeb.Api.V1 do
    pipe_through :api

    post "/auth/mgl/url", AuthController, :mgl_url
    post "/auth/mgl/callback", AuthController, :mgl_callback
  end

  scope "/api/v1", XamtWeb.Api.V1 do
    get "/ws", WsController, :upgrade
  end

  # Authenticated client API (Vue 3 SPA + future native mobile/desktop apps)
  scope "/api/v1", XamtWeb.Api.V1 do
    pipe_through :client_api

    get "/me", AuthController, :me
    patch "/me/profile", AuthController, :update_profile
    delete "/auth/session", AuthController, :logout
    delete "/auth/sessions", AuthController, :logout_all

    get "/servers", ServerController, :index
    get "/servers/discover", ServerController, :discover
    post "/servers", ServerController, :create
    patch "/servers/:server_id", ServerController, :update
    post "/servers/:server_id/join", ServerController, :join
    get "/servers/:server_id/members", ServerController, :members
    get "/invites/:code", ServerController, :show_invite
    post "/invites/:code/redeem", ServerController, :redeem_invite

    get "/users/:username", UserController, :show

    get "/admin/users", AdminUserController, :index
    get "/admin/users/:id", AdminUserController, :show
    patch "/admin/users/:id", AdminUserController, :update

    get "/servers/:server_id/channels", ChannelController, :index
    post "/servers/:server_id/channels", ChannelController, :create
    patch "/channels/:channel_id", ChannelController, :update
    delete "/channels/:channel_id", ChannelController, :delete
    post "/channels/:channel_id/move", ChannelController, :move

    get "/channels/:channel_id/messages", MessageController, :index
    post "/channels/:channel_id/messages", MessageController, :create
    patch "/messages/:message_id", MessageController, :update
    delete "/messages/:message_id", MessageController, :delete
    post "/messages/:message_id/reactions", MessageController, :toggle_reaction
    post "/messages/:message_id/pin", MessageController, :toggle_pin
    post "/messages/:message_id/bookmark", MessageController, :toggle_bookmark
    post "/messages/:message_id/bot-actions/:action_key", MessageController, :trigger_bot_action

    # Media uploads
    post "/uploads", UploadController, :create

    # Polls
    post "/channels/:channel_id/polls", PollController, :create
    post "/polls/:poll_id/vote", PollController, :vote
    get "/polls/:poll_id/details", PollController, :details

    # Search, bookmarks, pinned
    get "/search/messages", DiscoveryController, :search_messages
    get "/bookmarks", DiscoveryController, :bookmarks
    get "/channels/:channel_id/pinned", DiscoveryController, :pinned

    # Invites & member moderation
    get "/servers/:server_id/invites", ModerationController, :list_invites
    post "/servers/:server_id/invites", ModerationController, :create_invite
    delete "/servers/:server_id/invites/:invite_id", ModerationController, :delete_invite
    patch "/servers/:server_id/members/:user_id/role", ModerationController, :change_member_role
    delete "/servers/:server_id/members/:user_id", ModerationController, :kick_member

    # Bot manager
    get "/servers/:server_id/bots", BotManagerController, :index
    post "/servers/:server_id/bots", BotManagerController, :create
    patch "/servers/:server_id/bots/:installation_id", BotManagerController, :update

    post "/servers/:server_id/bots/:installation_id/rotate-token",
         BotManagerController,
         :rotate_token

    delete "/servers/:server_id/bots/:installation_id", BotManagerController, :delete

    get "/servers/:server_id/bots/:installation_id/deliveries",
        BotManagerController,
        :deliveries

    post "/servers/:server_id/bots/deliveries/:event_id/retry",
         BotManagerController,
         :retry_delivery
  end

  scope "/", XamtWeb do
    pipe_through [:browser]

    # Uploads are not in Plug.Static — this controller checks membership
    # (or a public avatar/icon reference) before sending the file.
    get "/uploads/:filename", UploadController, :show

    live_session :public,
      on_mount: [
        {XamtWeb.UserAuth, :mount_current_scope},
        {XamtWeb.SearchPaletteHook, :default}
      ] do
      live "/", HomeLive, :index
      live "/profile/:username", ProfileLive, :show
    end
  end

  scope "/", XamtWeb do
    pipe_through [:browser, :require_authenticated_user]

    live_session :authenticated,
      on_mount: [
        {XamtWeb.UserAuth, :ensure_authenticated},
        {XamtWeb.SearchPaletteHook, :default}
      ] do
      live "/invite/:code", InviteLive, :show
      live "/servers/:server_slug", ServerLive, :show
      live "/servers/:server_slug/:channel_slug/new", ServerLive, :new_channel
      live "/servers/:server_slug/:channel_slug/edit/:edit_slug", ServerLive, :edit_channel
      live "/servers/:server_slug/:channel_slug", ServerLive, :show
      live "/settings", SettingsLive, :edit
      live "/saved", SavedLive, :index
    end
  end

  # Admin operator pages. Same authenticated browser pipeline so the session
  # is required at HTTP; `:ensure_admin` then gates global site admins only.
  scope "/", XamtWeb do
    pipe_through [:browser, :require_authenticated_user]

    live_session :admin,
      on_mount: [
        {XamtWeb.UserAuth, :ensure_authenticated},
        {XamtWeb.UserAuth, :ensure_admin},
        {XamtWeb.SearchPaletteHook, :default}
      ] do
      live "/admin/users", AdminUsersLive, :index
      live "/admin/users/:id/edit", AdminUserLive, :edit
    end
  end

  ## Authentication route alias (spec: /login)
  scope "/", XamtWeb do
    pipe_through [:browser, :redirect_if_user_is_authenticated]

    get "/login", UserSessionController, :new
  end

  scope "/", XamtWeb do
    pipe_through [:browser]

    get "/users/log-in", UserSessionController, :new
    delete "/users/log-out", UserSessionController, :delete

    # Mgl ID OIDC — must not use redirect_if_user_is_authenticated so
    # the callback can create a local session for first-time users.
    get "/auth/mgl", MglAuthController, :start
    get "/auth/mgl/callback", MglAuthController, :callback
  end

  # Account linking requires an existing Xamt session.
  # GET /account/link only renders a confirmation page (CSRF-safe);
  # POST /account/link performs the bind. OIDC link entry remains under
  # `/settings/account/identities/mgl/*`.
  scope "/", XamtWeb do
    pipe_through [:browser, :require_authenticated_user]

    get "/account/link", MglAuthController, :account_link_confirm
    post "/account/link", MglAuthController, :account_link
    get "/settings/account/identities/mgl/connect", MglAuthController, :link_start
    get "/settings/account/identities/mgl/callback", MglAuthController, :link_callback
  end

  if Application.compile_env(:xamt, :dev_routes) do
    import Phoenix.LiveDashboard.Router

    scope "/dev" do
      pipe_through :browser

      live_dashboard "/dashboard", metrics: XamtWeb.Telemetry
      forward "/mailbox", Plug.Swoosh.MailboxPreview
    end
  end
end
