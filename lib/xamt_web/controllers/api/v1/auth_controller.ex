defmodule XamtWeb.Api.V1.AuthController do
  use XamtWeb, :controller

  import Ecto.Query
  import XamtWeb.Api.V1.ApiHelpers

  alias Xamt.{Accounts, MglId}
  alias Xamt.Accounts.UserToken
  alias Xamt.MglId.{Auth, Cache, Client}
  alias XamtWeb.Ws.Serializer

  @doc """
  POST /api/v1/auth/mgl/url
  Body (optional): `{"redirect_uri": "http://localhost:5173/auth/callback"}`

  For browser SPA `http(s)` return URLs, the OIDC `redirect_uri` sent to Mgl ID is
  always the Phoenix-registered callback (`MglId.redirect_uri/0`). The SPA URI is
  stored on the transaction and used after exchange to bounce back with a Bearer
  token — so SPA origins do not need to be pre-registered on the Mgl ID client.

  Custom schemes (e.g. `xamt://auth/callback`) still use a direct OIDC redirect
  and must be registered on both allow-lists.
  """
  def mgl_url(conn, params) do
    spa_redirect_uri =
      case Map.get(params, "redirect_uri") do
        uri when is_binary(uri) and uri != "" -> uri
        _ -> hd(MglId.allowed_client_redirect_uris())
      end

    cond do
      not MglId.enabled?() ->
        error(conn, :service_unavailable, "mgl_id_disabled")

      not MglId.valid_client_redirect_uri?(spa_redirect_uri) ->
        error(conn, :unprocessable_entity, "invalid_redirect_uri")

      true ->
        {oidc_redirect_uri, txn_extra} = oidc_redirect_for(spa_redirect_uri)

        case Client.authorize_url(purpose: "login", redirect_uri: oidc_redirect_uri) do
          {:ok, url, txn} ->
            txn = Map.merge(txn, txn_extra)
            ttl_ms = MglId.transaction_ttl_seconds() * 1_000
            :ok = Cache.put({:oidc_txn, txn["state"]}, txn, ttl_ms)

            ok(conn, %{
              url: url,
              state: txn["state"],
              expires_at: txn["expires_at"]
            })

          {:error, _reason} ->
            error(conn, :service_unavailable, "mgl_id_unavailable")
        end
    end
  end

  defp oidc_redirect_for(spa_redirect_uri) do
    if String.starts_with?(spa_redirect_uri, "http://") or
         String.starts_with?(spa_redirect_uri, "https://") do
      {MglId.redirect_uri(), %{"spa_redirect_uri" => spa_redirect_uri}}
    else
      {spa_redirect_uri, %{}}
    end
  end

  @doc """
  POST /api/v1/auth/mgl/callback
  Body: `{"code": "...", "state": "..."}`
  """
  def mgl_callback(conn, %{"code" => code, "state" => state})
      when is_binary(code) and code != "" and is_binary(state) and state != "" do
    if MglId.enabled?() do
      case Cache.take({:oidc_txn, state}) do
        {:ok, %{"purpose" => "login"} = txn} ->
          case Auth.complete_login(code, txn) do
            {:ok, user} ->
              raw_token = Accounts.generate_user_api_token(user)

              ok(conn, %{
                token: raw_token,
                user: Serializer.user(user)
              })

            {:error, _reason} ->
              error(conn, :unauthorized, "mgl_login_failed")
          end

        :expired ->
          error(conn, :gone, "oidc_transaction_expired")

        _ ->
          error(conn, :bad_request, "invalid_oidc_state")
      end
    else
      error(conn, :service_unavailable, "mgl_id_disabled")
    end
  end

  def mgl_callback(conn, _params) do
    error(conn, :bad_request, "missing_code_or_state")
  end

  @doc """
  GET /api/v1/me
  """
  def me(conn, _params) do
    user = conn.assigns.current_scope.user
    mgl_identity = Accounts.get_mgl_identity(user)

    ok(conn, %{
      user: Serializer.user(user),
      bio: user.bio,
      mgl_identity:
        mgl_identity &&
          %{
            provider: mgl_identity.provider,
            provider_username: mgl_identity.provider_username,
            subject: mgl_identity.subject
          }
    })
  end

  @doc """
  PATCH /api/v1/me/profile
  """
  def update_profile(conn, params) do
    user = conn.assigns.current_scope.user
    profile_attrs = Map.take(params, ["display_name", "bio", "avatar"])
    has_status? = Map.has_key?(params, "status_emoji") or Map.has_key?(params, "status_text")

    with {:ok, updated} <- Accounts.update_user_profile(user, profile_attrs),
         {:ok, updated} <- maybe_update_status(updated, params, has_status?) do
      ok(conn, %{user: Serializer.user(updated), bio: updated.bio})
    else
      {:error, %Ecto.Changeset{} = changeset} ->
        error(conn, :unprocessable_entity, "validation_failed", translate_errors(changeset))
    end
  end

  @doc """
  DELETE /api/v1/auth/session — revokes only the current Bearer token.
  """
  def logout(conn, _params) do
    :ok = Accounts.revoke_user_api_token(conn.assigns.api_token)
    ok(conn, %{revoked: true})
  end

  @doc """
  DELETE /api/v1/auth/sessions — revokes all browser and API client sessions for the user.
  """
  def logout_all(conn, _params) do
    user = conn.assigns.current_scope.user

    {count, revoked_rows} =
      Xamt.Repo.delete_all(
        from(t in UserToken,
          where: t.user_id == ^user.id and t.context in ["session", "api_client"],
          select: {t.context, t.token}
        )
      )

    Enum.each(revoked_rows, fn
      {"session", token} ->
        XamtWeb.Endpoint.broadcast(
          "users_sessions:#{Base.url_encode64(token)}",
          "disconnect",
          %{}
        )

      {"api_client", token_hash} ->
        Phoenix.PubSub.broadcast(
          Xamt.PubSub,
          UserToken.api_session_topic(token_hash),
          :session_revoked
        )
    end)

    ok(conn, %{revoked_count: count})
  end

  defp maybe_update_status(user, params, true) do
    Accounts.update_user_custom_status(user, %{
      status_emoji: Map.get(params, "status_emoji", user.status_emoji),
      status_text: Map.get(params, "status_text", user.status_text)
    })
  end

  defp maybe_update_status(user, _params, false), do: {:ok, user}
end
