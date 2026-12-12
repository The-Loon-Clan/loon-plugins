# chat plugin

The site shoutbox: a Discord/IRC chat bridge with live SSE updates and
webhook send-back. Members read the channel on `/chat` and post into it; the
message appears in Discord as theirs, via a webhook username/avatar override.

The chat **hub** stays host-owned. It is a Redis pub/sub fan-out shared by
three processes — the web tier's SSE subscribers, and the worker's Discord and
IRC bots, which each hold their own instance and publish into the same
channel. A plugin cannot own something two sibling plugins also need, so this
plugin owns the `/chat` **surface** and the host owns the pipe.

## Surface
- `GET  /chat` — the page. A loon `SlotSitePage` view (slug `chat`); the
  markup is this plugin's (`templates/chat.html`, embedded) and the host
  supplies the chrome. The host mounts site pages at `/p/<slug>` and, via its
  alias map, keeps `/chat` at `/chat` — it has been that URL for its whole
  life, and moving it to tidy plugin code would be a cost paid by members.
- `GET  /api/chat/recent` — the backlog the page loads before the stream.
- `GET  /api/chat/stream` — Server-Sent Events: one frame per message, plus an
  `online` event every 15s.
- `GET  /api/chat/online` — current viewer count and names.

Every message these return carries `author_html` when its author is a member
of the site, and every list of online names has `users_html` beside it, index
for index. Both are the site's one username widget
(`pluginapi.RenderUserTagWith`), drawn here on the server because the page
builds its lines in JavaScript and a script cannot call a template function.
The page inserts that markup as it is and colours no name itself; a Discord or
IRC name with no account here has no chip and stays plain text. See
[Member names](#member-names).
- `POST /api/chat/send` — post to the Discord webhook. Rate-limited to one
  message per user per 2 seconds, capped at 2000 chars, with
  `allowed_mentions: {parse: []}` so nobody can `@everyone` through it.

The view's `MinRole` is the zero value with `Public` false, so the host
requires a signed-in account before rendering.

`Metadata.Processes`: `["web"]`.

## Data
Owns no tables and runs no migrations. History lives in the host's hub
(a capped Redis list).

## Dependencies
- **Core services**: `Router`, `Auth.Authenticate`, `RegisterView`.
- **Store**: none. `SetDeps(Deps{...})` from the composition root before
  `core.Boot`; `Provision` rejects a partial wiring.
- **Config keys / Metadata.Requires**: (none) — the Discord webhook and
  invite URLs are read through `Deps` from wherever the host keeps them.
- **Outbound**: `loon/httpclient.NewWhitelisted`, pinned to `discord.com` and
  `discordapp.com`. The webhook URL is admin-configured, so it is treated as
  untrusted input and cannot be aimed at an internal or metadata address.

### The message envelope deliberately does not cross the seam

The obvious design was to promote the host's `ChatMessage` into a shared
contract package: `Subscribe` hands back a typed channel, and a channel's
element type cannot be adapted the way a struct can. That would have meant a
contract change rippling through the Discord and IRC bots, which publish into
the same hub.

It turned out to be unnecessary. The plugin only ever forwarded a message —
history went straight to the JSON encoder, and a live message straight into an
SSE frame. So `Recent` returns `any` and `Subscribe` yields
**already-encoded** `[]byte`. The host encodes; the plugin moves bytes. No
shared type, no churn in two sibling plugins, and no extra work: the SSE
handler used to marshal each message itself.

It now reads three fields of each message (`author`, `source`, `role`) to draw
the author's name, decoding them as `pluginapi.ChatMessage`, which has since
become the bridge bots' shared envelope. That changes nothing on the host
side: the seam is still `any` and encoded frames.

### Member names

A line's author is drawn as a member only when the envelope vouches for one:
`role` is set (the Discord or IRC bridge matched a linked account and wrote its
username into `author`) or `source` is `"site"` (typed on `/chat` and relayed
back through one of the site's own webhooks; the Discord bridge gives no other
webhook that source, because a webhook picks its own display name). The name
must also still resolve to an account through `core.Users`: a renamed member's
old lines would otherwise link to nobody, and lines stored before the bridge
made that distinction carry `"site"` for any webhook in the guild. The chip
uses the account's current spelling and role, so an old line matches the
member as they are drawn everywhere else.

Drawn chips are remembered for five seconds: every open page has its own SSE
subscription and decorates the same message, and forty readers should not mean
forty lookups. A frame that does not decode as a message is dropped, and only
the chip drawn here ever travels as `author_html`, so nothing else that
reaches the hub can arrive under the one key the page inserts as markup.

`Subscribe` returns a cancel that **must** be called — the SSE handler defers
it. Without it the host keeps fanning out to a channel nobody reads and the
presence list keeps counting a viewer who has left. It is safe to call twice.

## Hooks & Callbacks
- Host hooks SET: (none).
- Extensions PUBLISHED / CONSUMED: (none).

## Lifecycle
- **Provision**: validates `Deps`, registers the page view and the four API
  routes. No-op outside the `web` process.
- **Start / Stop**: no-ops. The plugin used to own a background goroutine (the
  Redis subscriber); that went back to the host with the hub.

## Files
- `plugin.go` — registration, metadata, the view and route table.
- `deps.go` — `Viewer`, `Deps`, and the note on why the envelope stays out.
- `views.go` — the embedded page and its view model.
- `templates/chat.html` — the whole page body: three-column layout, CSS, and
  the SSE client.
- `handlers.go` — recent / stream / online / send, and the rate limiter.
- `names.go` — the member chips: which authors are members, `author_html`,
  `users_html`, and the five-second memory.

## Testing
The page fragment renders from a **struct** view model rather than a map, and
that is not a style preference. `IsAnon` — which chooses between the composer
and a "log in to chat" prompt — had been read by this markup since it was
written and supplied by nothing, because a map answers a missing key with the
empty value and no error. It was unreachable rather than broken, since the
host gates the page on a signed-in account, but it would have come back the
moment the page was made public. A struct makes that a render error.

The host side is expected to test its own encoding pump; the reference wiring
covers frame encoding, idempotent cancel, and — the one that matters — that
opening and closing many subscriptions does not leak goroutines, with the fake
pushing more than the pump's buffer so the pump is genuinely parked on a send
when cancel arrives.
