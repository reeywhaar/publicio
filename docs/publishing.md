# Publishing

How a post goes from written to published, and what happens when it does not.

## A post is a draft, queued, publishing, published or failed

| status | | can be changed |
| --- | --- | --- |
| `draft` | kept, and nothing more | yes |
| `queued` | published at `publishAt`, or at once without one | yes |
| `publishing` | being sent now | no |
| `published` | out, with its address on the platform | no |
| `failed` | not published, and `error` says why | yes |

Saving a post writes it whole: its account, kind, caption, pictures with their descriptions and
the people tagged on them, collaborators, location, the AI label, tags and when. A post open in the
editor is read again every ten seconds; one changed elsewhere since it was opened, by an agent or
in another tab, says so in the editor's header, and saving over the change is refused until it is
reloaded or written over on purpose. Queuing a
failed post, changed or not, tries it again. A published post is not changed from here, since
Instagram does not let a post's pictures be changed; deleting it here forgets it and leaves it on
Instagram. Its tags are the exception: they are publicio's and go to no platform, so any post's
can be changed, and a post that is out is tied to one written after it.

## The queue is looked at every fifteen seconds, and at once for a post due now

One loop publishes what is due, oldest due first, one post at a time. It looks every fifteen
seconds, which is the most a post goes out late, and at once when a post is saved to go now. One
at a time because an account's posts go out in the order they were queued, and there are never
so many due at the same moment that it matters.

A post is claimed before it is sent: its status becomes `publishing` in the same transaction that
picks it, so nothing else takes it, an edit included.

## Times are the browser's

`publishAt` is a moment, Unix seconds. The interface takes and shows it in the browser's zone, so
a post scheduled for 18:00 goes at 18:00 where whoever scheduled it is. A time already past is
published at once.

## An attempt that may come right is tried again twice, a minute and five minutes later

Instagram busy, throttling, its servers failing, or not answering at all: these may come right by
themselves, so the post goes back in the queue, held back a minute, then five. After the third
attempt it fails. Anything else fails it at once: a caption Instagram refuses will be refused
again. `retryAt` says when the next attempt is, and `error` what the last one met.

## An attempt cut short is finished from its container, not published twice

Instagram publishes in two steps: a container is made from the pictures, and then published. The
container's id is kept before it is published. A process that stops while a post is publishing
leaves it `publishing`; on the next start it is queued again, and the next attempt asks Instagram
about the container first. One that says it was published is marked published, with the account's
latest post as its address, rather than published a second time; one that is ready is published;
one that expired or failed is made again.

## A token Instagram no longer takes fails the post, and marks the account

An account whose token is refused is marked as needing connecting again, and every post to it
fails until it is, with a sentence saying so rather than Instagram's. See
[instagram.md](instagram.md).

## Its author is mailed how a post went

A post published or failed is mailed to whoever wrote it, at the email they proved, as they
choose under Settings, with the post's address or what went wrong. Somebody with no email is told
nothing, and sees it in the queue. Mail goes in the background: what it is about has
happened whether or not the relay takes it, and a slow relay does not hold the queue up.
