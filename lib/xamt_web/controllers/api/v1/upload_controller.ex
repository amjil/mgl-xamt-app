defmodule XamtWeb.Api.V1.UploadController do
  @moduledoc """
  Multipart upload endpoint for avatars, gallery images, and voice messages.

  POST /api/v1/uploads
    - file: multipart file field
    - kind: "avatar" | "gallery" | "audio"
    - server_id: required when kind is "gallery" or "audio"
  """

  use XamtWeb, :controller

  require Logger

  import XamtWeb.Api.V1.ApiHelpers

  alias Xamt.{Servers, Storage, Uploads}

  @image_exts ~w(.jpg .jpeg .png .gif .webp)
  @audio_exts ~w(.webm .mp4 .mp3 .ogg .wav)
  @audio_alias_exts %{".m4a" => ".mp4", ".aac" => ".mp4", ".3gp" => ".mp4"}
  @thumb_max_edge 180
  @max_avatar_bytes 2_000_000
  @max_media_bytes 10_485_760
  @min_audio_bytes 256

  def create(conn, %{"file" => %Plug.Upload{} = upload, "kind" => "avatar"}) do
    with {:ok, ext} <- validate_image_ext(upload),
         :ok <- validate_size(upload.path, 1, @max_avatar_bytes),
         filename = "#{Ecto.UUID.generate()}#{ext}",
         :ok <- Storage.put(filename, upload.path) do
      ok(conn, %{url: "/uploads/#{filename}"}, :created)
    else
      {:error, code} -> error(conn, :unprocessable_entity, to_string(code))
    end
  end

  def create(conn, %{
        "file" => %Plug.Upload{} = upload,
        "kind" => "gallery",
        "server_id" => server_id
      }) do
    user = conn.assigns.current_scope.user

    with {:ok, sid} <- cast_uuid(server_id),
         true <- Servers.can?(sid, user.id, :send_messages),
         {:ok, ext} <- validate_image_ext(upload),
         :ok <- validate_size(upload.path, 1, @max_media_bytes),
         uuid = Ecto.UUID.generate(),
         original_name = "#{uuid}#{ext}",
         :ok <- Storage.put(original_name, upload.path) do
      thumb_name = maybe_write_thumbnail(upload.path, uuid, ext) || original_name
      names = Enum.uniq([original_name, thumb_name])

      if grant_all?(names, sid, user.id) do
        ok(
          conn,
          %{
            original: "/uploads/#{original_name}",
            thumb: "/uploads/#{thumb_name}"
          },
          :created
        )
      else
        Enum.each(names, &cleanup_file/1)
        error(conn, :internal_server_error, "grant_failed")
      end
    else
      {:error, :invalid_id} -> error(conn, :bad_request, "invalid_server_id")
      false -> error(conn, :forbidden, "forbidden")
      {:error, code} -> error(conn, :unprocessable_entity, to_string(code))
    end
  end

  def create(conn, %{
        "file" => %Plug.Upload{} = upload,
        "kind" => "audio",
        "server_id" => server_id
      }) do
    user = conn.assigns.current_scope.user

    with {:ok, sid} <- cast_uuid(server_id),
         true <- Servers.can?(sid, user.id, :send_messages),
         {:ok, ext} <- validate_audio_ext(upload),
         :ok <- validate_size(upload.path, @min_audio_bytes, @max_media_bytes),
         filename = "#{Ecto.UUID.generate()}#{ext}",
         :ok <- Storage.put(filename, upload.path) do
      case Uploads.grant_server_file(filename, sid, user.id) do
        {:ok, _} ->
          ok(conn, %{url: "/uploads/#{filename}"}, :created)

        _ ->
          cleanup_file(filename)
          error(conn, :internal_server_error, "grant_failed")
      end
    else
      {:error, :invalid_id} -> error(conn, :bad_request, "invalid_server_id")
      false -> error(conn, :forbidden, "forbidden")
      {:error, code} -> error(conn, :unprocessable_entity, to_string(code))
    end
  end

  def create(conn, _params) do
    error(conn, :bad_request, "missing_file_or_invalid_kind")
  end

  defp maybe_write_thumbnail(path, uuid, ext) do
    thumb_name = "thumb_#{uuid}#{ext}"
    thumb_tmp = Path.join(System.tmp_dir!(), "xamt-#{thumb_name}")

    with {:ok, thumb} <- Image.thumbnail(path, @thumb_max_edge),
         {:ok, _} <- Image.write(thumb, thumb_tmp),
         :ok <- Storage.put(thumb_name, thumb_tmp) do
      File.rm(thumb_tmp)
      thumb_name
    else
      err ->
        File.rm(thumb_tmp)
        Logger.warning("thumbnail generation failed for #{uuid}: #{inspect(err)}")
        nil
    end
  rescue
    err ->
      Logger.warning("thumbnail generation crashed for #{uuid}: #{Exception.message(err)}")
      nil
  end

  defp grant_all?(names, server_id, user_id) do
    Enum.all?(names, fn name ->
      match?({:ok, _}, Uploads.grant_server_file(name, server_id, user_id))
    end)
  end

  defp cleanup_file(name) do
    Storage.delete(name)
    Uploads.revoke_server_file(name)
  end

  defp validate_size(path, min_bytes, max_bytes) do
    case File.stat(path) do
      {:ok, %{size: size}} when size >= min_bytes and size <= max_bytes -> :ok
      {:ok, %{size: size}} when size < min_bytes -> {:error, :file_too_small}
      {:ok, _} -> {:error, :file_too_large}
      _ -> {:error, :invalid_file}
    end
  end

  defp validate_image_ext(%Plug.Upload{filename: name}) do
    ext = name |> Path.extname() |> String.downcase()
    if ext in @image_exts, do: {:ok, ext}, else: {:error, :unsupported_file_type}
  end

  defp validate_audio_ext(%Plug.Upload{filename: name, content_type: mime}) do
    ext = name |> Path.extname() |> String.downcase()
    mime = mime || ""

    cond do
      Map.has_key?(@audio_alias_exts, ext) -> {:ok, Map.fetch!(@audio_alias_exts, ext)}
      ext in @audio_exts -> {:ok, ext}
      String.contains?(mime, "wav") -> {:ok, ".wav"}
      String.contains?(mime, "webm") -> {:ok, ".webm"}
      String.contains?(mime, "ogg") -> {:ok, ".ogg"}
      String.contains?(mime, "mpeg") or String.contains?(mime, "mp3") -> {:ok, ".mp3"}
      String.contains?(mime, "mp4") or String.contains?(mime, "aac") -> {:ok, ".mp4"}
      true -> {:error, :unsupported_file_type}
    end
  end
end
