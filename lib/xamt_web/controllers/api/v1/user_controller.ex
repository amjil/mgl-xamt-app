defmodule XamtWeb.Api.V1.UserController do
  use XamtWeb, :controller

  import XamtWeb.Api.V1.ApiHelpers

  alias Xamt.{Accounts, Messages, Servers}
  alias XamtWeb.Ws.Serializer

  def show(conn, %{"username" => username}) do
    viewer = conn.assigns.current_scope.user

    case Accounts.get_user_by_username(username) do
      nil ->
        error(conn, :not_found, "user_not_found")

      profile_user ->
        mutual_servers = Servers.list_mutual_servers(viewer.id, profile_user.id)

        recent_messages =
          Messages.list_user_recent_messages(profile_user.id, viewer.id, limit: 10)

        ok(conn, %{
          user: Serializer.user(profile_user),
          bio: profile_user.bio,
          inserted_at: profile_user.inserted_at,
          mutual_servers:
            Enum.map(mutual_servers, fn s ->
              %{id: s.id, name: s.name, slug: s.slug, icon: s.icon}
            end),
          recent_messages:
            Enum.map(recent_messages, fn m ->
              %{
                id: m.id,
                plain_text: Messages.plain_text(m),
                inserted_at: m.inserted_at,
                channel: %{id: m.channel.id, name: m.channel.name, slug: m.channel.slug},
                server: %{
                  id: m.channel.server.id,
                  name: m.channel.server.name,
                  slug: m.channel.server.slug
                }
              }
            end)
        })
    end
  end
end
