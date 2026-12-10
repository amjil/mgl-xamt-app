defmodule XamtWeb.UploadController do
  @moduledoc """
  Authenticated (or publicly referenced) file serving for `/uploads/:filename`.

  Bytes come from `Xamt.Storage` (local disk or S3). Membership / avatar checks
  run before any payload leaves the app.
  """

  use XamtWeb, :controller

  alias Xamt.Storage
  alias Xamt.Uploads

  def show(conn, %{"filename" => filename}) do
    user = current_user(conn)
    path = "/uploads/#{filename}"

    with true <- Uploads.safe_filename?(filename),
         true <- Uploads.visible_to_user?(path, user),
         {:ok, body} <- Storage.fetch(filename) do
      conn
      |> put_resp_header("x-content-type-options", "nosniff")
      |> put_resp_header("cache-control", "private, max-age=86400")
      |> put_resp_content_type(content_type(filename), nil)
      |> send_resp(200, body)
    else
      _ ->
        conn
        |> put_resp_header("x-content-type-options", "nosniff")
        |> put_status(:not_found)
        |> text("Not Found")
    end
  end

  defp current_user(conn) do
    case conn.assigns[:current_scope] do
      %{user: %{} = user} ->
        user

      _ ->
        user_from_bearer(conn) || user_from_signed_query(conn)
    end
  end

  defp user_from_bearer(conn) do
    with ["Bearer " <> raw_token] <- get_req_header(conn, "authorization"),
         {user, _hash} <- Xamt.Accounts.get_user_by_api_token(String.trim(raw_token)) do
      user
    else
      _ -> nil
    end
  end

  # Verifies ?uid=<user_id>&exp=<unix>&sig=<hex_hmac_sha256> for browser <img>/<audio> tags.
  defp user_from_signed_query(%Plug.Conn{
         params: %{"filename" => filename, "uid" => uid, "exp" => exp, "sig" => sig}
       }) do
    with {exp_unix, ""} <- Integer.parse(to_string(exp)),
         true <- exp_unix >= System.system_time(:second),
         true <- valid_media_signature?(filename, uid, to_string(exp), sig),
         {:ok, uuid} <- Ecto.UUID.cast(uid) do
      Xamt.Repo.get(Xamt.Accounts.User, uuid)
    else
      _ -> nil
    end
  end

  defp user_from_signed_query(_), do: nil

  defp valid_media_signature?(filename, uid, exp, sig) when is_binary(sig) do
    secret = XamtWeb.Endpoint.config(:secret_key_base)

    expected =
      :crypto.mac(:hmac, :sha256, secret, "upload:#{filename}:#{uid}:#{exp}")
      |> Base.encode16(case: :lower)

    byte_size(expected) == byte_size(sig) and Plug.Crypto.secure_compare(expected, sig)
  end

  defp valid_media_signature?(_, _, _, _), do: false

  defp content_type(filename) do
    case filename |> Path.extname() |> String.downcase() do
      ".jpg" -> "image/jpeg"
      ".jpeg" -> "image/jpeg"
      ".png" -> "image/png"
      ".gif" -> "image/gif"
      ".webp" -> "image/webp"
      ".webm" -> "audio/webm"
      ".mp4" -> "audio/mp4"
      ".mp3" -> "audio/mpeg"
      ".ogg" -> "audio/ogg"
      ".wav" -> "audio/wav"
      _ -> "application/octet-stream"
    end
  end
end
