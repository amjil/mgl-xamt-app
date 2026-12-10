defmodule XamtWeb.Api.V1.AuthControllerTest do
  use XamtWeb.ConnCase, async: false

  import Xamt.AccountsFixtures

  alias Xamt.Accounts
  alias Xamt.MglId
  alias Xamt.MglIdHelpers

  setup do
    MglIdHelpers.clear_cache!()
    MglIdHelpers.put_discovery!()
    :ok
  end

  describe "POST /api/v1/auth/mgl/url" do
    test "rejects redirect URIs outside the allow-list", %{conn: conn} do
      conn =
        post(conn, ~p"/api/v1/auth/mgl/url", %{
          "redirect_uri" => "https://evil.example/steal"
        })

      assert %{
               "ok" => false,
               "error" => "invalid_redirect_uri"
             } = json_response(conn, 422)
    end

    test "accepts an allow-listed SPA redirect URI and bridges via Phoenix callback", %{
      conn: conn
    } do
      redirect_uri = "http://100.64.0.8:5173/auth/callback"

      conn =
        post(conn, ~p"/api/v1/auth/mgl/url", %{
          "redirect_uri" => redirect_uri
        })

      assert %{
               "ok" => true,
               "data" => %{
                 "url" => url,
                 "state" => state
               }
             } = json_response(conn, 200)

      assert is_binary(url)
      assert is_binary(state)
      # Browser SPA logins must use the Phoenix-registered OIDC redirect_uri
      assert String.contains?(url, URI.encode_www_form(MglId.redirect_uri()))
      refute String.contains?(url, URI.encode_www_form(redirect_uri))
    end
  end

  describe "authenticated /api/v1/me" do
    test "requires bearer token", %{conn: conn} do
      conn = get(conn, ~p"/api/v1/me")
      assert %{"ok" => false, "error" => "unauthorized"} = json_response(conn, 401)
    end

    test "returns the current user", %{conn: conn} do
      user = user_fixture()
      token = Accounts.generate_user_api_token(user)

      conn =
        conn
        |> put_req_header("authorization", "Bearer #{token}")
        |> get(~p"/api/v1/me")

      assert %{
               "ok" => true,
               "data" => %{
                 "user" => %{"id" => id, "username" => username}
               }
             } = json_response(conn, 200)

      assert id == user.id
      assert username == user.username
    end
  end

  describe "DELETE /api/v1/auth/session" do
    test "revokes only the current API token", %{conn: conn} do
      user = user_fixture()
      token = Accounts.generate_user_api_token(user)
      other = Accounts.generate_user_api_token(user)

      conn =
        conn
        |> put_req_header("authorization", "Bearer #{token}")
        |> delete(~p"/api/v1/auth/session")

      assert %{"ok" => true, "data" => %{"revoked" => true}} = json_response(conn, 200)
      refute Accounts.get_user_by_api_token(token)
      assert Accounts.get_user_by_api_token(other)
    end
  end
end
