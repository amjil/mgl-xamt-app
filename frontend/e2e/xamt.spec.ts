import { test, expect, type Page } from "@playwright/test"

const TEST_USER = {
  id: "11111111-1111-4111-8111-111111111111",
  username: "amjil",
  display_name: "ᠠᠮᠵᠢᠯ",
  avatar: null,
  status_emoji: null,
  status_text: null,
  global_role: "admin",
  is_bot: false,
}

const TEST_SERVER = {
  id: "22222222-2222-4222-8222-222222222222",
  name: "ᠨᠣᠮᠢᠣ ᠬᠣᠷᠢᠶ᠎ᠠ",
  slug: "nomio-hall",
  description: "Review hall",
  icon: null,
  visibility: "private",
  owner_id: TEST_USER.id,
  viewer_permissions: 127,
}

const TEST_CHANNEL = {
  id: "33333333-3333-4333-8333-333333333333",
  server_id: TEST_SERVER.id,
  name: "article-review",
  slug: "article-review",
  type: "text",
  position: 0,
  has_unread: false,
}

const REVIEW_MESSAGE = {
  id: "44444444-4444-4444-8444-444444444444",
  channel_id: TEST_CHANNEL.id,
  user_id: "55555555-5555-4555-8555-555555555555",
  author: {
    id: "55555555-5555-4555-8555-555555555555",
    username: "bot_nomio",
    display_name: "Nomio [BOT]",
    avatar: null,
    status_emoji: null,
    status_text: null,
    global_role: "user",
    is_bot: true,
  },
  content_type: "rich_text",
  content_html: "<p><strong>Pending article #1042</strong></p>",
  plain_text: "Pending article #1042",
  content: {
    type: "rich_text",
    metadata: { article_id: "1042" },
    actions: [
      {
        action_key: "approve_article",
        label: "Approve",
        style: "primary",
        payload: { article_id: "1042" },
      },
    ],
  },
  link_preview: null,
  reply_to_id: null,
  reply_to: null,
  mentioned_user_ids: [],
  is_pinned: false,
  deleted_at: null,
  inserted_at: "2026-12-10T01:00:00Z",
  updated_at: "2026-12-10T01:00:00Z",
  is_bookmarked_by_me: false,
  reactions: {},
  poll: null,
}

async function installMockBackend(page: Page) {
  let activeWs: { send: (data: string) => void } | null = null
  let retryCalled = false

  await page.routeWebSocket("**/api/v1/ws", (ws) => {
    activeWs = ws
    ws.onMessage((raw) => {
      const frame = JSON.parse(String(raw))
      if (frame.op === "auth" && frame.token === "xamt_cli_e2e_token") {
        ws.send(JSON.stringify({ op: "auth_ok", user_id: TEST_USER.id }))
      } else if (frame.op === "subscribe") {
        ws.send(JSON.stringify({ op: "subscribed", topic: frame.topic }))
        if (String(frame.topic).startsWith("channel:")) {
          ws.send(
            JSON.stringify({
              op: "event",
              topic: frame.topic,
              type: "presence.state",
              data: { online: [TEST_USER], typing: [] },
            })
          )
        }
      } else if (frame.op === "ping") {
        ws.send(JSON.stringify({ op: "pong" }))
      }
    })
  })

  await page.route("**/api/v1/**", async (route) => {
    const req = route.request()
    const url = new URL(req.url())
    const path = url.pathname.replace(/^\/api\/v1/, "")
    const method = req.method()

    const json = (data: unknown, status = 200) =>
      route.fulfill({
        status,
        contentType: "application/json",
        body: JSON.stringify({ ok: true, data }),
      })

    if (method === "POST" && path === "/auth/mgl/callback") {
      return json({ token: "xamt_cli_e2e_token", user: TEST_USER })
    }
    if (method === "GET" && path === "/me") {
      return json({ user: TEST_USER, bio: null, mgl_identity: null })
    }
    if (method === "GET" && path === "/servers") {
      return json([TEST_SERVER])
    }
    if (method === "GET" && path === "/servers/discover") {
      return json([])
    }
    if (method === "GET" && path === `/servers/${TEST_SERVER.id}/channels`) {
      return json([TEST_CHANNEL])
    }
    if (method === "GET" && path === `/channels/${TEST_CHANNEL.id}/messages`) {
      return json({ messages: [REVIEW_MESSAGE], has_more: false, has_newer: false })
    }
    if (method === "POST" && path === `/channels/${TEST_CHANNEL.id}/messages`) {
      const body = req.postDataJSON()
      const created = {
        ...REVIEW_MESSAGE,
        id: "66666666-6666-4666-8666-666666666666",
        user_id: TEST_USER.id,
        author: TEST_USER,
        content_html: body.content_html,
        plain_text: "hello",
        content: { type: "rich_text" },
      }
      // Simulate real-time broadcast over the raw WebSocket
      activeWs?.send(
        JSON.stringify({
          op: "event",
          topic: `channel:${TEST_CHANNEL.id}`,
          type: "message.created",
          data: created,
        })
      )
      return json(created, 201)
    }
    if (
      method === "POST" &&
      path === `/messages/${REVIEW_MESSAGE.id}/bot-actions/approve_article`
    ) {
      return json({
        ...REVIEW_MESSAGE,
        content: {
          ...REVIEW_MESSAGE.content,
          action_resolution: {
            action_key: "approve_article",
            label: "Approve",
            actor_username: TEST_USER.username,
            resolved_at: "2026-12-10T01:05:00Z",
          },
        },
      })
    }
    if (method === "GET" && path === `/servers/${TEST_SERVER.id}/bots`) {
      return json([
        {
          id: "77777777-7777-4777-8777-777777777777",
          server_id: TEST_SERVER.id,
          status: "enabled",
          granted_scopes: ["channel.messages.send", "channel.messages.read"],
          allowed_channel_ids: [TEST_CHANNEL.id],
          subscribed_events: ["interaction.responded"],
          token_prefix: "xamt_bot_123456",
          bot: {
            id: "88888888-8888-4888-8888-888888888888",
            name: "Nomio Reviewer",
            description: "Review bot",
            avatar_url: null,
            webhook_url: "https://bot.amjil.net/webhooks/xamt",
            signing_secret: "whsec_test_secret",
          },
        },
      ])
    }
    if (
      method === "GET" &&
      path === `/servers/${TEST_SERVER.id}/bots/77777777-7777-4777-8777-777777777777/deliveries`
    ) {
      return json([
        {
          id: "99999999-9999-4999-8999-999999999999",
          event_type: "interaction.responded",
          status: retryCalled ? "pending" : "failed",
          retry_count: 1,
          execution_result: { http_status: 502 },
          delivered_at: null,
          inserted_at: "2026-12-10T01:05:01Z",
        },
      ])
    }
    if (
      method === "POST" &&
      path === `/servers/${TEST_SERVER.id}/bots/deliveries/99999999-9999-4999-8999-999999999999/retry`
    ) {
      retryCalled = true
      return json({ id: "99999999-9999-4999-8999-999999999999", status: "pending" })
    }

    return route.fulfill({ status: 404, body: JSON.stringify({ ok: false, error: "not_found" }) })
  })
}

test("Mgl ID callback login, vertical-lr home hall, and IME toggle", async ({ page }) => {
  await installMockBackend(page)

  // Simulate returning from Mgl ID OIDC redirect
  await page.goto("/auth/callback?code=valid-code&state=valid-state")
  await expect(page).toHaveURL("/")
  await expect(page.locator("#my-server-nomio-hall")).toBeVisible()

  // Verify Traditional Mongolian vertical-lr layout and vertical search input
  const canvasMode = await page
    .locator("#home-canvas")
    .evaluate((el) => getComputedStyle(el).writingMode)
  expect(canvasMode).toBe("vertical-lr")

  const searchMode = await page
    .locator("#public-server-search")
    .evaluate((el) => getComputedStyle(el).writingMode)
  expect(searchMode).toBe("vertical-lr")

  // Toggle built-in IME -> system IME and confirm persistence
  await page.click("#home-toggle-ime")
  await expect(page.locator("#home-toggle-ime")).toContainText("IME: System")
  const storedIme = await page.evaluate(() => localStorage.getItem("xamt_ime_mode"))
  expect(storedIme).toBe("system")
})

test("ChatView real-time WebSocket, Nomio review button, and BotManager retry", async ({ page }) => {
  await installMockBackend(page)
  await page.addInitScript(() => {
    localStorage.setItem("xamt_api_token", "xamt_cli_e2e_token")
  })

  await page.goto("/servers/nomio-hall/article-review")
  await expect(page.getByText("Pending article #1042")).toBeVisible()

  // Trigger Nomio bot interactive approval button
  await page.getByRole("button", { name: "Approve" }).click()
  await expect(page.getByText("Approve · @amjil")).toBeVisible()

  // Open Bot Manager (toolbar control stays visible on desktop + mobile layouts)
  await page.locator("#open-bot-manager-toolbar").click()
  await expect(page.locator("#bot-manager-modal")).toBeVisible()
  await expect(page.locator("#bot-delivery-99999999-9999-4999-8999-999999999999")).toContainText(
    "HTTP 502"
  )
  await page.click("#retry-delivery-99999999-9999-4999-8999-999999999999")
  await expect(page.locator("#bot-delivery-99999999-9999-4999-8999-999999999999")).toContainText(
    "pending"
  )
})
