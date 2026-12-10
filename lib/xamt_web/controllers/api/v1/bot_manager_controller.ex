defmodule XamtWeb.Api.V1.BotManagerController do
  use XamtWeb, :controller

  import XamtWeb.Api.V1.ApiHelpers

  alias Xamt.{Bots, Repo, Servers}
  alias Xamt.Bots.{BotEvent, BotInstallation}

  def index(conn, %{"server_id" => server_id}) do
    with {:ok, sid} <- authorize_server_manager(conn, server_id) do
      installations = Bots.list_server_installations(sid)
      ok(conn, Enum.map(installations, &serialize_installation/1))
    else
      err -> handle_auth_error(conn, err)
    end
  end

  def create(conn, %{"server_id" => server_id} = params) do
    user = conn.assigns.current_scope.user

    with {:ok, sid} <- authorize_server_manager(conn, server_id) do
      bot_attrs = Map.take(params, ["name", "description", "webhook_url", "avatar_url"])

      install_opts = [
        granted_scopes: Map.get(params, "granted_scopes", ["channel.messages.send"]),
        subscribed_events: Map.get(params, "subscribed_events", []),
        allowed_channel_ids: Map.get(params, "allowed_channel_ids", [])
      ]

      case Bots.create_and_install_bot(user, sid, bot_attrs, install_opts) do
        {:ok, %{installation: inst, token: %{raw_token: raw_token}}} ->
          loaded = Bots.list_server_installations(sid) |> Enum.find(&(&1.id == inst.id))

          ok(
            conn,
            %{
              installation: serialize_installation(loaded),
              raw_token: raw_token
            },
            :created
          )

        {:error, _step, %Ecto.Changeset{} = cs, _} ->
          error(conn, :unprocessable_entity, "validation_failed", translate_errors(cs))

        _ ->
          error(conn, :unprocessable_entity, "bot_create_failed")
      end
    else
      err -> handle_auth_error(conn, err)
    end
  end

  def update(conn, %{"server_id" => server_id, "installation_id" => inst_id} = params) do
    user = conn.assigns.current_scope.user

    with {:ok, sid} <- authorize_server_manager(conn, server_id),
         {:ok, iid} <- cast_uuid(inst_id),
         %BotInstallation{} = inst <- find_server_installation(sid, iid) do
      webhook_url =
        params |> Map.get("webhook_url", inst.bot.webhook_url) |> to_string() |> String.trim()

      config_attrs = %{
        "status" => Map.get(params, "status", inst.status),
        "granted_scopes" => Map.get(params, "granted_scopes", inst.granted_scopes),
        "subscribed_events" =>
          Map.get(params, "subscribed_events", Enum.map(inst.subscriptions, & &1.event_type)),
        "allowed_channel_ids" => Map.get(params, "allowed_channel_ids", inst.allowed_channel_ids)
      }

      with {:ok, _} <- maybe_update_webhook(inst.bot, webhook_url, user),
           {:ok, _} <- Bots.update_installation_config(inst, config_attrs) do
        updated = Bots.list_server_installations(sid) |> Enum.find(&(&1.id == iid))
        ok(conn, serialize_installation(updated))
      else
        {:error, _step, %Ecto.Changeset{} = cs, _} ->
          error(conn, :unprocessable_entity, "validation_failed", translate_errors(cs))

        _ ->
          error(conn, :unprocessable_entity, "config_update_failed")
      end
    else
      nil -> error(conn, :not_found, "installation_not_found")
      err -> handle_auth_error(conn, err)
    end
  end

  def rotate_token(conn, %{"server_id" => server_id, "installation_id" => inst_id}) do
    user = conn.assigns.current_scope.user

    with {:ok, sid} <- authorize_server_manager(conn, server_id),
         {:ok, iid} <- cast_uuid(inst_id),
         %BotInstallation{} = inst <- find_server_installation(sid, iid),
         {:ok, %{raw_token: raw_token, record: record}} <-
           Bots.rotate_installation_token(inst, user) do
      ok(conn, %{raw_token: raw_token, token_prefix: record.token_prefix})
    else
      nil -> error(conn, :not_found, "installation_not_found")
      err -> handle_auth_error(conn, err)
    end
  end

  def delete(conn, %{"server_id" => server_id, "installation_id" => inst_id}) do
    user = conn.assigns.current_scope.user

    with {:ok, sid} <- authorize_server_manager(conn, server_id),
         {:ok, iid} <- cast_uuid(inst_id),
         %BotInstallation{} = inst <- find_server_installation(sid, iid),
         {:ok, _} <- Bots.uninstall_bot(inst, user) do
      ok(conn, %{uninstalled: true})
    else
      nil -> error(conn, :not_found, "installation_not_found")
      err -> handle_auth_error(conn, err)
    end
  end

  def deliveries(conn, %{"server_id" => server_id, "installation_id" => inst_id} = params) do
    limit = parse_int(params["limit"], 30, 1, 100)

    with {:ok, sid} <- authorize_server_manager(conn, server_id),
         {:ok, iid} <- cast_uuid(inst_id),
         %BotInstallation{} <- find_server_installation(sid, iid) do
      events = Bots.list_installation_events(iid, limit: limit)
      ok(conn, Enum.map(events, &serialize_event/1))
    else
      nil -> error(conn, :not_found, "installation_not_found")
      err -> handle_auth_error(conn, err)
    end
  end

  def retry_delivery(conn, %{"server_id" => server_id, "event_id" => event_id}) do
    user = conn.assigns.current_scope.user

    with {:ok, sid} <- authorize_server_manager(conn, server_id),
         {:ok, eid} <- cast_uuid(event_id),
         %BotEvent{} <- Repo.get_by(BotEvent, id: eid, server_id: sid),
         {:ok, event} <- Bots.retry_event_delivery(eid, user) do
      ok(conn, serialize_event(event))
    else
      nil -> error(conn, :not_found, "event_not_found")
      {:error, :not_retryable} -> error(conn, :conflict, "not_retryable")
      err -> handle_auth_error(conn, err)
    end
  end

  defp authorize_server_manager(conn, server_id) do
    user = conn.assigns.current_scope.user

    with {:ok, sid} <- cast_uuid(server_id) do
      if Servers.can?(sid, user.id, :manage_server) do
        {:ok, sid}
      else
        {:error, :forbidden}
      end
    end
  end

  defp find_server_installation(server_id, installation_id) do
    server_id
    |> Bots.list_server_installations()
    |> Enum.find(&(&1.id == installation_id))
  end

  defp maybe_update_webhook(%{webhook_url: same}, same, _user), do: {:ok, :unchanged}
  defp maybe_update_webhook(_bot, "", _user), do: {:error, :webhook_url_required}

  defp maybe_update_webhook(bot, url, user),
    do: Bots.update_bot(bot, %{"webhook_url" => url}, user)

  defp handle_auth_error(conn, {:error, :invalid_id}), do: error(conn, :bad_request, "invalid_id")
  defp handle_auth_error(conn, {:error, :forbidden}), do: error(conn, :forbidden, "forbidden")
  defp handle_auth_error(conn, _), do: error(conn, :unprocessable_entity, "request_failed")

  defp serialize_installation(%BotInstallation{} = inst) do
    active_token = List.first(inst.tokens || [])

    %{
      id: inst.id,
      server_id: inst.server_id,
      status: inst.status,
      granted_scopes: inst.granted_scopes,
      allowed_channel_ids: inst.allowed_channel_ids,
      subscribed_events: Enum.map(inst.subscriptions || [], & &1.event_type),
      token_prefix: active_token && active_token.token_prefix,
      bot: %{
        id: inst.bot.id,
        name: inst.bot.name,
        description: inst.bot.description,
        avatar_url: inst.bot.avatar_url,
        webhook_url: inst.bot.webhook_url,
        signing_secret: inst.bot.signing_secret
      }
    }
  end

  defp serialize_event(%BotEvent{} = ev) do
    %{
      id: ev.id,
      event_type: ev.event_type,
      status: ev.status,
      retry_count: ev.retry_count,
      execution_result: ev.execution_result,
      delivered_at: ev.delivered_at,
      inserted_at: ev.inserted_at
    }
  end
end
