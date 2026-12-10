defmodule Xamt.Accounts.UserToken do
  use Ecto.Schema
  import Ecto.Query
  alias Xamt.Accounts.UserToken

  @rand_size 32

  @session_validity_in_days 14
  @api_token_validity_in_days 30
  @api_token_prefix "xamt_cli_"

  @primary_key {:id, :binary_id, autogenerate: true}
  @foreign_key_type :binary_id
  schema "users_tokens" do
    field :token, :binary
    field :context, :string
    field :sent_to, :string
    field :authenticated_at, :utc_datetime
    belongs_to :user, Xamt.Accounts.User

    timestamps(type: :utc_datetime, updated_at: false)
  end

  @doc """
  Generates a token that will be stored in a signed place,
  such as session or cookie. As they are signed, those
  tokens do not need to be hashed.

  The reason why we store session tokens in the database, even
  though Phoenix already provides a session cookie, is because
  Phoenix's default session cookies are not persisted, they are
  simply signed and potentially encrypted. This means they are
  valid indefinitely, unless you change the signing/encryption
  salt.

  Therefore, storing them allows individual user
  sessions to be expired. The token system can also be extended
  to store additional data, such as the device used for logging in.
  You could then use this information to display all valid sessions
  and devices in the UI and allow users to explicitly expire any
  session they deem invalid.
  """
  def build_session_token(user) do
    token = :crypto.strong_rand_bytes(@rand_size)
    dt = user.authenticated_at || DateTime.utc_now(:second)
    {token, %UserToken{token: token, context: "session", user_id: user.id, authenticated_at: dt}}
  end

  @doc """
  Checks if the token is valid and returns its underlying lookup query.

  The query returns the user found by the token, if any, along with the token's creation time.

  The token is valid if it matches the value in the database and it has
  not expired (after @session_validity_in_days).
  """
  def verify_session_token_query(token) do
    query =
      from token in by_token_and_context_query(token, "session"),
        join: user in assoc(token, :user),
        where: token.inserted_at > ago(@session_validity_in_days, "day"),
        select: {%{user | authenticated_at: token.authenticated_at}, token.inserted_at}

    {:ok, query}
  end

  @doc """
  Builds a client API token (`xamt_cli_...`). Only the SHA-256 hash is stored.
  """
  def build_api_token(user) do
    raw_token =
      @api_token_prefix <> Base.url_encode64(:crypto.strong_rand_bytes(32), padding: false)

    token_hash = hash_api_token(raw_token)
    dt = user.authenticated_at || DateTime.utc_now(:second)

    {raw_token,
     %UserToken{
       token: token_hash,
       context: "api_client",
       user_id: user.id,
       authenticated_at: dt
     }}
  end

  def verify_api_token_query(raw_token) when is_binary(raw_token) do
    if String.starts_with?(raw_token, @api_token_prefix) do
      token_hash = hash_api_token(raw_token)

      query =
        from token in by_token_and_context_query(token_hash, "api_client"),
          join: user in assoc(token, :user),
          where: token.inserted_at > ago(@api_token_validity_in_days, "day"),
          select: {%{user | authenticated_at: token.authenticated_at}, token.token}

      {:ok, query}
    else
      :error
    end
  end

  def verify_api_token_query(_), do: :error

  def hash_api_token(raw_token) when is_binary(raw_token) do
    :crypto.hash(:sha256, raw_token)
  end

  def api_session_topic(token_hash) when is_binary(token_hash) do
    "api_sessions:" <> Base.encode16(token_hash, case: :lower)
  end

  defp by_token_and_context_query(token, context) do
    from UserToken, where: [token: ^token, context: ^context]
  end
end
