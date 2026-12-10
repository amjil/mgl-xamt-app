defmodule XamtWeb.Api.V1.MessageController do
  use XamtWeb, :controller

  import XamtWeb.Api.V1.ApiHelpers

  alias Xamt.{Bots, Channels, Messages, Servers}
  alias XamtWeb.Ws.Serializer

  def index(conn, %{"channel_id" => channel_id} = params) do
    scope = conn.assigns.current_scope
    limit = parse_int(params["limit"], 50, 1, 100)

    opts =
      [limit: limit]
      |> maybe_opt(:before_id, params["before_id"])
      |> maybe_opt(:around_id, params["around_id"])

    with {:ok, uuid} <- cast_uuid(channel_id),
         {:ok, messages} <- Messages.list_messages_for_user(scope, uuid, opts) do
      msg_ids = Enum.map(messages, & &1.id)
      reactions = Messages.reaction_summary(msg_ids)
      polls = Messages.poll_summary(msg_ids)
      poll_ids = polls |> Map.values() |> Enum.map(& &1.id)
      my_votes = Messages.poll_votes_for_user(scope.user.id, poll_ids)

      has_newer? =
        case List.last(messages) do
          nil -> false
          last -> Messages.has_newer_messages?(uuid, last)
        end

      serialized =
        Enum.map(messages, fn msg ->
          msg
          |> Serializer.message()
          |> Map.put(:is_bookmarked_by_me, msg.is_bookmarked_by_me)
          |> Map.put(:reactions, Map.get(reactions, msg.id, %{}))
          |> Map.put(:poll, serialize_poll(Map.get(polls, msg.id), my_votes))
        end)

      ok(conn, %{
        messages: serialized,
        has_more: length(messages) >= limit,
        has_newer: has_newer?
      })
    else
      {:error, :invalid_id} -> error(conn, :bad_request, "invalid_channel_id")
      {:error, :unauthorized} -> error(conn, :forbidden, "forbidden")
    end
  end

  def create(conn, %{"channel_id" => channel_id} = params) do
    scope = conn.assigns.current_scope

    with {:ok, uuid} <- cast_uuid(channel_id),
         {:ok, message} <- Messages.create_message(scope, uuid, build_message_attrs(params)) do
      ok(conn, Serializer.message(message), :created)
    else
      {:error, :invalid_id} ->
        error(conn, :bad_request, "invalid_channel_id")

      {:error, :unauthorized} ->
        error(conn, :forbidden, "forbidden")

      {:error, :rate_limited} ->
        error(conn, :too_many_requests, "rate_limited")

      {:error, :too_long} ->
        error(conn, :unprocessable_entity, "too_long")

      {:error, :invalid_reply} ->
        error(conn, :unprocessable_entity, "invalid_reply")

      {:error, :invalid_content} ->
        error(conn, :unprocessable_entity, "invalid_content")

      {:error, %Ecto.Changeset{} = cs} ->
        error(conn, :unprocessable_entity, "validation_failed", translate_errors(cs))
    end
  end

  def update(conn, %{"message_id" => message_id} = params) do
    scope = conn.assigns.current_scope

    with {:ok, uuid} <- cast_uuid(message_id),
         {:ok, updated} <- Messages.update_message(scope, uuid, build_message_attrs(params)) do
      ok(conn, Serializer.message(updated))
    else
      {:error, :invalid_id} ->
        error(conn, :bad_request, "invalid_message_id")

      {:error, :not_found} ->
        error(conn, :not_found, "message_not_found")

      {:error, :unauthorized} ->
        error(conn, :forbidden, "forbidden")

      {:error, :deleted} ->
        error(conn, :gone, "message_deleted")

      {:error, :too_long} ->
        error(conn, :unprocessable_entity, "too_long")

      {:error, :invalid_content} ->
        error(conn, :unprocessable_entity, "invalid_content")

      {:error, %Ecto.Changeset{} = cs} ->
        error(conn, :unprocessable_entity, "validation_failed", translate_errors(cs))
    end
  end

  def delete(conn, %{"message_id" => message_id} = params) do
    scope = conn.assigns.current_scope
    reason = Map.get(params, "reason")

    with {:ok, uuid} <- cast_uuid(message_id),
         {:ok, deleted} <- Messages.delete_message(scope, uuid, reason) do
      ok(conn, Serializer.message(deleted))
    else
      {:error, :invalid_id} -> error(conn, :bad_request, "invalid_message_id")
      {:error, :not_found} -> error(conn, :not_found, "message_not_found")
      {:error, :unauthorized} -> error(conn, :forbidden, "forbidden")
      {:error, :deleted} -> error(conn, :gone, "message_deleted")
    end
  end

  def toggle_reaction(conn, %{"message_id" => message_id, "emoji" => emoji})
      when is_binary(emoji) and emoji != "" do
    scope = conn.assigns.current_scope

    with {:ok, uuid} <- cast_uuid(message_id),
         {:ok, summary} <- Messages.toggle_reaction(scope, uuid, emoji) do
      ok(conn, %{message_id: uuid, summary: summary})
    else
      {:error, :invalid_id} -> error(conn, :bad_request, "invalid_message_id")
      {:error, :rate_limited} -> error(conn, :too_many_requests, "rate_limited")
      {:error, :not_found} -> error(conn, :not_found, "message_not_found")
      {:error, :unauthorized} -> error(conn, :forbidden, "forbidden")
      {:error, :deleted} -> error(conn, :gone, "message_deleted")
      {:error, _} -> error(conn, :unprocessable_entity, "invalid_reaction")
    end
  end

  def toggle_reaction(conn, _params) do
    error(conn, :bad_request, "missing_emoji")
  end

  def toggle_pin(conn, %{"message_id" => message_id}) do
    scope = conn.assigns.current_scope

    with {:ok, uuid} <- cast_uuid(message_id),
         {:ok, updated} <- Messages.toggle_pin_message(scope, uuid) do
      ok(conn, %{message_id: updated.id, is_pinned: updated.is_pinned})
    else
      {:error, :invalid_id} -> error(conn, :bad_request, "invalid_message_id")
      {:error, :not_found} -> error(conn, :not_found, "message_not_found")
      {:error, :unauthorized} -> error(conn, :forbidden, "forbidden")
      {:error, :deleted} -> error(conn, :gone, "message_deleted")
    end
  end

  def toggle_bookmark(conn, %{"message_id" => message_id}) do
    scope = conn.assigns.current_scope

    with {:ok, uuid} <- cast_uuid(message_id),
         {:ok, updated} <- Messages.toggle_bookmark(scope, uuid) do
      ok(conn, %{message_id: updated.id, is_bookmarked_by_me: updated.is_bookmarked_by_me})
    else
      {:error, :invalid_id} -> error(conn, :bad_request, "invalid_message_id")
      {:error, :not_found} -> error(conn, :not_found, "message_not_found")
      {:error, :unauthorized} -> error(conn, :forbidden, "forbidden")
      {:error, :deleted} -> error(conn, :gone, "message_deleted")
    end
  end

  @doc """
  POST /api/v1/messages/:message_id/bot-actions/:action_key
  Triggers a bot interactive button (e.g. Nomio review approve/reject) and broadcasts the update.
  """
  def trigger_bot_action(conn, %{"message_id" => message_id, "action_key" => action_key}) do
    scope = conn.assigns.current_scope

    with {:ok, uuid} <- cast_uuid(message_id),
         {:ok, msg} <- Messages.get_message_for_user(scope, uuid),
         %{} = channel <- Channels.get_channel(msg.channel_id),
         member = Servers.get_member(channel.server_id, scope.user.id),
         member_role = (member && member.role) || "member",
         {:ok, updated_msg} <-
           Bots.trigger_message_action(scope.user, msg.id, action_key, member_role),
         {:ok, preloaded} <- Messages.get_message_for_user(scope, updated_msg.id) do
      Phoenix.PubSub.broadcast(
        Xamt.PubSub,
        Messages.channel_topic(channel.id),
        {:updated_message, preloaded}
      )

      ok(conn, Serializer.message(preloaded))
    else
      {:error, :invalid_id} -> error(conn, :bad_request, "invalid_message_id")
      {:error, :not_found} -> error(conn, :not_found, "message_not_found")
      {:error, :unauthorized} -> error(conn, :forbidden, "forbidden")
      {:error, :already_resolved} -> error(conn, :conflict, "already_resolved")
      _ -> error(conn, :unprocessable_entity, "bot_action_failed")
    end
  end

  defp build_message_attrs(%{"content_type" => "gallery", "images" => images} = params)
       when is_list(images) and images != [] do
    %{
      "content" => %{"type" => "gallery", "images" => Enum.take(images, 10)},
      "content_html" => Map.get(params, "content_html", ""),
      "content_type" => "gallery",
      "reply_to_id" => Map.get(params, "reply_to_id")
    }
    |> Enum.reject(fn {_k, v} -> is_nil(v) end)
    |> Map.new()
  end

  defp build_message_attrs(%{"content_type" => "audio", "url" => url} = params)
       when is_binary(url) do
    content =
      %{"type" => "audio", "url" => url}
      |> then(fn map ->
        case Map.get(params, "duration") do
          d when is_integer(d) and d in 1..60 -> Map.put(map, "duration", d)
          _ -> map
        end
      end)

    %{
      "content" => content,
      "content_html" => Map.get(params, "content_html", "🎤 <em>Voice message</em>"),
      "content_type" => "audio",
      "reply_to_id" => Map.get(params, "reply_to_id")
    }
    |> Enum.reject(fn {_k, v} -> is_nil(v) end)
    |> Map.new()
  end

  defp build_message_attrs(params) do
    content_type =
      case Map.get(params, "content_type") do
        type when type in ["plain_text", "rich_text"] -> type
        _ -> "rich_text"
      end

    %{
      "content_html" => Map.get(params, "content_html", ""),
      "content_json" => Map.get(params, "content_json"),
      "content_type" => content_type,
      "reply_to_id" => Map.get(params, "reply_to_id")
    }
    |> Enum.reject(fn {_k, v} -> is_nil(v) end)
    |> Map.new()
  end

  defp serialize_poll(nil, _my_votes), do: nil

  defp serialize_poll(poll, my_votes) do
    selected = my_votes |> Map.get(poll.id, MapSet.new()) |> MapSet.to_list()
    Map.put(poll, :selected_option_ids, selected)
  end

  defp maybe_opt(opts, _key, nil), do: opts
  defp maybe_opt(opts, _key, ""), do: opts
  defp maybe_opt(opts, key, val), do: Keyword.put(opts, key, val)
end
