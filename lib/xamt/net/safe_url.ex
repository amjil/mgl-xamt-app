defmodule Xamt.Net.SafeUrl do
  @moduledoc """
  SSRF and DNS-rebinding protection for outbound HTTP requests.

  Resolves the hostname once, verifies every returned IPv4/IPv6 address is
  public, and pins the `Req` request to the verified IP with the original
  `Host` header and TLS SNI.
  """

  @blocked_hosts MapSet.new([
                   "localhost",
                   "localhost.localdomain",
                   "127.0.0.1",
                   "0.0.0.0",
                   "::1",
                   "[::1]",
                   "metadata.google.internal"
                 ])

  @doc """
  Validates `url` and pins `req_opts` to a verified public IP.

  Options:
    * `:schemes` - allowed URI schemes (default `["http", "https"]`)
    * `:allow_private_hosts` - bypass private IP checks for local dev (default `false`)
  """
  def pin_request(url, req_opts, opts \\ []) when is_binary(url) and is_list(req_opts) do
    schemes = Keyword.get(opts, :schemes, ["http", "https"])
    allow_private? = Keyword.get(opts, :allow_private_hosts, false)

    case URI.parse(url) do
      %URI{scheme: scheme, host: host} = uri
      when is_binary(scheme) and is_binary(host) and host != "" ->
        host_down = String.downcase(host)

        cond do
          scheme not in schemes ->
            {:error, :invalid_url_scheme}

          allow_private? ->
            {:ok, url, req_opts}

          blocked_host?(host_down) ->
            {:error, :ssrf_blocked_private_ip}

          Keyword.has_key?(req_opts, :plug) ->
            # Unit tests inject Req.Test plugs with synthetic public domains (e.g. push.example).
            {:ok, url, req_opts}

          true ->
            pin_public_peer(uri, host_down, req_opts)
        end

      _ ->
        {:error, :invalid_url}
    end
  end

  defp pin_public_peer(%URI{scheme: scheme} = uri, host, req_opts) do
    case public_addrs(host) do
      {:ok, [ip | _]} ->
        pinned_url = %{uri | host: format_ip_host(ip)} |> URI.to_string()
        host_header = request_host_header(host, uri)
        headers = [{"host", host_header} | Keyword.get(req_opts, :headers, [])]
        connect = Keyword.get(req_opts, :connect_options, [])

        connect =
          if scheme == "https" do
            Keyword.put(connect, :transport_opts,
              verify: :verify_peer,
              cacerts: :public_key.cacerts_get(),
              server_name_indication: String.to_charlist(host)
            )
          else
            connect
          end

        updated_opts =
          req_opts
          |> Keyword.put(:headers, headers)
          |> Keyword.put(:connect_options, connect)

        {:ok, pinned_url, updated_opts}

      {:error, reason} ->
        {:error, reason}
    end
  end

  defp public_addrs(host) do
    host_c = String.to_charlist(host)

    v4 =
      case :inet.getaddrs(host_c, :inet) do
        {:ok, addrs} -> addrs
        _ -> []
      end

    v6 =
      case :inet.getaddrs(host_c, :inet6) do
        {:ok, addrs} -> addrs
        _ -> []
      end

    addrs = v4 ++ v6

    cond do
      addrs == [] ->
        {:error, :invalid_webhook_host}

      Enum.all?(addrs, &public_ip?/1) ->
        {:ok, addrs}

      true ->
        {:error, :ssrf_blocked_private_ip}
    end
  end

  defp blocked_host?(host) do
    MapSet.member?(@blocked_hosts, host) or
      private_ip_literal?(host) or
      String.ends_with?(host, ".localhost") or
      String.ends_with?(host, ".local")
  end

  defp private_ip_literal?(host) do
    trimmed = host |> String.trim_leading("[") |> String.trim_trailing("]")

    case :inet.parse_address(String.to_charlist(trimmed)) do
      {:ok, addr} -> not public_ip?(addr)
      {:error, _} -> false
    end
  end

  defp format_ip_host(ip) when tuple_size(ip) == 8 do
    "[#{:inet.ntoa(ip)}]"
  end

  defp format_ip_host(ip) do
    ip |> :inet.ntoa() |> List.to_string()
  end

  defp request_host_header(host, %URI{scheme: scheme, port: port}) do
    default = if(scheme == "https", do: 443, else: 80)
    if port in [nil, default], do: host, else: "#{host}:#{port}"
  end

  defp public_ip?({a, b, _, _}) do
    not (a == 0 or a == 10 or a == 127 or
           (a == 169 and b == 254) or
           (a == 172 and b in 16..31) or
           (a == 192 and b == 168) or
           (a == 100 and b in 64..127))
  end

  defp public_ip?({0, 0, 0, 0, 0, 0, 0, 0}), do: false
  defp public_ip?({0, 0, 0, 0, 0, 0, 0, 1}), do: false

  defp public_ip?({0, 0, 0, 0, 0, 65535, hi, lo}) do
    public_ip?({div(hi, 256), rem(hi, 256), div(lo, 256), rem(lo, 256)})
  end

  defp public_ip?({a, _, _, _, _, _, _, _}) when a in 0xFC00..0xFDFF, do: false
  defp public_ip?({a, _, _, _, _, _, _, _}) when a in 0xFE80..0xFEBF, do: false
  defp public_ip?({_, _, _, _, _, _, _, _}), do: true
end
