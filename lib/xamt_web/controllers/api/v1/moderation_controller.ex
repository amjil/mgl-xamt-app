defmodule XamtWeb.Api.V1.ModerationController do
  use XamtWeb, :controller

  import XamtWeb.Api.V1.ApiHelpers

  alias Xamt.{Repo, Servers}
  alias Xamt.Servers.Invite
  alias XamtWeb.Ws.Serializer

  def list_invites(conn, %{"server_id" => server_id}) do
    scope = conn.assigns.current_scope

    with {:ok, sid} <- cast_uuid(server_id),
         true <- Servers.can?(sid, scope.user.id, :manage_server) do
      invites = Servers.list_invites(sid)
      ok(conn, Enum.map(invites, &serialize_invite/1))
    else
      {:error, :invalid_id} -> error(conn, :bad_request, "invalid_server_id")
      false -> error(conn, :forbidden, "forbidden")
    end
  end

  def create_invite(conn, %{"server_id" => server_id} = params) do
    scope = conn.assigns.current_scope

    with {:ok, sid} <- cast_uuid(server_id),
         {:ok, invite} <- Servers.create_invite(scope, sid, params) do
      ok(conn, serialize_invite(invite), :created)
    else
      {:error, :invalid_id} ->
        error(conn, :bad_request, "invalid_server_id")

      {:error, :unauthorized} ->
        error(conn, :forbidden, "forbidden")

      {:error, %Ecto.Changeset{} = cs} ->
        error(conn, :unprocessable_entity, "validation_failed", translate_errors(cs))
    end
  end

  def delete_invite(conn, %{"server_id" => server_id, "invite_id" => invite_id}) do
    scope = conn.assigns.current_scope

    with {:ok, sid} <- cast_uuid(server_id),
         {:ok, iid} <- cast_uuid(invite_id),
         %Invite{} <- Repo.get_by(Invite, id: iid, server_id: sid),
         {:ok, _} <- Servers.delete_invite(scope, iid) do
      ok(conn, %{deleted: true})
    else
      {:error, :invalid_id} -> error(conn, :bad_request, "invalid_id")
      nil -> error(conn, :not_found, "invite_not_found")
      {:error, :unauthorized} -> error(conn, :forbidden, "forbidden")
    end
  end

  def change_member_role(conn, %{
        "server_id" => server_id,
        "user_id" => user_id,
        "role" => role
      })
      when role in ~w(admin member) do
    scope = conn.assigns.current_scope

    with {:ok, sid} <- cast_uuid(server_id),
         {:ok, uid} <- cast_uuid(user_id),
         {:ok, member} <- Servers.change_role(scope, sid, uid, role) do
      ok(conn, Serializer.member(member))
    else
      {:error, :invalid_id} -> error(conn, :bad_request, "invalid_id")
      {:error, :not_found} -> error(conn, :not_found, "member_not_found")
      {:error, :unauthorized} -> error(conn, :forbidden, "forbidden")
      {:error, _} -> error(conn, :unprocessable_entity, "role_update_failed")
    end
  end

  def change_member_role(conn, _params), do: error(conn, :unprocessable_entity, "invalid_role")

  def kick_member(conn, %{"server_id" => server_id, "user_id" => user_id}) do
    scope = conn.assigns.current_scope

    with {:ok, sid} <- cast_uuid(server_id),
         {:ok, uid} <- cast_uuid(user_id),
         {:ok, _member} <- Servers.kick_member(scope, sid, uid) do
      ok(conn, %{kicked: true})
    else
      {:error, :invalid_id} -> error(conn, :bad_request, "invalid_id")
      {:error, :not_found} -> error(conn, :not_found, "member_not_found")
      {:error, :unauthorized} -> error(conn, :forbidden, "forbidden")
    end
  end

  defp serialize_invite(%Invite{} = inv) do
    %{
      id: inv.id,
      code: inv.code,
      uses: inv.uses,
      max_uses: inv.max_uses,
      expires_at: inv.expires_at,
      inserted_at: inv.inserted_at
    }
  end
end
