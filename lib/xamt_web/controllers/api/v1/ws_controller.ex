defmodule XamtWeb.Api.V1.WsController do
  @moduledoc """
  Upgrades HTTP requests to a raw, framework-agnostic WebSocket connection.
  """
  use XamtWeb, :controller

  def upgrade(conn, _params) do
    conn
    |> WebSockAdapter.upgrade(XamtWeb.Ws.Handler, %{}, timeout: 60_000)
    |> halt()
  end
end
