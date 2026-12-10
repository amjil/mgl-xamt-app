defmodule XamtWeb.Api.V1.PollController do
  use XamtWeb, :controller

  import XamtWeb.Api.V1.ApiHelpers

  alias Xamt.Messages
  alias XamtWeb.Ws.Serializer

  def create(conn, %{"channel_id" => channel_id} = params) do
    scope = conn.assigns.current_scope

    with {:ok, uuid} <- cast_uuid(channel_id),
         {:ok, message} <- Messages.create_poll_message(scope, uuid, params) do
      ok(conn, Serializer.message(message), :created)
    else
      {:error, :invalid_id} -> error(conn, :bad_request, "invalid_channel_id")
      {:error, :unauthorized} -> error(conn, :forbidden, "forbidden")
      {:error, :rate_limited} -> error(conn, :too_many_requests, "rate_limited")
      {:error, :invalid_poll} -> error(conn, :unprocessable_entity, "invalid_poll")
      {:error, _} -> error(conn, :unprocessable_entity, "poll_create_failed")
    end
  end

  def vote(conn, %{"poll_id" => poll_id, "option_id" => option_id}) do
    scope = conn.assigns.current_scope

    with {:ok, pid} <- cast_uuid(poll_id),
         {:ok, oid} <- cast_uuid(option_id),
         {:ok, payload} <- Messages.toggle_vote(scope, pid, oid) do
      ok(conn, payload)
    else
      {:error, :invalid_id} -> error(conn, :bad_request, "invalid_id")
      {:error, :rate_limited} -> error(conn, :too_many_requests, "rate_limited")
      {:error, :not_found} -> error(conn, :not_found, "poll_not_found")
      {:error, :invalid_option} -> error(conn, :unprocessable_entity, "invalid_option")
      {:error, :unauthorized} -> error(conn, :forbidden, "forbidden")
      {:error, :deleted} -> error(conn, :gone, "message_deleted")
      {:error, _} -> error(conn, :unprocessable_entity, "vote_failed")
    end
  end

  def vote(conn, _params), do: error(conn, :bad_request, "missing_option_id")

  def details(conn, %{"poll_id" => poll_id}) do
    scope = conn.assigns.current_scope

    with {:ok, pid} <- cast_uuid(poll_id),
         {:ok, details} <- Messages.get_poll_details(scope, pid) do
      ok(conn, details)
    else
      {:error, :invalid_id} -> error(conn, :bad_request, "invalid_poll_id")
      {:error, :forbidden} -> error(conn, :forbidden, "results_closed")
      {:error, :unauthorized} -> error(conn, :forbidden, "forbidden")
      {:error, :not_found} -> error(conn, :not_found, "poll_not_found")
    end
  end
end
