# Dev

publicio in Docker, built from this checkout, against a stand-in for Instagram. What it keeps,
its users, sign-ins, accounts, pictures and posts, is in `private/demo/data` from one run to the
next, so a browser signed in stays signed in.

```sh
./scripts/run_dev.sh
```

from the top of the checkout. It builds and starts both, waits for publicio to answer, and prints
the link that makes the first user while nobody can sign in; then it follows publicio's log.
Open <http://localhost:8080>. Ctrl-C stops it. `./scripts/run_dev.sh --fresh` starts without what
earlier runs kept.

Where it is opened is `DEV_URL` in `.env.dev`, which is yours and is not committed: copy
[`.env.dev.example`](../.env.dev.example). It is served on its port, 80 or 443 when it names none;
with a proxy in front answering at the address, `DEV_PORT` is the port the proxy passes to.
`DEV_INSTAGRAM_PORT` is where a browser reaches the stand-in, 8091 unless it says another. Each is
read from the environment first, so `DEV_URL=http://localhost:9090 ./scripts/run_dev.sh` serves
there whatever the file says.

Without the script: `mkdir -p private/demo/data`, then
`docker compose -f docker-compose.dev.yml up --build`, and `down` to stop; delete
`private/demo/data` to forget what runs kept. Locked out:
`docker compose -f docker-compose.dev.yml exec publicio publicio user reset`.

## How it is put together

- `instagram`, the stand-in in [instagram/](instagram/), the same one the tests publish to,
  `internal/instagram/standin`: Meta's sign-in, which lets invented accounts, @standin.studio
  unless it is told others, separated by commas, be connected at once; tokens that never run out,
  as a configuration gives unless it says otherwise; and
  publishing, which fetches every picture as Instagram does, refuses a container whose picture it
  could not fetch, and keeps what was published in memory, so a restart forgets it. A browser
  reaches it on `DEV_INSTAGRAM_PORT` to connect an account, and publicio on the compose network,
  as `PUBLICIO_INSTAGRAM_STAND_IN` and `PUBLICIO_INSTAGRAM_STAND_IN_SIGN_IN` say. It fetches
  pictures from `http://publicio` on that network rather than the address the browser uses.
- `publicio`, the image as it ships, with `private/demo/data` mounted as its `/data`.

No mail relay is set up, so nothing is mailed, and a link is shown to copy instead.
