defmodule XamtWeb.Plugs.ApiAuth do
  @moduledoc """
  Authenticates client API requests via `Authorization: Bearer xamt_cli_...`.
  Assigns `:current_scope`, `:api_token`, and `:api_token_hash`.
  """

  import Plug.Conn
  import Phoenix.Controller, only: [json: 2]

  alias Xamt.Accounts
  alias Xamt.Accounts.Scope

  def init(opts), do: opts

  def call(conn, _opts) do
    with {:ok, raw_token} <- extract_bearer_token(conn),
         {user, token_hash} <- Accounts.get_user_by_api_token(raw_token) do
      conn
      |> assign(:current_scope, Scope.for_user(user))
      |> assign(:api_token, raw_token)
      |> assign(:api_token_hash, token_hash)
    else
      _ ->
        conn
        |> put_status(:unauthorized)
        |> json(%{ok: false, error: "unauthorized"})
        |> halt()
    end
  end

  defp extract_bearer_token(conn) do
    case get_req_header(conn, "authorization") do
      ["Bearer " <> token] -> {:ok, String.trim(token)}
      _ -> :error
    end
  end
end
