defmodule XamtWeb.Ws.Serializer do
  @moduledoc """
  Converts domain structs into language-agnostic JSON payloads for WebSocket events.
  Keep field names stable so a future Go backend can serve identical frames.
  """

  alias Xamt.Accounts.User
  alias Xamt.Messages
  alias Xamt.Messages.{HtmlSanitizer, LinkPreview, Message}
  alias Xamt.Servers.ServerMember

  def user(%User{} = u) do
    %{
      id: u.id,
      username: u.username,
      display_name: User.display_name(u),
      avatar: u.avatar,
      status_emoji: u.status_emoji,
      status_text: u.status_text,
      global_role: u.global_role,
      is_bot: u.is_bot
    }
  end

  def user(_), do: nil

  def member(%ServerMember{} = m) do
    %{
      server_id: m.server_id,
      user_id: m.user_id,
      role: m.role,
      nickname: m.nickname,
      permissions: m.permissions,
      joined_at: m.joined_at,
      user: if(Ecto.assoc_loaded?(m.user), do: user(m.user), else: nil)
    }
  end

  def message(%Message{} = msg) do
    content = msg.content || %{}
    preview = msg.link_preview

    %{
      id: msg.id,
      channel_id: msg.channel_id,
      user_id: msg.user_id,
      author: if(Ecto.assoc_loaded?(msg.user), do: user(msg.user), else: nil),
      content_type: msg.content_type,
      content_html: if(msg.deleted_at, do: "", else: HtmlSanitizer.sanitize(msg.content_html)),
      plain_text: if(msg.deleted_at, do: "", else: Messages.plain_text(msg)),
      content: serialize_content(msg.content_type, content, msg.deleted_at),
      link_preview: if(msg.deleted_at, do: nil, else: serialize_link_preview(preview)),
      reply_to_id: msg.reply_to_id,
      reply_to: serialize_reply_to(msg.reply_to),
      mentioned_user_ids: msg.mentioned_user_ids || [],
      is_pinned: msg.is_pinned,
      deleted_at: msg.deleted_at,
      inserted_at: msg.inserted_at,
      updated_at: msg.updated_at
    }
  end

  def presence_map(presences) when is_map(presences) do
    Enum.map(presences, fn {user_id, %{metas: metas}} ->
      meta = List.first(metas) || %{}

      %{
        id: to_string(user_id),
        username: meta_get(meta, :username),
        display_name: meta_get(meta, :display_name) || meta_get(meta, :username) || "?",
        avatar: meta_get(meta, :avatar),
        status_emoji: meta_get(meta, :status_emoji),
        status_text: meta_get(meta, :status_text),
        global_role: meta_get(meta, :global_role) || "user"
      }
    end)
  end

  def typing_entries(entries) when is_list(entries) do
    Enum.map(entries, fn {user_id, meta} ->
      %{
        user_id: to_string(user_id),
        display_name: XamtWeb.TypingTracker.display_name(meta)
      }
    end)
  end

  defp serialize_content(_type, _content, %DateTime{}), do: %{}

  defp serialize_content("audio", content, _),
    do: Map.take(content, ["type", "url", "duration"])

  defp serialize_content("gallery", content, _),
    do: Map.take(content, ["type", "images"])

  defp serialize_content("poll", content, _),
    do: Map.take(content, ["type", "question"])

  defp serialize_content(_type, content, _) do
    Map.take(content, ["type", "metadata", "actions", "action_resolution"])
  end

  defp serialize_link_preview(preview) when is_map(preview) and map_size(preview) > 0 do
    preview
    |> Map.put("iframe_src", LinkPreview.iframe_src(preview))
    |> Map.put("safe_audio_url", LinkPreview.audio_sample_url(preview))
    |> Map.put("safe_image_url", LinkPreview.preview_image(preview))
    |> Map.put("safe_page_url", LinkPreview.page_url(preview))
  end

  defp serialize_link_preview(_), do: nil

  defp serialize_reply_to(%Message{} = parent) do
    %{
      id: parent.id,
      user_id: parent.user_id,
      author: if(Ecto.assoc_loaded?(parent.user), do: user(parent.user), else: nil),
      excerpt: if(parent.deleted_at, do: "", else: Messages.excerpt(parent, 60)),
      deleted_at: parent.deleted_at
    }
  end

  defp serialize_reply_to(_), do: nil

  defp meta_get(meta, key) when is_atom(key) do
    Map.get(meta, key) || Map.get(meta, Atom.to_string(key))
  end
end
