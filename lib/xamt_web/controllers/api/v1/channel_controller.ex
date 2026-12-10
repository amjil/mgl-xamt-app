defmodule XamtWeb.Api.V1.ChannelController do
  use XamtWeb, :controller

  import XamtWeb.Api.V1.ApiHelpers

  alias Xamt.{Channels, Repo, Servers}
  alias Xamt.Channels.Channel
  alias Xamt.Servers.Server

  def index(conn, %{"server_id" => server_id}) do
    scope = conn.assigns.current_scope

    with {:ok, uuid} <- cast_uuid(server_id),
         true <- Servers.can?(uuid, scope.user.id, :view_channel) do
      channels = Channels.list_channels_with_unread_status(uuid, scope.user.id)
      ok(conn, Enum.map(channels, &serialize_channel/1))
    else
      {:error, :invalid_id} -> error(conn, :bad_request, "invalid_server_id")
      false -> error(conn, :forbidden, "forbidden")
    end
  end

  def create(conn, %{"server_id" => server_id} = params) do
    scope = conn.assigns.current_scope

    with {:ok, uuid} <- cast_uuid(server_id),
         %Server{} = server <- Repo.get(Server, uuid),
         {:ok, channel} <- Channels.create_channel(scope, server, params) do
      ok(conn, serialize_channel(channel), :created)
    else
      {:error, :invalid_id} ->
        error(conn, :bad_request, "invalid_server_id")

      nil ->
        error(conn, :not_found, "server_not_found")

      {:error, :unauthorized} ->
        error(conn, :forbidden, "forbidden")

      {:error, %Ecto.Changeset{} = changeset} ->
        error(conn, :unprocessable_entity, "validation_failed", translate_errors(changeset))
    end
  end

  def update(conn, %{"channel_id" => channel_id} = params) do
    scope = conn.assigns.current_scope

    with {:ok, uuid} <- cast_uuid(channel_id),
         %Channel{} <- Channels.get_channel(uuid),
         {:ok, updated} <- Channels.update_channel(scope, uuid, params) do
      ok(conn, serialize_channel(updated))
    else
      {:error, :invalid_id} ->
        error(conn, :bad_request, "invalid_channel_id")

      nil ->
        error(conn, :not_found, "channel_not_found")

      {:error, :unauthorized} ->
        error(conn, :forbidden, "forbidden")

      {:error, %Ecto.Changeset{} = changeset} ->
        error(conn, :unprocessable_entity, "validation_failed", translate_errors(changeset))
    end
  end

  def delete(conn, %{"channel_id" => channel_id}) do
    scope = conn.assigns.current_scope

    with {:ok, uuid} <- cast_uuid(channel_id),
         %Channel{} <- Channels.get_channel(uuid),
         {:ok, _deleted} <- Channels.delete_channel(scope, uuid) do
      ok(conn, %{deleted: true})
    else
      {:error, :invalid_id} -> error(conn, :bad_request, "invalid_channel_id")
      nil -> error(conn, :not_found, "channel_not_found")
      {:error, :unauthorized} -> error(conn, :forbidden, "forbidden")
      {:error, :last_channel} -> error(conn, :unprocessable_entity, "last_channel")
    end
  end

  def move(conn, %{"channel_id" => channel_id, "direction" => dir})
      when dir in ["up", "down"] do
    scope = conn.assigns.current_scope
    direction = if dir == "up", do: :up, else: :down

    with {:ok, uuid} <- cast_uuid(channel_id),
         %Channel{} <- Channels.get_channel(uuid),
         {:ok, ordered} <- Channels.move_channel(scope, uuid, direction) do
      ok(conn, Enum.map(ordered, &serialize_channel/1))
    else
      {:error, :invalid_id} -> error(conn, :bad_request, "invalid_channel_id")
      nil -> error(conn, :not_found, "channel_not_found")
      {:error, :unauthorized} -> error(conn, :forbidden, "forbidden")
    end
  end

  def move(conn, _params), do: error(conn, :unprocessable_entity, "invalid_direction")

  defp serialize_channel(%Channel{} = ch) do
    %{
      id: ch.id,
      server_id: ch.server_id,
      name: ch.name,
      slug: ch.slug,
      type: ch.type,
      position: ch.position,
      has_unread: ch.has_unread
    }
  end
end
