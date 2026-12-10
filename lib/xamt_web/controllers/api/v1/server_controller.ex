defmodule XamtWeb.Api.V1.ServerController do
  use XamtWeb, :controller

  import XamtWeb.Api.V1.ApiHelpers

  alias Xamt.{AuthRateLimit, Repo, Servers}
  alias Xamt.Servers.{Invite, Server}
  alias XamtWeb.Ws.Serializer

  def index(conn, _params) do
    scope = conn.assigns.current_scope
    servers = Servers.list_servers_for_user(scope)

    ok(conn, Enum.map(servers, &serialize_server(&1, include_channels: true)))
  end

  def discover(conn, params) do
    scope = conn.assigns.current_scope
    limit = parse_int(params["limit"], 20, 1, 50)
    servers = Servers.list_discoverable_servers(scope, query: params["q"] || "", limit: limit)

    ok(conn, Enum.map(servers, &serialize_server(&1)))
  end

  def create(conn, params) do
    scope = conn.assigns.current_scope

    case Servers.create_server(scope, params) do
      {:ok, server} ->
        ok(conn, serialize_server(server, include_channels: true), :created)

      {:error, :unauthorized} ->
        error(conn, :forbidden, "forbidden")

      {:error, %Ecto.Changeset{} = changeset} ->
        error(conn, :unprocessable_entity, "validation_failed", translate_errors(changeset))
    end
  end

  def update(conn, %{"server_id" => server_id} = params) do
    scope = conn.assigns.current_scope

    with {:ok, uuid} <- cast_uuid(server_id),
         %Server{} <- Repo.get(Server, uuid),
         {:ok, updated} <- Servers.update_server(scope, uuid, params) do
      ok(conn, serialize_server(updated))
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

  def join(conn, %{"server_id" => server_id}) do
    scope = conn.assigns.current_scope

    with {:ok, uuid} <- cast_uuid(server_id),
         %Server{} = server <- Repo.get(Server, uuid) do
      case Servers.join_server(scope, uuid) do
        {:ok, _member} -> ok(conn, serialize_server(server))
        {:error, :already_member} -> ok(conn, serialize_server(server))
        {:error, :unauthorized} -> error(conn, :forbidden, "invite_only")
        {:error, _} -> error(conn, :unprocessable_entity, "join_failed")
      end
    else
      {:error, :invalid_id} -> error(conn, :bad_request, "invalid_server_id")
      nil -> error(conn, :not_found, "server_not_found")
    end
  end

  def show_invite(conn, %{"code" => code}) do
    case Servers.get_invite_by_code(String.trim(code)) do
      nil ->
        error(conn, :not_found, "invite_not_found")

      %Invite{} = invite ->
        ok(conn, %{
          code: invite.code,
          usable: Invite.usable?(invite),
          server: serialize_server(invite.server)
        })
    end
  end

  def redeem_invite(conn, %{"code" => code}) do
    scope = conn.assigns.current_scope

    case AuthRateLimit.check(:invite, scope.user.id) do
      {:error, :rate_limited} ->
        error(conn, :too_many_requests, "rate_limited")

      :ok ->
        case Servers.redeem_invite(scope, String.trim(code)) do
          {:ok, server} -> ok(conn, serialize_server(server))
          {:error, :not_found} -> error(conn, :not_found, "invite_not_found")
          {:error, _} -> error(conn, :gone, "invite_invalid_or_expired")
        end
    end
  end

  def members(conn, %{"server_id" => server_id} = params) do
    scope = conn.assigns.current_scope

    with {:ok, uuid} <- cast_uuid(server_id),
         true <- Servers.member?(uuid, scope.user.id) do
      members =
        case Map.get(params, "q") do
          q when is_binary(q) ->
            limit = parse_int(params["limit"], 8, 1, 50)
            Servers.search_members(uuid, q, limit: limit)

          _ ->
            limit = parse_int(params["limit"], 50, 1, 100)
            offset = parse_int(params["offset"], 0, 0, 10_000)
            Servers.list_members(uuid, limit: limit, offset: offset)
        end

      ok(conn, Enum.map(members, &Serializer.member/1))
    else
      {:error, :invalid_id} -> error(conn, :bad_request, "invalid_server_id")
      false -> error(conn, :forbidden, "forbidden")
    end
  end

  defp serialize_server(%Server{} = s, opts \\ []) do
    base = %{
      id: s.id,
      name: s.name,
      slug: s.slug,
      description: s.description,
      icon: s.icon,
      visibility: s.visibility,
      owner_id: s.owner_id,
      viewer_permissions: s.viewer_permissions,
      inserted_at: s.inserted_at
    }

    if Keyword.get(opts, :include_channels, false) and Ecto.assoc_loaded?(s.channels) do
      Map.put(
        base,
        :channels,
        Enum.map(s.channels, fn ch ->
          %{id: ch.id, name: ch.name, slug: ch.slug, type: ch.type, position: ch.position}
        end)
      )
    else
      base
    end
  end
end
