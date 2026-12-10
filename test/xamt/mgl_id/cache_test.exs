defmodule Xamt.MglId.CacheTest do
  use ExUnit.Case, async: false

  alias Xamt.MglId.Cache

  setup do
    Cache.clear()
    :ok
  end

  test "take atomically returns and deletes a live value" do
    key = {:oidc_txn, "state-#{System.unique_integer([:positive])}"}
    :ok = Cache.put(key, %{"purpose" => "login"}, 5_000)

    assert {:ok, %{"purpose" => "login"}} = Cache.take(key)
    assert :miss = Cache.take(key)
    assert :miss = Cache.get(key)
  end

  test "take returns :expired for stale entries" do
    key = {:oidc_txn, "expired-#{System.unique_integer([:positive])}"}
    :ok = Cache.put(key, %{"purpose" => "login"}, 1)
    Process.sleep(5)

    assert :expired = Cache.take(key)
    assert :miss = Cache.get(key)
  end
end
