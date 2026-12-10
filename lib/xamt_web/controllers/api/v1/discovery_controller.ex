defmodule XamtWeb.Api.V1.DiscoveryController do
  use XamtWeb, :controller

  import XamtWeb.Api.V1.ApiHelpers

  alias Xamt.Messages
  alias XamtWeb.Ws.Serializer

  @doc """
  GET /api/v1/search/messages?q=...&server_id=...&limit=30
  """
  def search_messages(conn, params) do
    scope = conn.assigns.current_scope
    query = Map.get(params, "q", "") |> to_string() |> String.trim()
    limit = parse_int(params["limit"], 30, 1, 50)

    messages =
      case Map.get(params, "server_id") do
        sid when is_binary(sid) and sid != "" ->
          case cast_uuid(sid) do
            {:ok, uuid} -> Messages.search_server_messages(scope, uuid, query, limit: limit)
            _ -> []
          end

        _ ->
          Messages.search_user_messages(scope, query, limit: limit)
      end

    ok(conn, Enum.map(messages, &serialize_located_message/1))
  end

  @doc """
  GET /api/v1/bookmarks?limit=50
  """
  def bookmarks(conn, params) do
    scope = conn.assigns.current_scope
    limit = parse_int(params["limit"], 50, 1, 100)
    messages = Messages.list_user_bookmarks(scope, limit: limit)

    ok(conn, Enum.map(messages, &serialize_located_message/1))
  end

  @doc """
  GET /api/v1/channels/:channel_id/pinned
  """
  def pinned(conn, %{"channel_id" => channel_id}) do
    scope = conn.assigns.current_scope

    with {:ok, uuid} <- cast_uuid(channel_id),
         {:ok, messages} <- Messages.list_pinned_messages_for_user(scope, uuid) do
      ok(conn, Enum.map(messages, &Serializer.message/1))
    else
      {:error, :invalid_id} -> error(conn, :bad_request, "invalid_channel_id")
      {:error, :unauthorized} -> error(conn, :forbidden, "forbidden")
    end
  end

  defp serialize_located_message(msg) do
    base = Serializer.message(msg)

    location =
      case msg.channel do
        %{id: cid, name: cname, slug: cslug, server: %{id: sid, name: sname, slug: sslug}} ->
          %{
            channel: %{id: cid, name: cname, slug: cslug},
            server: %{id: sid, name: sname, slug: sslug}
          }

        _ ->
          %{}
      end

    Map.merge(base, location)
  end
end
