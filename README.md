# publicio

Self-hosted publishing to Instagram: write a post, give it a time, and it goes out then. One
static binary, one SQLite file, one port. X and Facebook are to follow.

- **Posts to Instagram**: one picture, or a carousel of up to twenty, with a caption and a
  description for each picture. Stories, one picture or video, and reels, one video with a
  caption. Videos are MP4 or MOV, published as uploaded.
- **A queue**: a post is a draft, published now, or queued for a time in your own zone, and the
  queue says what goes when. What Instagram would refuse is refused on queuing, with each reason.
- **Tags** tie posts together, as one to Instagram and its twin elsewhere: typed separated by
  commas, and one pressed lists every post that has it.
- **Accounts connected through Meta's sign-in**, with Instagram or Facebook: each user connects
  their own, one or several at once, and sees only their own posts. Tokens are checked weekly,
  and you get an email if an account needs reconnecting.
- **Users**, each with a username and a password of their own: the first from an invitation the
  log shows, the rest invited with a link. Each adds an email once there is a relay, proved with a
  code, for a forgotten password's link and the mail they choose.
- **Mail** through a relay you already have, to the address each user proved: a link to get back
  in, a post published or not, an account to connect again.
- **An API for scripts and agents**: tokens that read, or read and write, for `/api/v1`, the
  accounts, pictures and posts in JSON:API, described by an OpenAPI document. **Agent access** is a
  link to paste into an agent: a page with a brief on publicio and a token, shown for five minutes
  and working for thirty.
- Pictures taken in whatever a phone or a screenshot made, turned upright, scaled for Instagram
  and stripped of where they were taken.

## Install

### 1. Make an Instagram app

In Meta's developer dashboard, an app owned by a business portfolio, with **Instagram → API setup
with Unified login** and a login configuration whose redirect address is
`https://publicio.example.com/oauth/instagram/callback`. Each account to connect is a professional
one, business or creator. Step by step in [docs/instagram.md](docs/instagram.md).

### 2. Compose it

Behind [caddy-docker-proxy](https://github.com/lucaslorentz/caddy-docker-proxy), on an address
Instagram can reach: it fetches every picture from it.

```yaml
# compose.yml
services:
  publicio:
    image: ghcr.io/reeywhaar/publicio:v1
    container_name: publicio
    restart: unless-stopped
    env_file: .env
    environment:
      PUBLICIO_PUBLIC_URL: https://publicio.example.com
    volumes:
      - publicio-data:/data
    networks:
      - caddy
    labels:
      caddy: publicio.example.com
      caddy.reverse_proxy: "{{upstreams 80}}"

volumes:
  publicio-data:

networks:
  caddy:
    external: true
```

```sh
# .env
PUBLICIO_INSTAGRAM_APP_ID=…            # App ID, under App settings → Basic
PUBLICIO_INSTAGRAM_APP_SECRET=…        # App secret, beside it
PUBLICIO_INSTAGRAM_CONFIG_ID=…         # the login configuration's ID, under API setup with Unified login
```

### 3. Start it

```sh
docker compose up -d
docker compose logs publicio
```

The log has a link. Open it and choose the first user's username and password; then set up a
mail relay under **Settings** and add your email there, invite whoever else signs in, and connect
an account under **Accounts**.

## Environment

| variable | | |
| --- | --- | --- |
| `PUBLICIO_PUBLIC_URL` | *required* | The address you open in a browser, and Instagram fetches pictures from. https, and reachable from the internet, for anything to publish |
| `PUBLICIO_INSTAGRAM_APP_ID` | — | The Meta app's ID. Unset, nothing can be connected |
| `PUBLICIO_INSTAGRAM_APP_SECRET` | — | Its secret |
| `PUBLICIO_INSTAGRAM_CONFIG_ID` | — | Its Unified login configuration's ID. All three or none |
| `PUBLICIO_DATA_DIR` | `/data` | Where `publicio.db` and `media/` live. Fixed in the image; a variable for local runs |
| `PUBLICIO_LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error` |
| `PUBLICIO_TRUSTED_PROXIES` | `private` | Whose `X-Forwarded-For` names the caller a refused sign-in is logged with: addresses, ranges, `private` or `none` |

**The environment is checked at startup**, and a container with something missing or malformed
refuses to start, saying which variable and why.

**The data directory is never created.** Mounting it is the statement of where the data lives,
and a forgotten `-v` is a startup error rather than a database that vanishes with the container.

**The port is `:80` inside the container**, and is remapped with `-p`.

**Every start with nobody able to sign in logs a new invitation**, and the one before stops
working. Locked out with no email to mail a link to, and nobody signed in to make one, a shell on
the server makes one, good once for a day:

```sh
docker exec publicio publicio user reset <username>   # a new password for that user
docker exec publicio publicio user invite             # somebody new
docker exec publicio publicio user list
```

## The data directory

```
/data/
  publicio.db    users, sessions, the relay, tokens, accounts and their Instagram tokens, posts
  media/         the pictures, as JPEGs, by id
```

## Running from a checkout

```sh
./scripts/run_dev.sh
```

runs it in Docker, built from the checkout, against a stand-in for Instagram, on
<http://localhost:8080>, and prints the link that makes the first user. Connect Instagram signs in
at once as an invented account, and a post published goes nowhere but the stand-in's memory,
having fetched its pictures as Instagram does. What it keeps is in `private/demo/data` from one run
to the next; `--fresh` starts without it. See [dev/README.md](dev/README.md).

Go 1.27 and Node 26, for the tests and the interface with reloading:

```sh
go test ./...                                   # the server, against the same stand-in
npm --prefix web ci && npm --prefix web test    # the interface
npm --prefix web run dev                        # the interface, reloading, against a server on :80
```

A push to `main` that passes the tests publishes `ghcr.io/reeywhaar/publicio:latest` and `:v1`.

```
main.go             the command line: serve, healthcheck, user
internal/
  api/              the HTTP surface: the interface's, /api/v1 in JSON:API, sign-in, tokens, agent access
  store/            the database, and the only SQL
  instagram/        Unified Login, tokens and publishing; standin/ is Instagram for tests and dev
  publish/          the queue, retries, and trying tokens
  media/            pictures: read, turned, scaled, kept and served
  notify/ mail/     the letters, and the relay they go through
  config/ app/      the environment, and what is fixed
web/                the interface: React, Tailwind, TanStack Query
dev/                the stand-in for Instagram, for the dev run
docs/               decisions
```

## More

- [docs/instagram.md](docs/instagram.md): the Meta app, and how publicio uses Instagram.
- [docs/publishing.md](docs/publishing.md): the queue, retries, and an attempt cut short.
- [docs/users.md](docs/users.md): users, links, mail and tokens.
- [docs/api.md](docs/api.md): the HTTP API.
- [docs/conventions.md](docs/conventions.md): how the code is written.
