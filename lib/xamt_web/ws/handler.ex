defmodule XamtWeb.Ws.Handler do
  @moduledoc """
  Framework-agnostic JSON WebSocket handler implementing the `WebSock` behaviour.

  Protocol:
    Client -> Server:
      {"op":"auth","token":"xamt_cli_..."}
      {"op":"ping"}
      {"op":"subscribe","topic":"server:<id>" | "channel:<id>"}
      {"op":"unsubscribe","topic":"server:<id>" | "channel:<id>"}
      {"op":"typing","channel_id":"<id>","active":true|false}
      {"op":"read_ack","channel_id":"<id>","message_id":"<id>","inserted_at":"ISO8601"}

    Server -> Client:
      {"op":"auth_ok","user_id":"<uuid>"}
      {"op":"pong"}
      {"op":"subscribed","topic":"..."}
      {"op":"unsubscribed","topic":"..."}
      {"op":"error","code":"...","message":"..."}
      {"op":"event","topic":"...","type":"...","data":{...}}
  """

  @behaviour WebSock

  alias Xamt.{Accounts, Channels, Messages, Servers}
  alias Xamt.Accounts.UserToken
  alias Xamt.Channels.Channel
  alias XamtWeb.{Presence, TypingTracker}
  alias XamtWeb.Ws.Serializer

  @auth_timeout_ms 5_000
  @max_frame_bytes 16_384
  @max_subscriptions 50

  @impl WebSock
  def init(_opts) do
    timer = Process.send_after(self(), :auth_timeout, @auth_timeout_ms)

    {:ok,
     %{
       user: nil,
       token_hash: nil,
       auth_timer: timer,
       # MapSet of server_ids currently subscribed
       servers: MapSet.new(),
       # %{channel_id => server_id}
       channels: %{}
     }}
  end

  @impl WebSock
  def handle_in({text, opcode: :text}, state) when byte_size(text) > @max_frame_bytes do
    {:push, error_frame("payload_too_large", "Frame exceeds size limit"), state}
  end

  def handle_in({text, opcode: :text}, state) do
    case Jason.decode(text) do
      {:ok, %{"op" => _} = frame} ->
        handle_frame(frame, state)

      _ ->
        {:push, error_frame("invalid_json", "Expected JSON object with 'op'"), state}
    end
  end

  def handle_in(_other, state), do: {:ok, state}

  ## Client frames

  defp handle_frame(%{"op" => "ping"}, state) do
    {:push, json_frame(%{op: "pong"}), state}
  end

  defp handle_frame(%{"op" => "auth", "token" => token}, %{user: nil} = state)
       when is_binary(token) do
    case Accounts.get_user_by_api_token(token) do
      {user, token_hash} ->
        if state.auth_timer, do: Process.cancel_timer(state.auth_timer)
        Phoenix.PubSub.subscribe(Xamt.PubSub, UserToken.api_session_topic(token_hash))

        new_state = %{state | user: user, token_hash: token_hash, auth_timer: nil}
        {:push, json_frame(%{op: "auth_ok", user_id: user.id}), new_state}

      nil ->
        {:stop, :normal, {4001, "unauthorized"}, state}
    end
  end

  defp handle_frame(%{"op" => "auth"}, %{user: nil} = state) do
    {:stop, :normal, {4001, "unauthorized"}, state}
  end

  defp handle_frame(%{"op" => "auth"}, %{user: user} = state) do
    {:push, json_frame(%{op: "auth_ok", user_id: user.id}), state}
  end

  # Reject any operational frame before authentication completes
  defp handle_frame(_frame, %{user: nil} = state) do
    {:push, error_frame("unauthorized", "Authenticate first"), state}
  end

  defp handle_frame(%{"op" => "subscribe", "topic" => "server:" <> server_id}, state) do
    cond do
      MapSet.member?(state.servers, server_id) ->
        {:push, json_frame(%{op: "subscribed", topic: "server:#{server_id}"}), state}

      subscription_count(state) >= @max_subscriptions ->
        {:push, error_frame("limit_exceeded", "Too many subscriptions"), state}

      valid_uuid?(server_id) and Servers.member?(server_id, state.user.id) ->
        Phoenix.PubSub.subscribe(Xamt.PubSub, Servers.server_topic(server_id))
        state = %{state | servers: MapSet.put(state.servers, server_id)}
        {:push, json_frame(%{op: "subscribed", topic: "server:#{server_id}"}), state}

      true ->
        {:push, error_frame("forbidden", "Cannot subscribe to server"), state}
    end
  end

  defp handle_frame(%{"op" => "subscribe", "topic" => "channel:" <> channel_id}, state) do
    cond do
      Map.has_key?(state.channels, channel_id) ->
        {:push, json_frame(%{op: "subscribed", topic: "channel:#{channel_id}"}), state}

      subscription_count(state) >= @max_subscriptions ->
        {:push, error_frame("limit_exceeded", "Too many subscriptions"), state}

      true ->
        subscribe_channel(channel_id, state)
    end
  end

  defp handle_frame(%{"op" => "unsubscribe", "topic" => "server:" <> server_id}, state) do
    if MapSet.member?(state.servers, server_id) do
      Phoenix.PubSub.unsubscribe(Xamt.PubSub, Servers.server_topic(server_id))
    end

    state = %{state | servers: MapSet.delete(state.servers, server_id)}
    {:push, json_frame(%{op: "unsubscribed", topic: "server:#{server_id}"}), state}
  end

  defp handle_frame(%{"op" => "unsubscribe", "topic" => "channel:" <> channel_id}, state) do
    state = unsubscribe_channel(channel_id, state)
    {:push, json_frame(%{op: "unsubscribed", topic: "channel:#{channel_id}"}), state}
  end

  defp handle_frame(%{"op" => "typing", "channel_id" => channel_id, "active" => active}, state)
       when is_binary(channel_id) and is_boolean(active) do
    if Map.has_key?(state.channels, channel_id) do
      if active do
        TypingTracker.track_user(self(), channel_id, state.user)
      else
        TypingTracker.untrack_user(self(), channel_id, state.user)
      end
    end

    {:ok, state}
  end

  defp handle_frame(
         %{
           "op" => "read_ack",
           "channel_id" => channel_id,
           "message_id" => message_id,
           "inserted_at" => inserted_at
         },
         state
       )
       when is_binary(channel_id) and is_binary(message_id) and is_binary(inserted_at) do
    if Map.has_key?(state.channels, channel_id) and valid_uuid?(message_id) do
      user_id = state.user.id

      Task.Supervisor.start_child(Xamt.TaskSupervisor, fn ->
        Channels.mark_as_read(user_id, channel_id, message_id, inserted_at)
      end)
    end

    {:ok, state}
  end

  defp handle_frame(%{"op" => op}, state) do
    {:push, error_frame("unknown_op", "Unsupported op: #{inspect(op)}"), state}
  end

  ## Server / PubSub messages

  @impl WebSock
  def handle_info(:auth_timeout, %{user: nil} = state) do
    {:stop, :normal, {4001, "auth_timeout"}, state}
  end

  def handle_info(:auth_timeout, state), do: {:ok, state}

  def handle_info(:session_revoked, state) do
    {:stop, :normal, {4003, "session_revoked"}, state}
  end

  def handle_info(%Phoenix.Socket.Broadcast{event: "disconnect"}, state) do
    {:stop, :normal, {4003, "session_revoked"}, state}
  end

  # Channel message events
  def handle_info({:new_message, msg}, state) do
    push_event("channel:#{msg.channel_id}", "message.created", Serializer.message(msg), state)
  end

  def handle_info({:updated_message, msg}, state) do
    push_event("channel:#{msg.channel_id}", "message.updated", Serializer.message(msg), state)
  end

  def handle_info({:deleted_message, msg}, state) do
    push_event("channel:#{msg.channel_id}", "message.deleted", Serializer.message(msg), state)
  end

  def handle_info({:reaction_changed, msg, summary}, state) do
    push_event(
      "channel:#{msg.channel_id}",
      "reaction.changed",
      %{message_id: msg.id, summary: summary},
      state
    )
  end

  def handle_info({:poll_updated, payload}, state) do
    push_event("channel:#{payload.channel_id}", "poll.updated", payload, state)
  end

  def handle_info({:message_pinned_toggled, msg}, state) do
    push_event(
      "channel:#{msg.channel_id}",
      "message.pinned",
      %{message_id: msg.id, is_pinned: msg.is_pinned},
      state
    )
  end

  def handle_info({:custom_status_changed, user_id, emoji, text}, state) do
    push_event(
      "user:#{user_id}",
      "status.changed",
      %{user_id: to_string(user_id), emoji: emoji, text: text},
      state
    )
  end

  # Typing indicator diffs
  def handle_info({:typing_diff, "typing:channel:" <> channel_id, joins, leaves}, state) do
    push_event(
      "channel:#{channel_id}",
      "typing.diff",
      %{
        joins: Serializer.typing_entries(joins),
        leaves: Serializer.typing_entries(leaves)
      },
      state
    )
  end

  # Presence diffs
  def handle_info(
        %Phoenix.Socket.Broadcast{
          topic: "xamt:channel:" <> channel_id,
          event: "presence_diff",
          payload: %{joins: joins, leaves: leaves}
        },
        state
      ) do
    push_event(
      "channel:#{channel_id}",
      "presence.diff",
      %{
        joins: Serializer.presence_map(joins),
        leaves: Serializer.presence_map(leaves)
      },
      state
    )
  end

  # Server membership & channel list events
  def handle_info({:member_joined, member}, state) do
    push_event("server:#{member.server_id}", "member.joined", Serializer.member(member), state)
  end

  def handle_info({:member_updated, member}, state) do
    state =
      if member.user_id == state.user.id and
           not Xamt.Servers.Permissions.has_permission?(member.permissions, :view_channel) do
        unsubscribe_server_channels(member.server_id, state)
      else
        state
      end

    push_event("server:#{member.server_id}", "member.updated", Serializer.member(member), state)
  end

  def handle_info({:member_removed, member}, state) do
    state =
      if member.user_id == state.user.id do
        Phoenix.PubSub.unsubscribe(Xamt.PubSub, Servers.server_topic(member.server_id))

        state
        |> Map.update!(:servers, &MapSet.delete(&1, member.server_id))
        |> then(&unsubscribe_server_channels(member.server_id, &1))
      else
        state
      end

    push_event(
      "server:#{member.server_id}",
      "member.removed",
      %{server_id: member.server_id, user_id: member.user_id},
      state
    )
  end

  def handle_info({:channels_changed, server_id}, state) do
    push_event("server:#{server_id}", "channels.changed", %{server_id: server_id}, state)
  end

  # Backward compatibility with existing `Servers.broadcast_server(id, {:channels_changed})`
  def handle_info({:channels_changed}, state) do
    frames =
      Enum.map(state.servers, fn server_id ->
        json_frame(%{
          op: "event",
          topic: "server:#{server_id}",
          type: "channels.changed",
          data: %{server_id: server_id}
        })
      end)

    case frames do
      [] -> {:ok, state}
      [frame] -> {:push, frame, state}
      many -> {:push, many, state}
    end
  end

  def handle_info(_ignored, state), do: {:ok, state}

  @impl WebSock
  def terminate(_reason, _state) do
    # Presence, TypingTracker, and PubSub automatically clean up linked subscriptions on process exit.
    :ok
  end

  ## Helpers

  defp subscribe_channel(channel_id, state) do
    with true <- valid_uuid?(channel_id),
         %Channel{} = channel <- Channels.get_channel(channel_id),
         true <- Servers.can?(channel.server_id, state.user.id, :view_channel) do
      msg_topic = Messages.channel_topic(channel.id)
      Phoenix.PubSub.subscribe(Xamt.PubSub, msg_topic)
      Phoenix.PubSub.subscribe(Xamt.PubSub, TypingTracker.topic(channel.id))
      Presence.track_user(self(), msg_topic, state.user)

      online = msg_topic |> Presence.list() |> Serializer.presence_map()
      typing = channel.id |> TypingTracker.list() |> Serializer.typing_entries()

      new_state = %{state | channels: Map.put(state.channels, channel.id, channel.server_id)}

      frames = [
        json_frame(%{op: "subscribed", topic: "channel:#{channel.id}"}),
        json_frame(%{
          op: "event",
          topic: "channel:#{channel.id}",
          type: "presence.state",
          data: %{online: online, typing: typing}
        })
      ]

      {:push, frames, new_state}
    else
      _ ->
        {:push, error_frame("forbidden", "Cannot subscribe to channel"), state}
    end
  end

  defp unsubscribe_channel(channel_id, state) do
    if Map.has_key?(state.channels, channel_id) do
      msg_topic = Messages.channel_topic(channel_id)
      Presence.untrack_user(self(), msg_topic, state.user)
      TypingTracker.untrack_user(self(), channel_id, state.user)
      Phoenix.PubSub.unsubscribe(Xamt.PubSub, msg_topic)
      Phoenix.PubSub.unsubscribe(Xamt.PubSub, TypingTracker.topic(channel_id))
    end

    %{state | channels: Map.delete(state.channels, channel_id)}
  end

  defp unsubscribe_server_channels(server_id, state) do
    state.channels
    |> Enum.filter(fn {_cid, sid} -> sid == server_id end)
    |> Enum.reduce(state, fn {cid, _sid}, acc -> unsubscribe_channel(cid, acc) end)
  end

  defp subscription_count(state), do: MapSet.size(state.servers) + map_size(state.channels)

  defp valid_uuid?(id) when is_binary(id), do: match?({:ok, _}, Ecto.UUID.cast(id))
  defp valid_uuid?(_), do: false

  defp push_event(topic, type, data, state) do
    {:push, json_frame(%{op: "event", topic: topic, type: type, data: data}), state}
  end

  defp error_frame(code, message) do
    json_frame(%{op: "error", code: code, message: message})
  end

  defp json_frame(payload) do
    {:text, Jason.encode!(payload)}
  end
end
