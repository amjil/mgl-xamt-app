defmodule Xamt.Messages do
  @moduledoc """
  Channel messages and real-time broadcasts.

  Authorization belongs here: prefer scope-taking entry points
  (`create_message/3`, `update_message/3`, `delete_message/3`,
  `toggle_reaction/3`, `get_message_for_user/2`, `list_messages_for_user/3`,
  `list_pinned_messages_for_user/2`, `search_server_messages/3`,
  `search_user_messages/2`, `toggle_bookmark/2`, `list_user_bookmarks/1`)
  over bare `get_message!/1` / `list_messages/2` from LiveViews and HTTP.
  Message HTML is scrubbed by `Xamt.Messages.HtmlSanitizer` before persist.
  Gallery and audio payloads only accept same-origin `/uploads/...` paths.
  """

  import Ecto.Query, warn: false

  import Xamt.Servers.Permissions, only: [has_perm: 2]

  alias Xamt.Accounts.Scope
  alias Xamt.Accounts.User
  alias Xamt.Channels.Channel
  alias Xamt.Channels.LastMessageCache
  alias Xamt.Moderation.AuditLog
  alias Xamt.Repo
  alias Xamt.Servers.Permissions
  alias Xamt.Servers.ServerMember
  alias Xamt.Messages.{Bookmark, Mentions, Message, Polls, RateLimiter, Reactions, Search}

  @default_limit 50

  def create_message(%Scope{user: user}, channel_id, attrs, opts \\ []) when is_map(attrs) do
    raw_html = Map.get(attrs, "content_html") || Map.get(attrs, :content_html)

    with :ok <- validate_html_size(raw_html),
         {content_html, mention_ids} <- Mentions.prepare(raw_html, channel_id),
         :ok <- validate_html_size(content_html),
         attrs <- put_sanitized_html(attrs, content_html),
         content <- build_content(attrs),
         type <- content_type(attrs, content),
         reply_to_id <- normalize_reply_to_id(attrs),
         :ok <- RateLimiter.check_rate(user.id),
         :ok <- authorize_channel_perm(user.id, channel_id, :send_messages),
         :ok <- validate_reply_to(reply_to_id, channel_id),
         :ok <- validate_media_content(content, type),
         :ok <- validate_text_body(type, content_html),
         {:ok, %{message: message}} <-
           insert_message_with_bot_outbox(
             user,
             channel_id,
             %{
               channel_id: channel_id,
               user_id: user.id,
               content: content,
               content_type: type,
               content_html: content_html,
               search_text: Search.normalize(index_text(content_html, content)),
               reply_to_id: reply_to_id
             },
             mention_ids,
             opts
           ) do
      message = preload_message!(message)
      LastMessageCache.put(channel_id, message.id, message.inserted_at)
      broadcast(channel_id, :new_message, strip_for_broadcast(message))
      Xamt.Messages.LinkPreview.maybe_fetch_and_update(message)
      Xamt.Notifications.WebPush.notify_mentions(message)
      {:ok, message}
    end
  end

  def update_message(%Scope{user: user}, message_id, attrs) when is_map(attrs) do
    with {:ok, message} <- fetch_message(message_id),
         :ok <- writable?(message, user) do
      raw_html =
        Map.get(attrs, "content_html") || Map.get(attrs, :content_html) ||
          message.content_html

      previous_mention_ids = message.mentioned_user_ids || []

      with :ok <- validate_html_size(raw_html),
           {content_html, mention_ids} <- Mentions.prepare(raw_html, message.channel_id),
           :ok <- validate_html_size(content_html),
           attrs <- put_sanitized_html(attrs, content_html),
           content <- build_content(attrs, message.content),
           type <- content_type(attrs, content),
           :ok <- validate_media_content(content, type),
           :ok <- validate_text_body(type, content_html),
           {:ok, %{message: message}} <-
             update_message_with_bot_outbox(
               user,
               message,
               %{
                 content: content,
                 content_type: type,
                 content_html: content_html,
                 search_text: Search.normalize(index_text(content_html, content))
               },
               mention_ids,
               previous_mention_ids
             ) do
        message = preload_message!(message)
        broadcast(message.channel_id, :updated_message, strip_for_broadcast(message))
        Xamt.Messages.LinkPreview.maybe_fetch_and_update(message)
        Xamt.Notifications.WebPush.notify_mentions(message, except: previous_mention_ids)
        {:ok, message}
      end
    end
  end

  @doc """
  Soft-deletes a message by writing `deleted_at`.

  When a moderator deletes someone else's message, an audit log row is written
  in the same transaction so the tombstone and the record cannot diverge.
  Authors deleting their own messages do not produce a server audit log.

  Broadcasts the tombstone struct so LiveViews can `stream_insert/3` over the
  existing DOM node instead of removing it.
  """
  def delete_message(%Scope{user: user}, message_id, reason \\ nil) do
    with {:ok, message} <- fetch_message(message_id),
         :ok <- deletable?(message, user) do
      moderated? = message.user_id != user.id

      Ecto.Multi.new()
      |> Ecto.Multi.update(:message, Message.delete_changeset(message))
      |> maybe_insert_message_deleted_log(moderated?, message, user, reason)
      |> maybe_enqueue_message_lifecycle_bot_event(user, message, "message.deleted")
      |> Repo.transaction()
      |> case do
        {:ok, %{message: deleted}} ->
          deleted = preload_message!(deleted)
          LastMessageCache.refresh(deleted.channel_id)
          broadcast(deleted.channel_id, :deleted_message, strip_for_broadcast(deleted))
          {:ok, deleted}

        {:error, _op, value, _changes} ->
          {:error, value}
      end
    end
  end

  def soft_delete_message(scope, message_id, reason \\ nil) do
    delete_message(scope, message_id, reason)
  end

  @doc """
  Toggles `is_pinned` when the actor has `:manage_messages` on the channel.

  Broadcasts `{:message_pinned_toggled, message}` so LiveViews can refresh the
  pin badge in the main stream and the pinned drawer when it is open.
  """
  def toggle_pin_message(%Scope{user: user}, message_id) do
    with {:ok, message} <- fetch_message(message_id),
         :ok <- pinable?(message, user) do
      message
      |> Message.pin_changeset(%{is_pinned: not message.is_pinned})
      |> Repo.update()
      |> case do
        {:ok, updated} ->
          updated = preload_message!(updated)
          broadcast(updated.channel_id, :message_pinned_toggled, strip_for_broadcast(updated))
          {:ok, updated}

        error ->
          error
      end
    end
  end

  @doc "Pinned, non-deleted messages for a channel, newest first."
  def list_pinned_messages(channel_id) do
    from(m in Message,
      where: m.channel_id == ^channel_id and m.is_pinned == true and is_nil(m.deleted_at),
      order_by: [desc: m.inserted_at, desc: m.id],
      preload: [:user]
    )
    |> Repo.all()
  end

  @doc "Like `list_pinned_messages/1`, but requires `:view_channel`."
  def list_pinned_messages_for_user(%Scope{user: user}, channel_id) do
    with :ok <- authorize_channel_perm(user.id, channel_id, :view_channel) do
      {:ok, list_pinned_messages(channel_id)}
    end
  end

  @doc "Like `list_messages/2`, but requires `:view_channel`."
  def list_messages_for_user(%Scope{user: user}, channel_id, opts \\ []) do
    with :ok <- authorize_channel_perm(user.id, channel_id, :view_channel) do
      {:ok, attach_bookmark_flags(list_messages(channel_id, opts), user.id)}
    end
  end

  @doc """
  Recent non-deleted messages by `author_id` that `viewer_id` may view.

  Used on profile pages so visitors only see history in shared channels.
  """
  def list_user_recent_messages(author_id, viewer_id, opts \\ [])
      when is_binary(author_id) and is_binary(viewer_id) do
    limit = Keyword.get(opts, :limit, 10)

    from(m in Message,
      join: c in Channel,
      on: c.id == m.channel_id,
      join: sm in ServerMember,
      on: sm.server_id == c.server_id and sm.user_id == ^viewer_id,
      where: m.user_id == ^author_id and is_nil(m.deleted_at),
      where: has_perm(sm.permissions, :view_channel),
      order_by: [desc: m.inserted_at, desc: m.id],
      limit: ^limit,
      preload: [channel: :server]
    )
    |> Repo.all()
  end

  def list_messages(channel_id, opts \\ []) do
    limit = Keyword.get(opts, :limit, @default_limit)

    case Keyword.get(opts, :around_id) do
      id when is_binary(id) and id != "" ->
        list_messages_around(channel_id, id, limit)

      _ ->
        before_id = Keyword.get(opts, :before_id)
        before_time = Keyword.get(opts, :before_time)

        from(m in Message, where: m.channel_id == ^channel_id)
        |> apply_pagination(before_id, before_time)
        |> fetch_message_page(limit)
    end
  end

  @doc """
  True when `message` is not the newest row in the channel.

  Used by the chat LiveView to avoid inserting live messages into a
  historical window (which would open a gap in the stream).
  """
  def has_newer_messages?(channel_id, %Message{id: id, inserted_at: inserted_at}) do
    Repo.exists?(
      from(m in Message,
        where:
          m.channel_id == ^channel_id and
            (m.inserted_at > ^inserted_at or (m.inserted_at == ^inserted_at and m.id > ^id))
      )
    )
  end

  def has_newer_messages?(_channel_id, _), do: false

  def get_message!(id) do
    from(m in Message, where: m.id == ^id)
    |> with_assoc_joins()
    |> Repo.one!()
    |> attach_mention_ids()
  end

  @doc """
  Loads a message only when the user may view its channel.

  Prefer this (or other scope-taking APIs) over `get_message!/1` from LiveViews
  and controllers so authorization cannot be skipped by accident.
  """
  def get_message_for_user(%Scope{user: user}, id) do
    with {:ok, message} <- fetch_message(id),
         :ok <- authorize_channel_perm(user.id, message.channel_id, :view_channel) do
      {:ok, message}
    end
  end

  @doc """
  Stores Open Graph data on a message without bumping `updated_at`.

  Used by link unfurling so a completed fetch does not mark the message as
  edited. Broadcasts `:updated_message` so LiveViews can `stream_insert/3`.
  """
  def put_link_preview(%Message{} = message, preview)
      when is_map(preview) or is_nil(preview) do
    {count, _} =
      from(m in Message, where: m.id == ^message.id and is_nil(m.deleted_at))
      |> Repo.update_all(set: [link_preview: preview])

    if count == 1 do
      message = get_message!(message.id)
      broadcast(message.channel_id, :updated_message, strip_for_broadcast(message))
      {:ok, message}
    else
      {:error, :not_found}
    end
  end

  @gallery_placeholder "🖼"

  @doc """
  Plain text of a message, used for reply previews and search indexing.

  Messages are stored as editor HTML, so tags have to come off before the text
  is shown out of context or fed to a tsvector. Gallery-only messages (no
  caption) fall back to a short placeholder so replies stay readable.
  """
  def plain_text(%Message{content_html: html, content: content}) do
    index_text(html, content)
  end

  def plain_text(nil), do: ""

  def plain_text(html) when is_binary(html) do
    html
    |> String.replace(~r{<(script|style)\b[^>]*>.*?</\1>}is, " ")
    |> String.replace(~r{<br\s*/?>}i, "\n")
    |> String.replace(~r{</(p|div|li|h[1-6]|blockquote)>}i, "\n")
    |> String.replace(~r{<[^>]+>}, "")
    |> unescape_entities()
    |> String.replace(~r/[ \t]+/, " ")
    |> String.replace(~r/\n{2,}/, "\n")
    |> String.trim()
  end

  defp index_text(html, %{"type" => "gallery", "images" => images} = _content)
       when is_list(images) and images != [] do
    case plain_text(html) do
      "" -> @gallery_placeholder
      text -> text
    end
  end

  defp index_text(_html, %{"type" => "poll", "question" => question})
       when is_binary(question) and question != "" do
    question
  end

  defp index_text(html, _content), do: plain_text(html)

  @entities %{
    "&amp;" => "&",
    "&lt;" => "<",
    "&gt;" => ">",
    "&quot;" => "\"",
    "&#39;" => "'",
    "&apos;" => "'",
    "&nbsp;" => " "
  }

  defp unescape_entities(text) do
    Enum.reduce(@entities, text, fn {entity, char}, acc ->
      String.replace(acc, entity, char)
    end)
  end

  defdelegate search_normalize(text), to: Search, as: :normalize
  defdelegate search_messages(channel_ids, query), to: Search
  defdelegate search_messages(channel_ids, query, opts), to: Search
  defdelegate search_server_messages(scope, server_id, query), to: Search
  defdelegate search_server_messages(scope, server_id, query, opts), to: Search
  defdelegate search_user_messages(scope, query), to: Search
  defdelegate search_user_messages(scope, query, opts), to: Search

  @doc """
  Toggles a personal bookmark on a message the user can view.

  Bookmarks are private: they are not broadcast. Deleted messages cannot be
  saved. Returns the message with `is_bookmarked_by_me` set to the new state.
  """
  def toggle_bookmark(%Scope{user: user} = scope, message_id) when is_binary(message_id) do
    with {:ok, message} <- get_message_for_user(scope, message_id),
         :ok <- bookmarkable?(message) do
      case Repo.delete_all(
             from(b in Bookmark, where: b.user_id == ^user.id and b.message_id == ^message.id)
           ) do
        {count, _} when count > 0 ->
          {:ok, %{message | is_bookmarked_by_me: false}}

        {0, _} ->
          %Bookmark{}
          |> Bookmark.changeset(%{user_id: user.id, message_id: message.id})
          |> Repo.insert(on_conflict: :nothing, conflict_target: [:user_id, :message_id])
          |> case do
            {:ok, _} -> {:ok, %{message | is_bookmarked_by_me: true}}
            {:error, %Ecto.Changeset{} = changeset} -> {:error, changeset}
          end
      end
    end
  end

  @doc """
  Bookmarked messages for the current user, newest first.

  Only rows the user may still view are returned. Soft-deleted messages are skipped.
  """
  def list_user_bookmarks(scope, opts \\ [])

  def list_user_bookmarks(%Scope{user: user}, opts) when not is_nil(user) do
    limit = Keyword.get(opts, :limit, 50)

    from(b in Bookmark,
      where: b.user_id == ^user.id,
      join: m in assoc(b, :message),
      join: c in assoc(m, :channel),
      join: sm in ServerMember,
      on: sm.server_id == c.server_id and sm.user_id == ^user.id,
      where: is_nil(m.deleted_at) and has_perm(sm.permissions, :view_channel),
      order_by: [desc: b.inserted_at, desc: b.id],
      limit: ^limit,
      select: b
    )
    |> Repo.all()
    |> Repo.preload(message: [:user, channel: :server])
    |> Enum.map(fn bookmark ->
      %{bookmark.message | is_bookmarked_by_me: true}
    end)
  end

  def list_user_bookmarks(_, _opts), do: []

  @doc """
  Sets `is_bookmarked_by_me` on each message from a single lookup of the user's
  bookmarks among `messages`.
  """
  def attach_bookmark_flags(messages, user_id) when is_list(messages) and is_binary(user_id) do
    ids = Enum.map(messages, & &1.id)
    bookmarked = MapSet.new(bookmarked_message_ids(user_id, ids))

    Enum.map(messages, fn message ->
      %{message | is_bookmarked_by_me: MapSet.member?(bookmarked, message.id)}
    end)
  end

  def attach_bookmark_flags(messages, _user_id), do: messages

  def bookmarked_message_ids(_user_id, []), do: []

  def bookmarked_message_ids(user_id, message_ids) when is_list(message_ids) do
    from(b in Bookmark,
      where: b.user_id == ^user_id and b.message_id in ^message_ids,
      select: b.message_id
    )
    |> Repo.all()
  end

  @doc """
  Shortens `plain_text/1` for the quoted preview shown above a reply.
  """
  def excerpt(message, limit \\ 60) do
    text = plain_text(message)

    if String.length(text) > limit do
      String.slice(text, 0, limit) <> "…"
    else
      text
    end
  end

  ## Polls

  @doc """
  Creates a poll message with question and options in one transaction.

  Broadcasts `:new_message` like other creates. Options must be 2..10 non-empty
  strings. Poll content is immutable after create.
  """
  def create_poll_message(%Scope{user: user}, channel_id, attrs) when is_map(attrs) do
    question =
      (Map.get(attrs, "question") || Map.get(attrs, :question) || "")
      |> to_string()
      |> String.trim()

    options =
      (Map.get(attrs, "options") || Map.get(attrs, :options) || [])
      |> List.wrap()
      |> Enum.map(&(to_string(&1) |> String.trim()))
      |> Enum.reject(&(&1 == ""))

    allow_multiple =
      truthy_flag?(Map.get(attrs, "allow_multiple") || Map.get(attrs, :allow_multiple))

    # Default open; only explicit false / "false" closes voter details.
    # Do not use `||` — `false` is falsy in Elixir and would be dropped.
    results_open = open_results_flag?(attrs)

    {min_opts, max_opts} = Polls.option_limits()
    reply_to_id = normalize_reply_to_id(attrs)

    cond do
      question == "" ->
        {:error, :invalid_poll}

      length(options) < min_opts or length(options) > max_opts ->
        {:error, :invalid_poll}

      true ->
        content_html = poll_question_html(question)
        content = %{"type" => "poll", "question" => question}

        with :ok <- RateLimiter.check_rate(user.id),
             :ok <- authorize_channel_perm(user.id, channel_id, :send_messages),
             :ok <- validate_reply_to(reply_to_id, channel_id),
             {:ok, message} <-
               Repo.transact(fn ->
                 with {:ok, message} <-
                        %Message{}
                        |> Message.changeset(%{
                          channel_id: channel_id,
                          user_id: user.id,
                          content: content,
                          content_type: "poll",
                          content_html: content_html,
                          search_text: Search.normalize(question),
                          reply_to_id: reply_to_id
                        })
                        |> Repo.insert() do
                   _poll =
                     Polls.insert_for_message!(
                       message.id,
                       question,
                       options,
                       allow_multiple,
                       results_open
                     )

                   {:ok, message}
                 end
               end) do
          message = preload_message!(message)
          LastMessageCache.put(channel_id, message.id, message.inserted_at)
          broadcast(channel_id, :new_message, strip_for_broadcast(message))
          {:ok, message}
        end
    end
  end

  defp poll_question_html(question) do
    escaped =
      question
      |> String.replace("&", "&amp;")
      |> String.replace("<", "&lt;")
      |> String.replace(">", "&gt;")
      |> String.replace("\"", "&quot;")

    "<p>#{escaped}</p>"
  end

  defp open_results_flag?(attrs) do
    value =
      case Map.fetch(attrs, "results_open") do
        {:ok, v} ->
          v

        :error ->
          case Map.fetch(attrs, :results_open) do
            {:ok, v} -> v
            :error -> true
          end
      end

    value not in [false, "false"]
  end

  defp truthy_flag?(true), do: true
  defp truthy_flag?("true"), do: true
  defp truthy_flag?("on"), do: true
  defp truthy_flag?(_), do: false

  @doc """
  Toggles the user's vote on a poll option.

  Broadcasts `{:poll_updated, payload}` so LiveViews can animate bars without
  re-streaming the message.
  """
  def toggle_vote(%Scope{user: user}, poll_id, option_id) do
    with :ok <- RateLimiter.check_rate({:vote, user.id}, interaction_rate_opts(:vote)),
         {:ok, poll} <- fetch_poll(poll_id),
         {:ok, message} <- fetch_message(poll.message_id),
         :ok <- authorize_channel_perm(user.id, message.channel_id, :view_channel) do
      if match?(%DateTime{}, message.deleted_at) do
        {:error, :deleted}
      else
        case Polls.toggle_vote(user.id, poll_id, option_id) do
          {:ok, poll_summary} ->
            payload = %{
              channel_id: message.channel_id,
              message_id: message.id,
              user_id: user.id,
              poll: poll_summary
            }

            Phoenix.PubSub.broadcast(
              Xamt.PubSub,
              channel_topic(message.channel_id),
              {:poll_updated, payload}
            )

            {:ok, payload}

          {:error, reason} ->
            {:error, reason}
        end
      end
    end
  end

  @doc """
  Returns who voted for each option.

  Open polls: any channel member. Closed polls: only the message author.
  """
  def get_poll_details(%Scope{user: user}, poll_id) do
    with {:ok, poll} <- fetch_poll(poll_id),
         {:ok, message} <- fetch_message(poll.message_id),
         :ok <- authorize_channel_perm(user.id, message.channel_id, :view_channel),
         :ok <- authorize_poll_details(poll, message, user) do
      case Polls.details(poll_id) do
        nil -> {:error, :not_found}
        details -> {:ok, Map.put(details, :author_id, message.user_id)}
      end
    end
  end

  defp authorize_poll_details(%{results_open: true}, _message, _user), do: :ok

  defp authorize_poll_details(%{results_open: false}, %{user_id: author_id}, %{id: user_id})
       when author_id == user_id,
       do: :ok

  defp authorize_poll_details(_poll, _message, _user), do: {:error, :forbidden}

  defp fetch_poll(id) do
    case Polls.get_poll_with_options(id) do
      nil -> {:error, :not_found}
      poll -> {:ok, poll}
    end
  end

  defdelegate poll_summary(message_ids), to: Polls, as: :summary
  defdelegate poll_votes_for_user(user_id, poll_ids), to: Polls, as: :votes_for_user

  ## Reactions

  @doc """
  Adds the user's reaction, or removes it when it is already there.

  Broadcasts the affected message together with its new summary so subscribers
  can re-insert the stream item without another query.
  """
  def toggle_reaction(%Scope{user: user}, message_id, emoji) do
    with :ok <- RateLimiter.check_rate({:reaction, user.id}, interaction_rate_opts(:reaction)),
         {:ok, message} <- fetch_message(message_id),
         :ok <- authorize_channel_perm(user.id, message.channel_id, :view_channel) do
      if match?(%DateTime{}, message.deleted_at) do
        {:error, :deleted}
      else
        with {:ok, action, _reaction} <- Reactions.toggle_on(message, user, emoji) do
          summary = Map.get(Reactions.summary([message.id]), message.id, %{})

          Phoenix.PubSub.broadcast(
            Xamt.PubSub,
            channel_topic(message.channel_id),
            {:reaction_changed, strip_for_broadcast(message), summary}
          )

          maybe_enqueue_reaction_added_bot_event(user, message, emoji, summary, action)
          {:ok, summary}
        end
      end
    end
  end

  defp writable?(%Message{deleted_at: %DateTime{}}, _user), do: {:error, :deleted}
  defp writable?(%Message{user_id: user_id}, %{id: user_id}), do: :ok
  defp writable?(_message, _user), do: {:error, :unauthorized}

  defp deletable?(%Message{deleted_at: %DateTime{}}, _user), do: {:error, :deleted}
  defp deletable?(%Message{user_id: user_id}, %{id: user_id}), do: :ok

  defp deletable?(%Message{} = message, user) do
    authorize_channel_perm(user.id, message.channel_id, :manage_messages)
  end

  defp pinable?(%Message{deleted_at: %DateTime{}}, _user), do: {:error, :deleted}

  defp pinable?(%Message{} = message, user) do
    authorize_channel_perm(user.id, message.channel_id, :manage_messages)
  end

  defp bookmarkable?(%Message{deleted_at: %DateTime{}}), do: {:error, :deleted}
  defp bookmarkable?(%Message{}), do: :ok

  defp maybe_insert_message_deleted_log(multi, false, _message, _user, _reason) do
    Ecto.Multi.put(multi, :audit_log, nil)
  end

  defp maybe_insert_message_deleted_log(multi, true, message, user, reason) do
    snippet =
      message
      |> plain_text()
      |> String.slice(0, 100)

    attrs = %{
      server_id: channel_server_id(message.channel_id),
      actor_id: user.id,
      target_user_id: message.user_id,
      target_resource_id: message.id,
      action: "message_deleted",
      reason: present_reason(reason),
      metadata: %{
        "channel_id" => message.channel_id,
        "content_snippet" => snippet,
        "actor_username" => user.username,
        "target_username" => message_author_username(message)
      }
    }

    Ecto.Multi.insert(multi, :audit_log, AuditLog.changeset(%AuditLog{}, attrs))
  end

  defp message_author_username(%{user: %User{username: username}}), do: username
  defp message_author_username(_), do: nil

  defp present_reason(reason) when is_binary(reason) do
    case String.trim(reason) do
      "" -> nil
      trimmed -> trimmed
    end
  end

  defp present_reason(_), do: nil

  defp authorize_channel_perm(user_id, channel_id, perm) do
    case member_permissions(user_id, channel_id) do
      nil ->
        {:error, :unauthorized}

      perms ->
        if Permissions.has_permission?(perms, perm), do: :ok, else: {:error, :unauthorized}
    end
  end

  defp member_permissions(user_id, channel_id) do
    from(m in ServerMember,
      join: c in Channel,
      on: c.server_id == m.server_id,
      where: m.user_id == ^user_id and c.id == ^channel_id,
      select: m.permissions
    )
    |> Repo.one()
  end

  defdelegate reaction_summary(message_ids), to: Reactions, as: :summary

  # Join-bind belongs_to associations so list/get is one round-trip for the
  # message, author, quoted message, and quoted author. `mentions` stays a
  # separate preload: joining has_many would cartesian-expand the page.
  # Reactions are the same shape, but the UI needs `{emoji => [user_id]}`
  # so `reaction_summary/1` issues one aggregated query instead of loading
  # `reactions: :user` structs.
  defp with_assoc_joins(query) do
    from m in query,
      join: u in assoc(m, :user),
      left_join: r in assoc(m, :reply_to),
      left_join: ru in assoc(r, :user),
      preload: [:mentions, user: u, reply_to: {r, user: ru}]
  end

  # Reload after insert/update/delete so PubSub payloads include nested
  # `reply_to.user` (the quote chip renders "replied to @someone").
  defp preload_message!(%Message{id: id}), do: get_message!(id)

  defp fetch_message_page(query, limit) do
    query
    |> with_assoc_joins()
    |> order_by([m], desc: m.inserted_at, desc: m.id)
    |> limit(^limit)
    |> Repo.all()
    |> Enum.map(&attach_mention_ids/1)
    |> Enum.reverse()
  end

  # If the target is already in the latest page, keep that page so jumping
  # to a recent hit does not hide newer messages. Otherwise load a page
  # that ends at the target so search / reply / highlight can scroll to it.
  defp list_messages_around(channel_id, around_id, limit) do
    latest = list_messages(channel_id, limit: limit)

    if Enum.any?(latest, &(&1.id == around_id)) do
      latest
    else
      case Repo.one(
             from(m in Message,
               where: m.id == ^around_id and m.channel_id == ^channel_id,
               select: {m.id, m.inserted_at}
             )
           ) do
        {id, ts} ->
          from(m in Message, where: m.channel_id == ^channel_id)
          |> where(
            [m],
            m.inserted_at < ^ts or (m.inserted_at == ^ts and m.id <= ^id)
          )
          |> fetch_message_page(limit)

        nil ->
          latest
      end
    end
  end

  defp apply_pagination(query, before_id, before_time) do
    cond do
      before_id && before_time ->
        where(
          query,
          [m],
          m.inserted_at < ^before_time or
            (m.inserted_at == ^before_time and m.id < ^before_id)
        )

      before_id ->
        case Repo.get(Message, before_id) do
          %Message{inserted_at: ts, id: id} ->
            where(
              query,
              [m],
              m.inserted_at < ^ts or (m.inserted_at == ^ts and m.id < ^id)
            )

          nil ->
            query
        end

      before_time ->
        where(query, [m], m.inserted_at < ^before_time)

      true ->
        query
    end
  end

  # Only same-origin upload paths may appear in gallery/audio payloads.
  # Clients cannot inject arbitrary https:// media URLs via content maps.
  @upload_path_re ~r|^/uploads/[A-Za-z0-9._-]+$|

  defp build_content(attrs, existing \\ %{}) do
    raw =
      case Map.get(attrs, "content") || Map.get(attrs, :content) do
        map when is_map(map) ->
          map

        _ ->
          html =
            Map.get(attrs, "content_html") || Map.get(attrs, :content_html) ||
              Map.get(existing, "html")

          json =
            Map.get(attrs, "content_json") || Map.get(attrs, :content_json) ||
              Map.get(existing, "json")

          type = content_type(attrs, existing)

          %{
            "type" => type,
            "html" => html,
            "json" => json
          }
          |> Enum.reject(fn {_k, v} -> is_nil(v) end)
          |> Map.new()
      end

    sanitize_media_content(raw, content_type(attrs, raw))
  end

  defp content_type(attrs, content) when is_map(content) do
    Map.get(attrs, "content_type") ||
      Map.get(attrs, :content_type) ||
      Map.get(content, "type") ||
      "rich_text"
  end

  defp sanitize_media_content(content, "gallery") when is_map(content) do
    images =
      content
      |> Map.get("images", [])
      |> List.wrap()
      |> Enum.map(&sanitize_gallery_image/1)
      |> Enum.reject(&is_nil/1)
      |> Enum.take(10)

    content
    |> Map.take(["html", "json", "blocks"])
    |> Map.merge(%{"type" => "gallery", "images" => images})
  end

  defp sanitize_media_content(content, "audio") when is_map(content) do
    case Map.get(content, "url") do
      url when is_binary(url) ->
        if safe_upload_path?(url) do
          maybe_put_audio_duration(%{"type" => "audio", "url" => url}, content)
        else
          %{"type" => "audio"}
        end

      _ ->
        %{"type" => "audio"}
    end
  end

  defp sanitize_media_content(content, type) when is_map(content) do
    content
    |> Map.drop(["images", "url"])
    |> Map.put("type", type)
  end

  defp maybe_put_audio_duration(payload, content) do
    case parse_audio_duration(Map.get(content, "duration")) do
      nil -> payload
      seconds -> Map.put(payload, "duration", seconds)
    end
  end

  defp parse_audio_duration(n) when is_integer(n) and n in 1..60, do: n

  defp parse_audio_duration(n) when is_float(n) do
    n |> round() |> parse_audio_duration()
  end

  defp parse_audio_duration(value) when is_binary(value) do
    case Integer.parse(value) do
      {n, ""} -> parse_audio_duration(n)
      _ -> nil
    end
  end

  defp parse_audio_duration(_), do: nil

  defp sanitize_gallery_image(%{"thumb" => thumb, "original" => original})
       when is_binary(thumb) and is_binary(original) do
    if safe_upload_path?(thumb) and safe_upload_path?(original) do
      %{"thumb" => thumb, "original" => original}
    end
  end

  defp sanitize_gallery_image(_), do: nil

  def safe_upload_path?(url) when is_binary(url), do: Regex.match?(@upload_path_re, url)
  def safe_upload_path?(_), do: false

  defp validate_media_content(%{"type" => "gallery", "images" => images}, "gallery")
       when is_list(images) and images != [],
       do: :ok

  defp validate_media_content(%{"type" => "audio", "url" => url}, "audio")
       when is_binary(url),
       do: :ok

  defp validate_media_content(_content, type) when type in ["gallery", "audio"],
    do: {:error, :invalid_content}

  defp validate_media_content(_content, _type), do: :ok

  defp validate_text_body(type, html) when type in ["rich_text", "plain_text"] do
    if String.trim(plain_text(html)) == "" do
      {:error, :invalid_content}
    else
      :ok
    end
  end

  defp validate_text_body(_type, _html), do: :ok

  defp validate_html_size(html) when is_binary(html) do
    if String.length(html) <= Message.max_content_html(), do: :ok, else: {:error, :too_long}
  end

  defp validate_html_size(_), do: :ok

  # Strip nested payload we do not need on the wire.
  # LiveView rendering only depends on `content_html` and `user`, except
  # audio (`type` + `url` + optional `duration`) and gallery (`type` + `images`) which need structured
  # content to mount players / photo grids without refetching.
  # Clear the editor AST so PubSub does not copy it into every subscriber heap.
  # Large `content_html` binaries are refcounted and shared by the BEAM with no copy cost.
  defp strip_for_broadcast(%Message{} = message) do
    reply_to =
      case message.reply_to do
        %Message{} = parent -> %{parent | content: broadcast_content(parent.content)}
        other -> other
      end

    message = attach_mention_ids(message)

    %{message | content: broadcast_content(message.content), reply_to: reply_to}
  end

  defp broadcast_content(%{"type" => "audio"} = content),
    do: Map.take(content, ["type", "url", "duration"])

  defp broadcast_content(%{"type" => "gallery"} = content),
    do: Map.take(content, ["type", "images"])

  defp broadcast_content(%{"type" => "poll"} = content),
    do: Map.take(content, ["type", "question"])

  defp broadcast_content(content) when is_map(content) do
    Map.take(content, ["type", "metadata", "actions", "action_resolution"])
  end

  defp broadcast_content(_), do: %{}

  defp attach_mention_ids(%Message{} = message) do
    ids =
      case message.mentions do
        mentions when is_list(mentions) -> Enum.map(mentions, & &1.user_id)
        _ -> message.mentioned_user_ids || []
      end

    %{message | mentioned_user_ids: ids}
  end

  defp attach_mention_ids(other), do: other

  defp put_sanitized_html(attrs, content_html) when is_map(attrs) do
    attrs
    |> Map.put("content_html", content_html)
    |> Map.put(:content_html, content_html)
    |> maybe_put_nested_html(content_html)
  end

  defp maybe_put_nested_html(attrs, content_html) do
    case Map.get(attrs, "content") || Map.get(attrs, :content) do
      content when is_map(content) ->
        Map.put(attrs, "content", Map.put(content, "html", content_html))

      _ ->
        attrs
    end
  end

  defp normalize_reply_to_id(attrs) when is_map(attrs) do
    case Map.get(attrs, "reply_to_id") || Map.get(attrs, :reply_to_id) do
      id when is_binary(id) and id != "" -> id
      _ -> nil
    end
  end

  defp validate_reply_to(nil, _channel_id), do: :ok

  defp validate_reply_to(reply_to_id, channel_id) when is_binary(reply_to_id) do
    case Repo.one(
           from(m in Message,
             where: m.id == ^reply_to_id and is_nil(m.deleted_at),
             select: m.channel_id
           )
         ) do
      ^channel_id -> :ok
      _ -> {:error, :invalid_reply}
    end
  end

  defp fetch_message(id) do
    case Repo.one(from(m in Message, where: m.id == ^id) |> with_assoc_joins()) do
      %Message{} = message -> {:ok, attach_mention_ids(message)}
      nil -> {:error, :not_found}
    end
  end

  defp channel_server_id(channel_id) do
    Repo.one(from c in Channel, where: c.id == ^channel_id, select: c.server_id)
  end

  defp broadcast(channel_id, event, message) do
    Phoenix.PubSub.broadcast(
      Xamt.PubSub,
      channel_topic(channel_id),
      {event, message}
    )
  end

  def channel_topic(channel_id), do: "xamt:channel:#{channel_id}"

  # Reactions / votes share the message limiter ETS but use their own keys so
  # a tap-happy reactor cannot exhaust the send-message quota.
  defp interaction_rate_opts(kind) when kind in [:reaction, :vote] do
    conf = Application.get_env(:xamt, RateLimiter, [])
    fallback_limit = Keyword.get(conf, :limit, 20)
    fallback_window = Keyword.get(conf, :window_seconds, 3)

    [
      limit: Keyword.get(conf, :"#{kind}_limit", fallback_limit),
      window_seconds: Keyword.get(conf, :"#{kind}_window_seconds", fallback_window)
    ]
  end

  defp insert_message_with_bot_outbox(user, channel_id, message_attrs, mention_ids, opts) do
    multi =
      Ecto.Multi.new()
      |> Ecto.Multi.insert(:message, Message.changeset(%Message{}, message_attrs))
      |> maybe_insert_bot_nonce(Keyword.get(opts, :bot_nonce))
      |> Ecto.Multi.run(:mentions, fn _repo, %{message: message} ->
        :ok = Mentions.replace(message.id, mention_ids)
        {:ok, mention_ids}
      end)
      |> maybe_enqueue_message_lifecycle_bot_event(user, channel_id, "message.created")
      |> maybe_enqueue_bot_mentioned_events(user, channel_id, mention_ids)

    case Repo.transaction(multi) do
      {:ok, result} -> {:ok, result}
      {:error, :bot_nonce, %Ecto.Changeset{}, _changes} -> {:error, :duplicate_nonce}
      {:error, _op, value, _changes} -> {:error, value}
    end
  end

  defp maybe_insert_bot_nonce(multi, {installation_id, nonce})
       when is_binary(installation_id) and is_binary(nonce) and nonce != "" do
    Ecto.Multi.insert(multi, :bot_nonce, fn %{message: message} ->
      Xamt.Bots.BotIdempotencyKey.changeset(%Xamt.Bots.BotIdempotencyKey{}, %{
        bot_installation_id: installation_id,
        nonce: nonce,
        message_id: message.id
      })
    end)
  end

  defp maybe_insert_bot_nonce(multi, _), do: multi

  defp update_message_with_bot_outbox(user, message, attrs, mention_ids, previous_mention_ids) do
    newly_mentioned = mention_ids -- previous_mention_ids

    multi =
      Ecto.Multi.new()
      |> Ecto.Multi.update(:message, Message.changeset(message, attrs))
      |> Ecto.Multi.run(:mentions, fn _repo, %{message: updated} ->
        :ok = Mentions.replace(updated.id, mention_ids)
        {:ok, mention_ids}
      end)
      |> maybe_enqueue_message_lifecycle_bot_event(user, message.channel_id, "message.updated")
      |> maybe_enqueue_bot_mentioned_events(user, message.channel_id, newly_mentioned)

    case Repo.transaction(multi) do
      {:ok, result} -> {:ok, result}
      {:error, _op, value, _changes} -> {:error, value}
    end
  end

  defp maybe_enqueue_message_lifecycle_bot_event(multi, user, %Message{} = message, event_type) do
    maybe_enqueue_message_lifecycle_bot_event(
      multi,
      user,
      message.channel_id,
      event_type,
      message
    )
  end

  defp maybe_enqueue_message_lifecycle_bot_event(multi, user, channel_id, event_type)
       when is_binary(channel_id) do
    maybe_enqueue_message_lifecycle_bot_event(multi, user, channel_id, event_type, nil)
  end

  defp maybe_enqueue_message_lifecycle_bot_event(
         multi,
         user,
         channel_id,
         event_type,
         seed_message
       ) do
    Xamt.Bots.Dispatcher.enqueue_event_multi(multi, :bot_events, fn changes ->
      message = Map.get(changes, :message) || seed_message
      server_id = channel_server_id(channel_id)
      author_type = if user.is_bot, do: "bot", else: "user"
      reply_context = build_reply_webhook_context(message)
      msg_metadata = get_in((message && message.content) || %{}, ["metadata"])

      %{
        server_id: server_id,
        channel_id: channel_id,
        event_type: event_type,
        actor_is_bot: user.is_bot,
        payload: %{
          "data" => %{
            "message_id" => message && message.id,
            "channel_id" => channel_id,
            "server_id" => server_id,
            "reply_to" => reply_context,
            "metadata" => msg_metadata,
            "author" => %{
              "type" => author_type,
              "id" => user.id,
              "username" => user.username,
              "global_role" => user.global_role
            },
            "content" => message && plain_text(message)
          },
          "message" => %{
            "id" => message && message.id,
            "body" => message && plain_text(message),
            "metadata" => msg_metadata,
            "reply_to" => reply_context,
            "author" => %{
              "type" => author_type,
              "id" => user.id,
              "username" => user.username,
              "global_role" => user.global_role
            }
          }
        }
      }
    end)
  end

  defp maybe_enqueue_bot_mentioned_events(multi, _user, _channel_id, []), do: multi

  defp maybe_enqueue_bot_mentioned_events(multi, user, channel_id, mention_ids)
       when is_list(mention_ids) do
    Xamt.Bots.Dispatcher.enqueue_event_multi(multi, :bot_mention_events, fn changes ->
      message = Map.fetch!(changes, :message)
      server_id = channel_server_id(channel_id)
      mentioned_bot_ids = bot_ids_for_user_ids(mention_ids)
      author_type = if user.is_bot, do: "bot", else: "user"
      reply_context = build_reply_webhook_context(message)
      msg_metadata = get_in(message.content || %{}, ["metadata"])

      %{
        server_id: server_id,
        channel_id: channel_id,
        event_type: "bot.mentioned",
        actor_is_bot: user.is_bot,
        only_bot_ids: mentioned_bot_ids,
        payload: %{
          "data" => %{
            "message_id" => message.id,
            "channel_id" => channel_id,
            "server_id" => server_id,
            "mentioned_bot_ids" => mentioned_bot_ids,
            "reply_to" => reply_context,
            "metadata" => msg_metadata,
            "author" => %{
              "type" => author_type,
              "id" => user.id,
              "username" => user.username,
              "global_role" => user.global_role
            },
            "content" => plain_text(message)
          },
          "message" => %{
            "id" => message.id,
            "body" => plain_text(message),
            "metadata" => msg_metadata,
            "reply_to" => reply_context,
            "author" => %{
              "type" => author_type,
              "id" => user.id,
              "username" => user.username,
              "global_role" => user.global_role
            }
          }
        }
      }
    end)
  end

  defp build_reply_webhook_context(%{reply_to_id: reply_id}) when is_binary(reply_id) do
    case Repo.get(Message, reply_id) do
      %Message{} = parent ->
        %{
          "id" => parent.id,
          "author_id" => parent.user_id,
          "body" => plain_text(parent),
          "metadata" => get_in(parent.content || %{}, ["metadata"])
        }

      _ ->
        nil
    end
  end

  defp build_reply_webhook_context(_), do: nil

  defp bot_ids_for_user_ids(user_ids) when is_list(user_ids) do
    from(b in Xamt.Bots.Bot, where: b.bot_user_id in ^user_ids, select: b.id)
    |> Repo.all()
  end

  defp maybe_enqueue_reaction_added_bot_event(_user, _message, _emoji, _summary, :removed),
    do: :ok

  defp maybe_enqueue_reaction_added_bot_event(user, message, emoji, summary, :added) do
    current_count = summary |> Map.get(emoji, []) |> length()

    case channel_server_id(message.channel_id) do
      nil ->
        :ok

      server_id ->
        member = Xamt.Servers.get_member(server_id, user.id)
        msg_metadata = get_in(message.content || %{}, ["metadata"])

        Xamt.Bots.Dispatcher.enqueue_event(%{
          server_id: server_id,
          channel_id: message.channel_id,
          event_type: "reaction.added",
          actor_is_bot: user.is_bot,
          payload: %{
            "emoji" => emoji,
            "reaction_count" => current_count,
            "reactor_id" => user.id,
            "reactor" => %{
              "id" => user.id,
              "username" => user.username,
              "display_name" => user.display_name || user.username,
              "global_role" => user.global_role,
              "member_role" => member && member.role
            },
            "message" => %{
              "id" => message.id,
              "body" => plain_text(message),
              "author_id" => message.user_id,
              "metadata" => msg_metadata
            }
          }
        })
    end
  end
end
