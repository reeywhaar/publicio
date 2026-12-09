# API

Two shapes over the same accounts, pictures and posts:

- **`/api/v1`**, for scripts and agents: JSON:API 1.1, taken with an API token or the browser's
  session, and described route by route at
  [`/api/v1/openapi.json`](../internal/api/openapi.json), which is served to anybody.
- **`/api`**, the interface's own: plain JSON, with its session only, and everything else the
  interface does besides: signing in, users, tokens, the relay.

Times are Unix seconds, `0` for none.

## /api/v1, for scripts and agents

A request carries an API token, `Authorization: Bearer pio_…`, or the browser's session. A token
acts as the user who made it: the posts it writes are theirs. Each route says in
`x-publicio-scope` which token takes it: a `read` token every `GET`, a `write` token everything.

What JSON:API asks, and what this adds:

- `application/vnd.api+json` both ways: another body is `415`, an Accept naming it only with
  parameters other than `ext` and `profile` is `406`. A picture or a video is the exception: it
  is sent as itself, and answered with a document.
- A document is `{jsonapi, data, meta, links}`; a refusal is `{jsonapi, errors: [{status, code,
  title, detail}]}`, `code` being the contract and `detail` a sentence for a person.
- Resources are `platforms`, `accounts`, `media` and `posts`. A post's account is its relationship
  `account`; its pictures, in order with their descriptions, its attribute `media`. Who wrote a post
  and who connected an account are attributes, `{id, username}`.
- A post's `tags` tie it to others: the same tag on a post to Instagram and on its twin elsewhere.
  They are publicio's and go to no platform. A tag is kept lowercase, its spaces single, once per
  post, in the order written; it has no comma, is at most 50 characters, and a post has at most 20.
- A picture's `people` are the accounts tagged on it, `[{username, x, y}]`, x and y from 0 to 1
  across and down the picture as it was uploaded: publicio moves each into the crop it publishes.
  A post's `collaborators` are up to three usernames invited to share it, its `location` a
  Facebook Page's id (a Page's address with the id in it is taken, and kept as the id), and
  `aiGenerated` labels it as made with AI. Usernames are kept without their `@`, in lowercase.
- Query parameters are `filter[status]` (one or more, separated by commas), `filter[account]`,
  `filter[tag]` (one, in any case), `page[size]` (1 to 200, 50 by default) and `page[offset]`.
  `links.next` is the page after, where there is one; `meta.total` is how many match, `meta.totals`
  how many of the posts the other filters match are in each status, whatever `filter[status]` says.
- `POST /api/v1/posts` takes `relationships.account` and any attributes, and writes a draft unless
  `attributes.status` is `queued`. `PATCH /api/v1/posts/{id}` changes the attributes it names and
  nothing else. One that names `tags` and nothing else changes any post, published or not.
- A queued post its platform would refuse is `422 not_publishable`, with an error for each reason.

```sh
curl -H "Authorization: Bearer $TOKEN" -H 'Content-Type: image/jpeg' \
  --data-binary @photo.jpg https://publicio.example.com/api/v1/media

curl -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/vnd.api+json' \
  https://publicio.example.com/api/v1/posts -d '{"data": {
    "type": "posts",
    "attributes": {"caption": "Morning light #harbour", "status": "queued", "publishAt": 1796795153,
                   "media": [{"id": "…", "alt": "The harbour at dawn"}]},
    "relationships": {"account": {"data": {"type": "accounts", "id": "1"}}}}}'
```

| route | scope | |
| --- | --- | --- |
| `GET /api/v1/platforms` | read | what each platform takes: kinds, and the limits of each |
| `GET /api/v1/accounts` | read | the accounts; only one whose `state` is `connected` is published to |
| `GET /api/v1/accounts/{id}` | read | one, with `meta.posts`, how many it has in each status |
| `POST /api/v1/media` | write | a picture, as itself: `image/jpeg`, `image/png`, `image/webp` or `image/gif`, up to 40 MB; or a video, `video/mp4` or `video/quicktime`, up to 300 MB |
| `GET /api/v1/media/{id}` | read | one picture or video |
| `GET /api/v1/posts` | read | posts, queued and publishing soonest first, the rest latest first |
| `POST /api/v1/posts` | write | a post |
| `GET /api/v1/posts/{id}` | read | one post; `attributes.problems` say what keeps it from being published |
| `PATCH /api/v1/posts/{id}` | write | a draft, a queued post or a failed one; `409` once it is going or out, but for `tags` alone |
| `DELETE /api/v1/posts/{id}` | write | deleted from here; one published stays on its platform |
| `POST /api/v1/posts/{id}/check` | write | Instagram makes the post as it is kept and leaves it unpublished: `meta: {ok, steps}` |

## Refusals

The codes, for `/api/v1`'s errors and the interface's refusals alike:

| status | code | |
| --- | --- | --- |
| 400 | `invalid` | a body, an id or a value that is not what is asked for |
| 401 | `unauthenticated` | sign in, or send a token that works |
| 403 | `forbidden` | a read token, writing; or a write from another site |
| 404 | `not_found` | no such thing, or no such endpoint |
| 406 | `not_acceptable` | `/api/v1`: an Accept naming JSON:API's type with parameters it does not allow |
| 409 | `conflict` | a post being published or out, a username or token name taken, the last user who can sign in, a resource of the wrong type |
| 409 | `changed` | a post written over a change made since it was read; written again with no `version`, it goes over the change |
| 413 | `body_too_large` | a body over 1 MB, a picture over 40 MB or a video over 300 MB |
| 415 | `unsupported_media_type` | a body in the wrong media type, a picture that is not an image, or a video that is not MP4 or MOV |
| 422 | `not_publishable` | a queued post its platform would refuse |
| 429 | `rate_limited` | too many sign-ins, links or tokens refused; wait a minute |
| 502 | `relay_failed` | the relay refused; the message is its own words |

The interface's refusal is `{ok: false, code, message}`, and `problems`, each reason, for
`not_publishable`.

## The interface's

### Accounts, pictures and posts

The same as `/api/v1`'s, as plain JSON, with the session.

`GET /api/platforms` — `{platforms: [{id, name, configured, kinds, limits}]}`.
`GET /api/accounts` — `{accounts: [{id, platform, username, name, picture, state, problem,
tokenExpires, connected, connectedBy}]}`. `GET /api/accounts/{id}` — `{account}`, with `posts`.
`DELETE /api/accounts/{id}` deletes it and
every post of it. `POST /api/accounts/{id}/check` tries everything publishing to it takes but
publishing, up to half a minute: `{ok, steps: [{name, ok, said}]}`, each step taken up to the
first that failed — the token reaches the account, it may publish, and Instagram fetched a test
picture from here and made a post of it, which is left unpublished and forgotten in a day.

`GET /oauth/instagram/start` sends the browser to Meta's sign-in, which sends it back to
`/oauth/instagram/callback`, which ends at `/accounts?connected=<usernames, by commas>` or
`/accounts?error=<sentence>`.

`POST /api/media` — the picture or video as itself: `201 {media: {id, kind, url, width, height,
durationMs, bytes, created}}`, `kind` being `image` or `video`. `GET /api/media/{id}` — `{media}`.
`GET /media/{id}.jpg`, `.mp4` or `.mov` — the file, to anybody: Instagram fetches it from there. `GET /pictures/{key}` — an
account's picture, to anybody, at the address its `picture` gives.

A post's id is eight characters of Crockford's base32, `8qw4tz9k`, and is read in a path however
it was typed: in capitals, with hyphens or spaces, with O, I and L for 0, 1 and 1.

A post is `{id, account: {id, platform, username, picture, state}, kind, caption, status,
publishAt, retryAt, attempts, author, created, updated, published, permalink, error, media: [{id,
kind, url, width, height, durationMs, bytes, created, alt, people}], tags, collaborators, location, aiGenerated,
version, problems}`; `version` goes up with every change to the post, wherever it was made. See
[publishing.md](publishing.md).

`GET /api/posts?status=&account=&tag=&limit=&offset=` — `{posts, total, totals}`, `totals` being
of the posts the account and the tag match. `POST /api/posts` — `201 {post}`, from `{account, kind,
caption, status, publishAt, media: [{id, alt, people}], tags, collaborators, location, aiGenerated}`,
the whole post. `PUT` takes the `version` the post was opened at, and answers `409 changed` when it
was changed since: the interface says so, and offers to write over it, which is the same with no
`version`. `POST /api/posts/check` — the same, saved or not, made by Instagram and left
unpublished: `{ok, steps: [{name, ok, said}]}`, up to a minute. `GET /api/posts/{id}` —
`{post}`. `PUT /api/posts/{id}` — the whole post again: `{post}`. `PUT /api/posts/{id}/tags` —
`{tags}`, the post's tags and nothing else, whatever its status: `{post}`. `DELETE /api/posts/{id}`
— `204`.

### Signing in

`GET /api/auth/instance` — `{recovery}`, to anybody: whether a forgotten password can be mailed,
which is whether there is a relay.
`POST /api/auth/login` `{username, password}` — `204`, and the session cookie.
`POST /api/auth/logout` — `204`.
`GET /api/auth/me` — `{ok, version, user, publicUrl, mail, instagram}`: `user` is `{id, username,
email, created, notify}`, `email` `""` until one is proved; `mail` is whether there is a
relay, `instagram` whether accounts can be connected.
`PUT /api/auth/password` `{current, password}` — `204`; every other session of the user ends.
`PUT /api/auth/notify` `{published, failed, tokens}` — `{user}`: what is mailed to their email.
`POST /api/auth/forgot` `{email}` — `204` whatever happens, and a link mailed if a user proved
that address.

`POST /api/auth/email` `{email}` — `204`, and a code mailed to it; `400` with no relay, `502` with
the relay's words when it refuses. `POST /api/auth/email/confirm` `{code}` — `{user}`, the address
now theirs; a wrong code is `400`, and the fifth throws the attempt away. `DELETE /api/auth/email`
— `204`.

A link is `/password#<token>`. Its page asks first, then spends it:
`POST /api/auth/link/check` `{token}` — `{kind, username, expires}`: `kind` is `invitation`, whose
`username` is `""`, or `reset`.
`POST /api/auth/link` `{token, username, password}` — `204`, and the session cookie.
`username` is read only from an invitation; one taken is `409`, and leaves the link
unspent.

`GET /api/auth/sessions` — `{sessions: [{id, current, ip, device, userAgent, created, lastSeen,
expires}]}`. `DELETE /api/auth/sessions/{id}`; `DELETE /api/auth/sessions`, every other one.

### Users

`GET /api/users` — `{users: [user]}`, by username.
`POST /api/users/invitations` — `201 {link, expires}`: a link that makes a user, to pass on.
`POST /api/users/{id}/reset` — `201 {user, link, expires}`: a link for another user to set a new
password from, to pass on; nothing changes until it is used. `DELETE /api/users/{id}` — `204`;
`409` for the last user.

### Tokens and agent access

`GET /api/auth/tokens` — the signed-in user's: `{tokens: [{id, name, scope, created, lastUsed,
expires, idle, ends, expired, temporary}]}`. `ends` is when it stops working at the latest,
unused from now; `0` for never.
`POST /api/auth/tokens` `{name, scope, expiresIn, idleFor}` — the lifetimes each `1d`, `1w`,
`30d`, `90d`, `180d`, `1y` or `never`. `201 {token, secret}`: `secret` is the whole token, in this
answer and nowhere else.
`DELETE /api/auth/tokens/{id}` — `204`; it stops working at once.
`POST /api/auth/tokens/{id}/extend` — `{token}`: an agent's token works thirty minutes more, from
when it would have stopped, and never more than a day from now. Another token is `400`.

`POST /api/auth/agent-access` `{scope}` — `201 {url, token, linkEnds}`: a link to paste into an
agent, and the temporary token it shows, which works for thirty minutes and is then deleted.
`GET /agent-access/{code}` — what the link opens, for five minutes, with no sign-in: a brief on
publicio and `/api/v1`, with the token, in markdown served as `text/plain`, `no-store`.

### The relay

`GET /api/settings/relay` — `{configured, host, port, security, username, passwordSet,
fromAddress, fromName}`; the password never comes back. `PUT` the same with `password`, which,
empty, keeps the stored one. `DELETE` forgets it. `POST /api/settings/relay/check` tries the
form's settings as far as signing in; `POST /api/settings/relay/test` `{to}` sends a message
through the saved relay. Either refused is `502 relay_failed` with the relay's words.

### The proxy

`GET /api/settings/proxy` — `{configured, url, tokenSet}`; the token never comes back. `PUT`
`{url, token}` saves it, and every request to Meta goes through it from then on; an empty token
keeps the saved one. `DELETE` removes it. `POST /api/settings/proxy/check` `{url, token}` sends
one request to the Graph API through it, saved or not: `204`, or `502 proxy_failed` with proxio's
words.
