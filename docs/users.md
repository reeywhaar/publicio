# Users

Who signs in, how they got in, and what mail publicio sends them.

## A user signs in with a username, and an email is theirs to add

A user is a username and a password, and is known everywhere by the username: a post says who
wrote it by it. Nothing else is asked to let somebody in: an instance may have no relay, and an
address taken on somebody's word is one nobody proved they read.

An email is added by its user, under Settings, You, once there is a relay: a code is mailed to
it, eight characters good for fifteen minutes and five tries, and the address is theirs once the
code comes back, not before. One address is one user's, whoever proved it last. It is where a link
goes when they forget their password, and where they are told what they choose: a post published
or not, an account to connect again. A user without one is told nothing, and gets back in from a
link somebody passes them.

## The first user is made from an invitation the log shows

A container nobody can sign in to logs an invitation at every start, good once for a day, and the
one before stops working. It asks for a username and a password. It is the one place a
link is logged, since the only way into a new instance is somebody with its log; nothing of a
password goes through the environment, where it would stay in a compose file long after it was
changed.

`publicio user invite` makes another from a shell on the server.

## Each user has their own accounts and posts

Each user connects their own Instagram accounts and sees only those, and only the posts to them.
Two users can connect the same Instagram account; each gets their own connection. API tokens and
agent access act as their user and see the same. Deleting a user deletes their accounts and posts
in publicio; what is already on Instagram stays there.

There are no roles: any user can invite and remove users and set up the mail relay.

## Somebody new chooses their username from an invitation, passed on by hand

Invite somebody under Users, and a link is shown, good once for a day, to send them however you
talk: they have no address here yet to mail it to. It opens a page to choose their username
and password, and signs them in.

A new password for somebody locked out is a link made the same way, under Users, and passed on.
It changes nothing until it is used: their password works and they stay signed in, so an answer
to "I am locked out" does not lock out somebody who was fine. It is never mailed from there: an
inbox gets a link only when its owner asks for one, and somebody who could both mail a link and
read it would hold a way into every account.

A link's token is the fragment of `/password#…`, which no request carries, so it is in no access
log; the page posts it in a body. It is kept as a digest.

## Forgetting a password mails a link to the address proved, and says nothing of who signs in

Where there is a relay, the sign-in page offers a forgotten password: it takes an address, and
mails a link to it if a user proved it. The answer is the same whatever happens, nobody with that
address, the relay refusing, so the form cannot be asked who signs in here and by what address.
Where there is no relay it is not offered.

Locked out with nobody to ask, a shell on the server makes a link:

```sh
docker exec publicio publicio user reset <username>
```

## Signing in is limited three ways, and every refusal is a line in the log

Thirty tries in a burst from anybody, five from one address, and five for one username or one
mailbox, each refilling over seconds. A wrong password, a link that does not work and a token refused each
leave a line with the caller's address, for fail2ban to read. The address is from
`X-Forwarded-For` only when the request came from a proxy in `PUBLICIO_TRUSTED_PROXIES`.

## API tokens act as the user who made them

A token is made under Settings, reads or reads and writes, ends after a lifetime and after a time
unused, and is shown once: publicio keeps a digest. It reaches `/api/v1` and nothing else: never
users, tokens, the relay or sessions. Its posts are written as its user, and the log names its
requests by the token's name.

An agent access link is a token made for thirty minutes, and a page that shows it, with a brief on
using publicio, for five. It is made from Agent access in the bar at the top of every page, which
lists the agents let in, how long each has left, and gives one thirty minutes more or revokes it:
an agent is let in from wherever somebody is working, not from a page of settings. A token is
given at most a day from now, however often; the brief tells the agent to keep using it until a
request is refused. See [api.md](api.md).
