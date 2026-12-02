# Decisions

Decisions taken on cozy-stack, oldest first. Append only: a decision that changes gets a new entry that replaces the old one and cites it. Entry format: the `twake-decisions` skill of [linagora/twake-guidelines](https://github.com/linagora/twake-guidelines/blob/main/skills/twake-decisions/SKILL.md).

Categories: UX, UI, Product, Architecture, Infra, Tech.

## 2026-11-24, [Tech] Shared roots are found through the referenced-by view

- Decision: the access resolver finds the shared roots above a document by reading the `referenced-by` view for `io.cozy.sharings` and keeping the directories at the ancestor paths, not with a Mango `$in` on `dir-by-path`.
- Decided by: agent ([#5382](https://github.com/linagora/cozy-stack/issues/5382)), to be confirmed by the cozy-stack maintainer who reviews the PR.
- Why: CouchDB cannot use `$in` as an index range, so the Mango query read every directory on each move and access check ([#5380](https://github.com/linagora/cozy-stack/issues/5380)).
- Scope: `model/sharing` (`AccessResolver`), used by file moves, shared drives, opening files, drive activity and recents.

## 2026-11-25, [Tech] Search keys join the domain and the doc id with a colon

- Decision: `Key` is `<domain>:<doc id>`, as in ADR 008, although a domain with a port and a doc id with a colon could give the same key.
- Decided by: Anton Shepilov (author), [review comment](https://github.com/linagora/cozy-stack/pull/5259#discussion_r4682719679)
- Why: a domain only has a colon with a port, which happens in dev only; a collision needs two instances of one stack that differ only by a port, plus a doc id with a colon chosen by a sharing peer.
- Scope: `model/search`, the `files_v1` and `share_scopes_v1` indices.

## 2026-11-25, [Architecture] Search scopes list the member addresses until #5395

- Decision: `active_member_principals` holds the lowercased hosts of the members who accepted a drive; the search uses them as is until it also checks that the caller holds the sharing (#5395).
- Decided by: Anton Shepilov (author), [review comment](https://github.com/linagora/cozy-stack/pull/5260#discussion_r4681654061)
- Why: the check reads the caller's sharings, so it belongs in the search query, which is a later change of the stack.
- Scope: `model/search`, the `share_scopes_v1` index.

## 2026-11-25, [Product] Search leaves out the trash

- Decision: the search does not return trashed files and folders, as ADR 008 says.
- Decided by: Anton Shepilov (author), [review comment](https://github.com/linagora/cozy-stack/pull/5261#discussion_r4695299650)
- Why: Drive shows search results without a trashed state, and the trash has its own view; showing trashed hits needs that display first.
- Scope: `model/search`, `POST /files/search`.

## 2026-11-25, [Product] Search drops the hits of an owner missing from the stack cluster

- Decision: `VisiblePaths` drops a drive hit whose owner is not in the global CouchDB, instead of returning it with an empty path as a drive owned outside of the stack cluster.
- Decided by: Anton Shepilov (author), [review comment](https://github.com/linagora/cozy-stack/pull/5266#discussion_r4631076331)
- Why: the indices only hold docs written by the instances of this stack cluster, so a missing owner is a deleted instance whose purge failed; its former members must not keep finding its file names.
- Scope: `model/search`, `POST /files/search`; drives of other stack clusters wait for the federated search.

## 2026-12-01, [Architecture] A move into a shared drive carries the members of that drive

- Decision: a `moved` file event into another shared drive the instance owns carries `drive_members` and `drive_members_at`, the members of the drive entered as `sharing.drive.state` names them. Read once per drive for a folder move. No cap on their number for now.
- Decided by: Crash-- (CTO)
- Why: a consumer that gives the file to the members of the drive (Docs and its side service) learns them at once. Asking `drive.sharing.describe` after the move left a member of both drives without the document for a moment, and sent her a second sharing e-mail, when the drive entered held no other document.
- Scope: `model/driveevents` (file events), `model/sharing` (the member list). An event without these fields leaves the consumer to its asynchronous read.

## 2026-12-02, [Architecture] A file event says who made the write

- Decision: `by` names the owner, a member, a link or another token, from the token of the request, on a file and on the folder it goes with (move, trash, new drive). Nothing is assumed: a write that names nobody is nobody's. The event of a creation brings back the proof of the command that asked for it.
- Decided by: agent (orchestrator), to be confirmed by Crash-- (CTO)
- Why: a consumer that acts for a person needs to be told who, and which write it asked for.
- Scope: `model/vfs` (in memory, never stored), `model/driveevents`, `web/files`, `web/sharings`.

## 2026-11-29, [Architecture] A batch of pointer commands runs its instances in parallel, in order within each

- Decision: `Handle` groups the items of a `drive.pointer.batch` by instance (the domain `GetInstance` resolves, aliases included) and applies up to `workers` groups at once, each one item after the other in the order of the batch. `workers` is set on the `stack.drive.pointers` queue and defaults to 1. It is raised only with `jobs.workers.drive-events.concurrency` set to the same number. A batch never reaches an instance by two paths.
- Decided by: agent ([Crash--/cozy-stack#12](https://github.com/Crash--/cozy-stack/pull/12)), to be confirmed by the cozy-stack maintainer who reviews the PR.
- Why: the queue has one active consumer and waited on CouchDB one item at a time (99 items in about 7 s); two items of one instance can touch one file under two externalIds, or the same pointer with the same asOf, or race on a name in a folder, and only their order tells which one wins. A default of 1 keeps the current behaviour until a deployment sets both numbers, since `drive-events` falls behind otherwise.
- Scope: `model/pointer` (`Handle`, `byInstance`), the `workers` field of a RabbitMQ queue in the config, the `drive-events` worker.
