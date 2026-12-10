defmodule XamtWeb.Api.V1.ApiHelpers do
  @moduledoc """
  Shared JSON envelope, UUID parsing, and changeset error helpers for `/api/v1/*`.
  """

  import Plug.Conn
  import Phoenix.Controller, only: [json: 2]

  def ok(conn, data, status \\ :ok) do
    conn
    |> put_status(status)
    |> json(%{ok: true, data: data})
  end

  def error(conn, status, code, details \\ nil) do
    body =
      if is_nil(details) do
        %{ok: false, error: code}
      else
        %{ok: false, error: code, details: details}
      end

    conn
    |> put_status(status)
    |> json(body)
  end

  def cast_uuid(id) when is_binary(id) do
    case Ecto.UUID.cast(id) do
      {:ok, uuid} -> {:ok, uuid}
      :error -> {:error, :invalid_id}
    end
  end

  def cast_uuid(_), do: {:error, :invalid_id}

  def parse_int(nil, default, _min, _max), do: default

  def parse_int(val, default, min, max) when is_binary(val) do
    case Integer.parse(val) do
      {n, ""} when n >= min and n <= max -> n
      _ -> default
    end
  end

  def parse_int(val, _default, min, max) when is_integer(val) and val >= min and val <= max,
    do: val

  def parse_int(_, default, _min, _max), do: default

  def translate_errors(%Ecto.Changeset{} = changeset) do
    Ecto.Changeset.traverse_errors(changeset, fn {msg, opts} ->
      Enum.reduce(opts, msg, fn {key, value}, acc ->
        String.replace(acc, "%{#{key}}", to_string(value))
      end)
    end)
  end
end
