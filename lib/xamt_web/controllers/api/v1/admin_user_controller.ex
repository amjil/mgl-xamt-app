defmodule XamtWeb.Api.V1.AdminUserController do
  use XamtWeb, :controller

  import XamtWeb.Api.V1.ApiHelpers

  alias Xamt.{Accounts, Repo, Servers}
  alias Xamt.Accounts.{Scope, User}
  alias XamtWeb.Ws.Serializer

  def index(conn, params) do
    scope = conn.assigns.current_scope
    limit = parse_int(params["limit"], 100, 1, 200)
    query = Map.get(params, "q", "") |> to_string()

    case Accounts.search_users_as_admin(scope, query, limit: limit) do
      {:ok, users} -> ok(conn, Enum.map(users, &Serializer.user/1))
      {:error, :unauthorized} -> error(conn, :forbidden, "forbidden")
    end
  end

  def show(conn, %{"id" => id}) do
    scope = conn.assigns.current_scope

    with true <- User.admin?(scope.user),
         {:ok, uuid} <- cast_uuid(id),
         %User{} = target <- Repo.get(User, uuid) do
      servers = Servers.list_servers_for_user(Scope.for_user(target))

      ok(conn, %{
        user: Serializer.user(target),
        bio: target.bio,
        servers: Enum.map(servers, &%{id: &1.id, name: &1.name, slug: &1.slug})
      })
    else
      false -> error(conn, :forbidden, "forbidden")
      {:error, :invalid_id} -> error(conn, :bad_request, "invalid_user_id")
      nil -> error(conn, :not_found, "user_not_found")
    end
  end

  def update(conn, %{"id" => id} = params) do
    scope = conn.assigns.current_scope

    with true <- User.admin?(scope.user),
         {:ok, uuid} <- cast_uuid(id),
         %User{} = target <- Repo.get(User, uuid),
         attrs = Map.take(params, ["username", "display_name", "bio", "global_role"]),
         {:ok, updated} <- Accounts.update_user_as_admin(scope, target, attrs) do
      ok(conn, %{user: Serializer.user(updated), bio: updated.bio})
    else
      false ->
        error(conn, :forbidden, "forbidden")

      {:error, :invalid_id} ->
        error(conn, :bad_request, "invalid_user_id")

      nil ->
        error(conn, :not_found, "user_not_found")

      {:error, :unauthorized} ->
        error(conn, :forbidden, "forbidden")

      {:error, %Ecto.Changeset{} = cs} ->
        error(conn, :unprocessable_entity, "validation_failed", translate_errors(cs))
    end
  end
end
