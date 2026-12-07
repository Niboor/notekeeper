# Notekeeper — Requirements

Status: draft v0.2 — requirements only. Technology choices appear only where a constraint forces them (Postgres, Kubernetes, Matrix E2EE, native-client auth).

Priorities: **Must** / **Should** / **Could**. Every requirement also has a **State**: `unimplemented`, `implemented` or `fully tested` (implemented and covered by automated tests, at the level defined in NFR-Q1 and NFR-Q2, that demonstrate the requirement). Exceptions: WEB-N7 is a note and has no state; for the Android constraints (AND-*) the state tracks whether the current design honours the constraint. All requirements start as `unimplemented`; the state is updated in the same commit that changes the implementation or its tests. Requirement IDs are stable identifiers; gaps in numbering are intentional (removed requirements are not renumbered). Decisions taken after review are logged in §13. Security requirements, phrased as what must *not* be possible, are in [security-requirements.md](security-requirements.md); they are normative and use the same priorities and States.

## 1. Purpose and vision

Today, notes-to-self (todo lists, reminders, concert tickets, links, ...) are sent to a private Matrix room using Element. It is the lowest-friction capture method: it is installed on every device and needs no extra thought.

Notekeeper keeps that **capture flow** and adds a place to **organise** what was captured:

1. The user sends a message to a chat bot, exactly as they do today.
2. The bot forwards it to the user's Notekeeper account, where it lands as a note in an **Inbox** ("uncategorized").
3. In the web app the user sorts notes into **categories** (columns) on **pages** by dragging, and dismisses notes once done. Dismissed notes can be restored.

Guiding principles:

- **Capture stays effortless.** The chat side must never require more effort than it does today. All organisation happens later, in the app.
- **Chat apps are interchangeable inputs.** Matrix is first, but the system must not be shaped around it.
- **The API is the product.** The web app, bots and a future Android client are all clients of one API.

## 2. Scope

### 2.1 In scope (v1)

- A backend service (the **Core**) that owns all data and business rules.
- A **web app** for organising notes.
- A generic **bot integration contract** and one implementation: a **Matrix bot**.
- User accounts, authentication, and linking of chat identities to accounts.
- Deployability on Kubernetes with PostgreSQL as the only stateful dependency, documented with example manifests.
- **Global search** over all of a user's notes.
- **Read-only share links** that anyone can open without an account, always with an expiry (§4.7).
- **Reminders** on notes, delivered to the user's chat through the bots and shown in the app (Should; see §4.6).
- **Administration**: a single admin who creates accounts and registers bots.

### 2.2 Out of scope for v1 (but must not be precluded)

- Android client (see §9) and any other native client.
- Additional bots (Telegram, Signal, WhatsApp, e-mail, ...).
- Push notifications sent by Notekeeper itself: reminders arrive as chat messages, so the chat app's own notifications alert the user.
- Search inside attachment contents (PDF text, OCR).
- Sharing with other accounts, and collaboration (read-only public share links *are* in scope, §4.7).
- Checklists as a separate structured note type: checklists are Markdown task lists inside note text (CORE-N17), without per-item reminders or ordering rules.
- End-to-end encryption of notes at rest inside Notekeeper.
- Offline editing (but the API must be sync-friendly, see NFR-API).
- External identity providers (OIDC/SSO) and anything depending on outbound e-mail: authentication is local passwords only.
- Import of chat history: only messages sent after linking are captured.
- Group / multi-person chat rooms: bots work in direct messages only.
- Choosing a page/category from chat: every note lands in the Inbox.
- Undo of anything but dismissal (earlier text versions are recoverable from note history instead).
- Automatic purging of the Trash: dismissed notes are kept until the user deletes them permanently.
- A packaged Helm chart or operator: example Kubernetes manifests are enough.
- Localised UI/bot messages (English only in v1; Dutch can follow).
- Object storage for attachments (not available now; the storage layer must allow adding it later).

### 2.3 Glossary

| Term | Meaning |
|---|---|
| **User** | A Notekeeper account holder. |
| **Note** | The unit of content: text and/or attachments, plus metadata. Lives in exactly one place: the Inbox or one category. |
| **Note part** | One contribution to a note, usually one chat message (a text or a file). A note consists of one or more ordered parts. |
| **Inbox** | The per-user "uncategorized" holding area. New notes always start here. |
| **Page** | A user-defined board (e.g. "Work", "Chores"). Contains categories. |
| **Category** | A user-defined column on a page. Contains notes. |
| **Trash** | Dismissed (soft-deleted) notes. |
| **Bot** | A service that connects one chat platform to Notekeeper. |
| **Bot instance** | One deployed, credentialed bot (e.g. "my Matrix bot on homeserver X"). |
| **External identity** | A user's identity on a chat platform (e.g. `@robin:example.org`). |
| **Source reference** | The bot instance + conversation + message ID a note part originated from. |
| **Admin** | The single user who administers the deployment (creates accounts, registers bots). Also a normal user. |
| **Activation link** | Single-use, expiring link handed to a new user (or a user who lost their password) to set their own password. |
| **Reminder** | A point in time at which a note should nudge the user. |
| **Share link** | An unguessable, expiring URL that gives anyone read-only access to one note, without an account. |
| **Delivery** | A queued outbound message from Core to a user through a bot instance (e.g. a due reminder). |

## 3. System overview

```mermaid
flowchart LR
    subgraph chat[Chat platforms]
        Element[Element / Matrix homeserver]
        Other[Future: Telegram, Signal, ...]
    end
    subgraph nk[Notekeeper]
        MB[Matrix bot]
        OB[Future bots]
        Core[Core API]
        Web[Web app]
        DB[(PostgreSQL)]
    end
    Android[Future: Android app]

    Element <--> MB
    Other <--> OB
    MB <-->|bot API, bot credentials: events in, deliveries out| Core
    OB <-->|bot API, bot credentials: events in, deliveries out| Core
    Web -->|user API, user auth| Core
    Android -.->|user API, user auth| Core
    Core --> DB
    MB -.->|bot-local state| DB
```

**Components**

| Component | Responsibility |
|---|---|
| **Core** | Single source of truth. Users, auth, pages/categories/notes, trash, attachments, message grouping and edit handling, global search, reminder scheduling and the outbound delivery queue, realtime change feed. Exposes three HTTP APIs: the user API, the bot API and the public share API. |
| **Web app** | Browser UI, including the share page. A client of the user API (and, on the share page, the public share API) only; no privileged access. |
| **Bot(s)** | Translate between a chat platform and the bot-facing part of the Core API. Contain platform-specific logic only (protocol, encryption, message formats). They also send outbound messages (e.g. reminders) that Core queues for them. |
| **PostgreSQL** | All persistent state of Core (and any durable state the bots need). |

**APIs.** Core exposes three separately documented HTTP APIs: the **user API** (web app and future Android client, user authentication), the **bot API** (bots, bot credentials) and the **public share API** (read-only access to one shared note, authorised only by the link token, served only on the share hostname).

**Key design decision — where does "smart" logic live?** Grouping of messages into notes, edit propagation and deduplication live in the **Core**, not in the bots. Bots forward normalised events and platform hints (replies, threads, edits, timestamps); Core decides what they mean. This keeps behaviour consistent across chat platforms and keeps bots thin, so adding a bot is cheap. Likewise Core decides *when* a reminder fires and *to whom*; the bot only delivers it.

## 4. Core

### 4.1 Domain model (conceptual)

- A **User** owns Pages, Categories, Notes, Attachments, linked External identities and Bot links.
- A **Page** has an ordered list of **Categories**. Pages themselves are ordered.
- A **Note** belongs to the Inbox (no category) or to exactly one Category, at an explicit position. It has a state: `active` or `deleted`.
- A **Note** has one or more ordered **Note parts**. Each part is text and/or an attachment, and optionally has a **Source reference**.
- **Attachments** are binary blobs (images, PDFs, ...) with filename, media type, size.
- A note part keeps a **version history** of its text (EDT-3).
- A **Reminder** belongs to a note; when due it produces **Deliveries** (§4.6), each addressed to a channel of the user.
- A **Bot instance** is registered by the admin; a **Link** binds one external identity on a bot instance to one user (§5.3).
- All entities have stable, globally unique, client-generatable IDs (UUIDs), creation/modification timestamps and a version counter.

### 4.2 Notes — functional requirements

| ID | Pri | State | Requirement |
|---|---|---|---|
| CORE-N1 | Must | fully tested | Notes are created with text and/or attachments. A note always has at least one part. |
| CORE-N2 | Must | fully tested | New notes created via a bot are placed in the Inbox of the linked user. The Inbox is ordered by created time (CORE-N18). |
| CORE-N3 | Must | fully tested | A note can be moved to any category of any of the user's pages, at a chosen position, or back to the Inbox. |
| CORE-N4 | Must | fully tested | Note order within a category is user-controlled and persistent. The Inbox is not manually ordered: it is sorted by created time, newest first (CORE-N18); manual ordering starts when a note is moved into a category. |
| CORE-N5 | Must | fully tested | Note text can be edited in the app. Text supports lightweight formatting (Markdown subset) and auto-linked URLs. Markdown task lists are supported (CORE-N17). |
| CORE-N6 | Must | fully tested | Deleting ("dismissing") a note is a **soft delete**: state becomes `deleted`, `deleted_at` is set, and the note remembers its previous location. |
| CORE-N7 | Must | fully tested | A deleted note can be **restored** to its previous location; if that category no longer exists, it is restored to the Inbox. |
| CORE-N8 | Must | fully tested | Undo of a dismissal is a server-side restore, so it works from any device and from the Trash view, not just as a transient client-side action. |
| CORE-N9 | Must | fully tested | Deleted notes can be listed (Trash), newest-deleted first, with their previous page/category shown. |
| CORE-N10 | Must | fully tested | Permanently deleting a note (and its attachments) from the Trash on explicit user action. Required because Trash content counts toward the user's storage quota (CORE-A3). |
| CORE-N11 | Must | implemented | Trash retention is unlimited: dismissed notes are kept until the user permanently deletes them. There is no automatic purge. |
| CORE-N13 | Must | fully tested | **Global full-text search** over all of a user's notes across every page, category and the Inbox (Trash on request): note text and attachment filenames. Case- and diacritic-insensitive, prefix matching, and correct for **English** (inflections and plurals, e.g. "ticket"/"tickets"). Further languages, Dutch first, can be added later without changing the API; language is not a per-note setting the user has to maintain. Typo tolerance is a Should. Ranked by relevance, recency as tie-breaker. The index lives in PostgreSQL (NFR-D2) and is updated transactionally with the note, so a note that just arrived from chat or was just edited is immediately searchable. |
| CORE-N14 | Should | fully tested | Manually **merge** two notes and **split** a part out of a note, to correct wrong automatic grouping (see §6.3). |
| CORE-N15 | Could | unimplemented | Bulk operations (dismiss/move multiple notes). |
| CORE-N17 | Should | fully tested | **Checklists.** Markdown task-list items (`- [ ] item`, `- [x] item`) in note text render as checkboxes, and toggling one updates the note text, which stays plain Markdown so chat, search and history work unchanged. Cards with a checklist show progress (e.g. 2/5). Rapid successive toggles are coalesced into one history version. |
| CORE-N18 | Must | fully tested | **Timestamps.** A note's and part's created time is the **platform event timestamp** of the message, not the time Core received it; the receive time is stored separately. The Inbox is sorted by created time, so a backlog caught up after downtime appears in true chronological order instead of as brand-new notes at the top. A platform timestamp more than a few minutes in the future is clamped to the receive time (clock skew). |

### 4.3 Pages and categories — functional requirements

| ID | Pri | State | Requirement |
|---|---|---|---|
| CORE-P1 | Must | fully tested | Users can create, rename, reorder and delete pages. |
| CORE-P2 | Must | fully tested | Users can create, rename, reorder and delete categories within a page. |
| CORE-P3 | Must | fully tested | Categories can be moved to another page. |
| CORE-P4 | Must | fully tested | Deleting a category never destroys notes: its notes are moved to the Inbox (and the user is told how many). Deleting a page does the same for all its categories. |
| CORE-P5 | Must | fully tested | A new account starts with an empty Inbox and no pages; the UI guides the user to create the first page. |
| CORE-P6 | Could | implemented | Archive a page (hidden from the main navigation, not deleted). |
| CORE-P7 | Could | unimplemented | Per-category colour/icon. |

### 4.4 Attachments

| ID | Pri | State | Requirement |
|---|---|---|---|
| CORE-A1 | Must | fully tested | Attachments are stored by Core and served only to the owning user (authenticated, authorised requests; no public or guessable URLs). |
| CORE-A2 | Must | implemented | Attachment storage sits behind a storage-backend interface (write stream, read stream with byte ranges, delete, size). v1 has exactly one backend: **PostgreSQL** (no object storage is available). The backend is recorded per attachment, so a second backend (e.g. S3-compatible) can be added later, and existing blobs moved, without changes to the API or note data model. |
| CORE-A3 | Must | fully tested | Configurable maximum attachment size (default: 25 MiB) and per-user storage quota (deployment default, adjustable per user by the admin; Trash counts toward it). Violations produce a clear error that the bot can relay to the user. |
| CORE-A4 | Must | implemented | Attachments keep filename and media type. Core does no server-side image or document processing: no thumbnails, previews or transcoding. Originals are served exactly as stored, and clients scale them. |
| CORE-A5 | Should | fully tested | Deduplicate identical blobs per user (content hash). |
| CORE-A6 | Should | fully tested | Uploads and downloads are streamed/chunk-friendly so large files do not need to be fully buffered in memory. |
| CORE-A7 | Should | unimplemented | An operator tool moves blobs between storage backends online, without downtime or API changes. |
| CORE-A8 | Must | fully tested | The PostgreSQL backend must: stream uploads and downloads with memory bounded independently of file size; support random access for range requests; tie blob lifetime transactionally to its attachment (no orphaned blobs after deletion or a failed upload); be covered by standard PostgreSQL backup/restore (dump, PITR, replication); and work behind a connection pooler and on managed PostgreSQL. *Design note, to confirm at design time:* chunked rows in an ordinary table are preferred over PostgreSQL Large Objects (cascading delete, no orphan cleanup, logical-replication and pooler friendly); Large Objects are acceptable only if every requirement above demonstrably holds. |
| CORE-A9 | Must | fully tested | **Failed attachments never drop content.** If an attachment cannot be stored (too large, quota exceeded, blocked type, storage error), the accompanying message is not dropped: its text is always captured, and the attachment is recorded as a **failed part** (filename, size, reason) visible on the note. A message consisting only of a failed attachment still produces a note holding the failed part, so nothing is silently lost (NFR-R1). The bot is told the reason and relays it (CORE-A3). |

### 4.5 Realtime and sync

| ID | Pri | State | Requirement |
|---|---|---|---|
| CORE-S1 | Must | fully tested | Clients see changes made elsewhere (new note from a bot, edit, move on another device) without manual reload (push channel such as SSE or WebSocket). |
| CORE-S2 | Must | fully tested | Realtime delivery works with multiple Core replicas (no in-process-only pub/sub). |
| CORE-S3 | Must | fully tested | A **change feed** endpoint returns all changes (including deletions/tombstones) since an opaque cursor, so clients can (re)sync incrementally after being offline or reconnecting. |
| CORE-S4 | Must | fully tested | Mutations carry the version the client based them on. For content (note text) **the latest edit wins**: nothing is lost because every overwritten text version is kept in the note's history (EDT-3), and a client whose base version was stale is told, so it can show that the note changed. Structural operations (move, reorder, dismiss, restore) are applied so that two devices working on different notes never conflict. |
| CORE-S5 | Must | fully tested | Creations accept a client-generated ID so retries are safe (there is no `Idempotency-Key` header, decision 62); bot events and chat commands are applied once per platform message (BOT-7). |

### 4.6 Reminders (Should)

A reminder makes a note nudge the user at a chosen time. Core sends it to the user's chat through a bot and shows it in the app. Reminders are a Should for v1 (built after the capture/organise core, but including recurrence and chat commands), but the outbound part of the bot contract (BOT-11..13) is designed from the start so nothing has to be reworked.

| ID | Pri | State | Requirement |
|---|---|---|---|
| CORE-R1 | Should | fully tested | A note can have one or more reminders, each an absolute point in time. Reminders are created, changed and cleared in the app (WEB-18). |
| CORE-R2 | Should | fully tested | Each user has an IANA timezone (defaulted from the browser at first login) used to interpret quick options such as "tomorrow morning" and to display times. Stored instants are unambiguous and correct across daylight-saving changes. |
| CORE-R3 | Should | fully tested | When a reminder is due, Core queues a **delivery** for every channel the user enabled for reminders: each linked chat identity marked as reminder target, plus the in-app notification. Default: the first linked chat identity; in-app only if none is linked. |
| CORE-R4 | Should | fully tested | Deliveries are durable (stored in PostgreSQL before sending), at-least-once, and retried with backoff on transient failure. They are never dropped because a bot is temporarily down: they are sent as soon as it is back and flagged as late (e.g. more than 5 minutes past due). |
| CORE-R5 | Should | fully tested | Scheduling holds no in-process timers: any Core replica can fire due reminders and each reminder is claimed by exactly one (e.g. row-level claiming with `SKIP LOCKED`). Target: p95 within 60 s of the due time when the channel is available. |
| CORE-R6 | Should | fully tested | A reminder message contains the note text (truncated), a deep link to the note in the web app, and the note's **attachments are re-sent** into the chat (e.g. the ticket PDF), so the note's content is usable from the chat alone. If an attachment cannot be sent (too large for the platform, platform error), the message falls back to naming it and linking to the note; a failed attachment never blocks the reminder text. |
| CORE-R7 | Should | fully tested | Dismissing a note suspends its pending reminders. Restoring it re-arms those still in the future; reminders that came due while it was dismissed are not sent. |
| CORE-R8 | Should | fully tested | A reminder can be snoozed (preset durations) or marked done from the app. Fired reminders remain visible on the note (e.g. "reminded Fri 09:00"). |
| CORE-R9 | Should | fully tested | In-app: due reminders show as a notification indicator, and the user can see a list of upcoming reminders. |
| CORE-R10 | Should | fully tested | **Recurring reminders** (daily, weekly, monthly, custom interval, optionally on chosen weekdays). Recurrence is evaluated in the user's timezone, so "09:00" stays 09:00 across daylight-saving changes. Occurrences missed during an outage collapse into one late delivery rather than a burst. A recurring reminder can be ended or skipped once. |
| CORE-R11 | Should | fully tested | **Reminder actions from chat.** (a) `!remind <when>` as a reply to a message that belongs to a note sets a reminder on that note; (b) `!remind <when> <text>` creates a new Inbox note with that text and a reminder; (c) replying to a reminder message with `!snooze <duration>` snoozes it, and `!done` marks it done. Time expressions are understood in **English** (e.g. "tomorrow 9am", "in 2 hours", "friday 18:30") relative to the user's timezone. If the expression cannot be understood, nothing is created and the bot replies with what went wrong and an example. Ordinary messages never create reminders, so plain capture is unchanged. |
| CORE-R13 | Should | fully tested | Reminder time expressions are parsed by Core (not by the bots), so behaviour is identical across chat platforms and covers all supported languages in one place (English in v1). |

### 4.7 Read-only share links

A user can share a single note with someone who has no account, through an unguessable link that expires. The recipient sees the note read-only.

| ID | Pri | State | Requirement |
|---|---|---|---|
| CORE-SH1 | Must | fully tested | A user can create one or more share links for a note they own. Anyone holding the link can open it **without an account or login**; no credentials are requested. |
| CORE-SH2 | Must | fully tested | Every link **expires**. Creating a link requires choosing an expiry from presets (e.g. 1 hour, 1 day, 7 days, 30 days; default 7 days). The deployment sets a maximum lifetime (default 30 days) that cannot be exceeded. There are no permanent links. After expiry the link stops working, and expired link records are purged after a short grace period. |
| CORE-SH3 | Must | fully tested | The owner can list all their active links, per note and overall (note excerpt, created, expires, last access, view count), and **revoke** any of them. Revocation takes effect immediately. |
| CORE-SH4 | Must | fully tested | A link shows the note's **current** content, so edits stay visible through the link until it expires: text rendered as in the app (task lists shown read-only), images displayed, other attachments downloadable, and the note's created date. It shows nothing else: no page or category, source (chat platform, identity), reminders, history, owner identity or other notes. The app states this clearly when a link is created. |
| CORE-SH5 | Must | fully tested | A link stops working immediately if the note is dismissed, permanently deleted, or if the owner's account is disabled or deleted. Restoring the note from the Trash re-enables the link until its original expiry. Moving the note between pages/categories does not affect the link. |
| CORE-SH6 | Must | fully tested | Link tokens are unguessable (at least 128 bits from a CSPRNG), stored only as hashes and compared in constant time. Unknown, expired and revoked links produce the same generic response, so tokens cannot be probed. |
| CORE-SH7 | Must | fully tested | Public endpoints are strictly read-only, accept no credentials, set no cookies, and can reach only the shared note and its attachments. Attachments are fetched with the link token itself (never through URLs that carry a token or signature), only for attachments of the shared note, and access lapses with the link. |
| CORE-SH8 | Must | fully tested | Shared content is served so that it cannot interact with an authenticated session of the app (separate origin or equivalent isolation), with `Referrer-Policy: no-referrer`, `X-Robots-Tag: noindex`, non-cacheable responses, and the safe content-type/header handling of WEB-N5. |
| CORE-SH9 | Must | fully tested | Public endpoints are rate-limited per IP and per link, and a per-link request/bandwidth ceiling stops one link from exhausting the server. |
| CORE-SH10 | Must | fully tested | **The share page is a route of the web app**, loaded from a separate, cookie-free share hostname (CORE-SH8), so there is one UI codebase and one Markdown renderer. It is mobile friendly and requires JavaScript. The token travels in the URL **fragment** (`…/s#<token>`), which browsers never send to servers, so it cannot appear in access logs or referrers; the page passes it to the public API in a request header. The public API is served only on the share hostname, and Core rejects any non-public route arriving on that hostname (defence in depth beside the ingress). |
| CORE-SH11 | Should | fully tested | The operator can disable share links entirely by configuration; existing links then stop working. |
| CORE-SH12 | Should | fully tested | Link creation and revocation are audit-logged (no note content in logs). Access is counted for CORE-SH3 (last access, view count). |
| CORE-SH13 | Could | unimplemented | Extending the expiry of an existing link; sharing a whole page read-only; a `!share` chat command. |
| CORE-SH14 | Should | fully tested | **Revoke all** of a user's share links in one action. |

## 5. Accounts and authentication

### 5.1 Users and accounts

| ID | Pri | State | Requirement |
|---|---|---|---|
| AUTH-U1 | Must | fully tested | The system supports multiple users with strict data isolation. Every data access is scoped to the authenticated user; this is enforced centrally, not per endpoint by convention. |
| AUTH-U2 | Must | fully tested | A user account has: unique ID, unique **username** (login identifier), display name, optional e-mail (informational only; no feature depends on e-mail delivery), created timestamp, status (active/disabled). |
| AUTH-U3 | Must | fully tested | Sign-up is **closed**, always: there is no self-registration. Accounts are created only by the admin (AUTH-U6). |
| AUTH-U4 | Must | fully tested | Users can change their password, view and revoke active sessions/devices, and delete their account (deleting all data, including attachments). |
| AUTH-U5 | Should | fully tested | Users can export all their data (notes, pages, attachments) in an open format. |
| AUTH-U6 | Must | fully tested | The **admin** can, in the web app (WEB-19) and via the API: create users; issue an activation link for a user (new account or lost password); disable/enable a user; delete a user together with all their data; set a user's storage quota; see per-user storage usage; register and disable bot instances and rotate their credentials. No app feature lets the admin read other users' notes. |
| AUTH-U7 | Must | fully tested | There is **exactly one admin**. The admin is bootstrapped by an operator CLI command (there is no bootstrap secret in configuration) and is otherwise a normal user with their own notes, pages and links. The single-admin rule is enforced by the data model, not only the UI, and the admin role cannot be granted through the API. Changing who the admin is, or recovering a lost admin password, is an operator action (CLI) — Should. |
| AUTH-U8 | Must | fully tested | **Account activation without e-mail.** A newly created account has no password until the person opens the single-use, expiring (e.g. 7 days) activation link, which the admin hands over out-of-band, and sets their own password. The admin never sees or sets user passwords. A forgotten password is handled the same way: the admin issues a new link, which clears the current password (the account is pending activation until the link is used) and revokes the user's existing sessions. |
| AUTH-U9 | Must | fully tested | **Complete deletion.** Deleting a user (by the admin or themselves) removes their notes, pages, attachments, text history, reminders, queued and pending deliveries, share links (which stop working immediately), sessions and tokens, pairing codes and chat-identity links, and queues a lifecycle notice for every bot instance that served them (BOT-16). Afterwards Core holds nothing about the user except a content-free audit entry. Database backups are outside this guarantee; their retention is documented. |
| AUTH-U10 | Should | fully tested | **Sign out everywhere**: one action revokes all of the user's sessions and tokens (optionally keeping the current one). Together with revoking all share links (CORE-SH14), it lets a user who suspects a compromise cut off access in one step. |
| AUTH-U11 | Should | fully tested | **Security notices.** Core sends a notice to the user's linked chat identities (over the BOT-11 channel) and shows it in the app at next login when: a new session signs in (browser/OS and time), the password changes or an activation link is issued for the account, a chat identity is linked or unlinked, or a share link is created. The user can mute the new-session and share-link notices; the others cannot be muted. |

### 5.2 Authenticating users (web now, Android later)

| ID | Pri | State | Requirement |
|---|---|---|---|
| AUTH-C1 | Must | fully tested | Local authentication with username + password only; no external identity providers and no dependency on e-mail infrastructure. Passwords are stored only as salted hashes using a modern password hash (e.g. argon2id); a minimum length is enforced. |
| AUTH-C3 | Must | fully tested | The auth mechanism is suitable for both browsers and native mobile apps: short-lived access tokens plus revocable, rotating refresh tokens, obtained via a standard flow (OAuth 2.0 authorization code + PKCE against Core's own login page, so a native client never handles the password). No design that only works with browser cookies. |
| AUTH-C4 | Must | fully tested | Web sessions are protected against CSRF and XSS-based token theft (e.g. HttpOnly, SameSite cookies or equivalent), and all traffic is over TLS. |
| AUTH-C5 | Must | fully tested | Auth state is not held in Core process memory: any replica can serve any request (sessions/refresh tokens live in Postgres or are self-contained signed tokens with a revocation mechanism). |
| AUTH-C6 | Must | fully tested | Login is rate-limited and brute-force resistant. |
| AUTH-C7 | Should | unimplemented | TOTP or passkey as a second factor. |
| AUTH-C8 | Could | unimplemented | Personal access tokens for scripts/automation, scoped and revocable. |
| AUTH-C9 | Must | fully tested | **Persistent login.** After signing in, the user stays signed in on that browser or device across browser restarts, app updates and deployments, until the session expires or is ended explicitly (sign-out, revocation, account disabled, password reset by the admin). The lifetime is configurable: a sliding lifetime that each use extends (`SESSION_IDLE_LIFETIME`, default 90 days) and an optional absolute maximum (default 1 year, can be set to unlimited). A new login is needed only after that, or after explicit revocation. |
| AUTH-C10 | Must | fully tested | **Invisible renewal.** Short-lived access tokens (AUTH-C3) are renewed silently in the background. The user never sees a login prompt, or loses unsaved work, because a token expired, and renewal is safe with several tabs open and with retried requests (SEC-AUTH-7). |
| AUTH-C11 | Could | fully tested | A "shared computer" option at login: the session ends when the browser is closed. |

### 5.3 Authenticating bots and linking chat identities

Bots are **not users** and do not hold user passwords. There are two separate concerns:

1. **Bot instance authentication** — proving to Core that a request comes from a trusted bot deployment.
2. **Identity linking** — mapping a chat identity (e.g. Matrix ID) to exactly one Notekeeper user, with that user's consent.

| ID | Pri | State | Requirement |
|---|---|---|---|
| AUTH-B1 | Must | fully tested | A **bot instance** is registered in Core by the admin with a type (`matrix`, ...), a name, and a rotatable credential (client ID + secret, or equivalent). Credentials are stored hashed; multiple credentials can be valid during rotation. There is no limit on the number of bot instances, of any type. One bot instance serves any number of users, and one user can be linked to any number of bot instances. |
| AUTH-B2 | Must | fully tested | Bot credentials carry narrow scopes (e.g. `bot:ingest`, and `bot:deliver` for outbound deliveries) that permit only the bot-facing API. They can never call user-facing endpoints, and a bot can act only for users who have **linked** an external identity to that bot instance. |
| AUTH-B3 | Must | fully tested | **Linking flow**: (a) the user, logged in to the web app, requests a link for a bot type/instance and receives a short-lived (e.g. 10 min), single-use pairing code; (b) the user sends that code to the bot in chat (e.g. `!link <code>`); (c) the bot submits the code plus the sender's external identity to Core; (d) Core binds the external identity to the user and the bot replies with a confirmation. |
| AUTH-B4 | Must | fully tested | An external identity (`bot type` + `platform user ID`, e.g. homeserver-qualified) maps to at most one Notekeeper user. A user may link many external identities, across many bot instances and platforms. |
| AUTH-B5 | Must | fully tested | Users can list and revoke their links in the web app. Revocation takes effect immediately; further messages from that identity are rejected and the bot tells the sender the identity is unlinked. Notes already created stay; later edits/deletes arriving from a revoked identity are ignored. |
| AUTH-B6 | Must | fully tested | Messages from unlinked identities are never stored. The bot replies once (rate-limited) with linking instructions. |
| AUTH-B7 | Must | fully tested | Ingest requests are attributed: every note part records which bot instance and external identity created it. |
| AUTH-B8 | Should | implemented | Audit log of bot-related security events (link created/revoked, credential rotated, rejected requests). |
| AUTH-B9 | Could | unimplemented | Alternative to a shared bot service: per-user, per-bot revocable tokens (useful for very simple bots/scripts). The ingest API should be usable that way with no changes beyond auth. |

## 6. Bot integration contract (platform-independent)

This is the part that makes adding a second chat app cheap. A bot only needs to implement this contract; it never touches the database of Core.

### 6.1 Bot-facing API — functional requirements

| ID | Pri | State | Requirement |
|---|---|---|---|
| BOT-1 | Must | fully tested | Core exposes a versioned, documented (OpenAPI) bot-facing API separate from the user-facing one, using bot credentials (AUTH-B1/B2). |
| BOT-2 | Must | fully tested | **Identity resolution / linking**: redeem pairing code for an external identity; look up whether an external identity is linked (needed to decide between "ingest" and "send linking instructions"). |
| BOT-3 | Must | fully tested | **Message events**: the bot reports normalised events, each carrying: bot instance, external identity of the sender, conversation ID, platform message ID, platform timestamp, and the event kind: `message_created`, `message_edited` (references original message ID + new content), `message_deleted`. |
| BOT-4 | Must | fully tested | A message event's content is a list of typed parts: `text` (plain text or Markdown), `attachment` (see BOT-6), or `unsupported` (fallback text description, e.g. "location shared"). |
| BOT-5 | Must | fully tested | Events include **relationship hints** when the platform provides them: "replies to message X", "in thread T". Core uses them for grouping (§6.3). |
| BOT-6 | Must | fully tested | Attachment upload: the bot uploads binary content (already decrypted, if the platform encrypts it) with filename and media type, and refers to it from the message event. Uploads are streamed; resumable uploads are not required (a failed upload is simply retried, and ingestion is idempotent, BOT-7). |
| BOT-7 | Must | fully tested | **Idempotent ingestion**: the tuple (bot instance, conversation, platform message ID, event kind/edit ID) is a natural dedupe key. Replaying an event is safe and yields the same result. Delivery is at-least-once. |
| BOT-8 | Must | fully tested | Core's response to an event tells the bot what happened (note created / appended to note / updated / ignored / rejected + reason), so the bot can give feedback in chat. The response also carries a short human-readable message (English in v1, localisable per NFR-Q3) for anything the bot needs to say in chat, so bots contain no user-facing wording of their own. |
| BOT-9 | Must | fully tested | Events for one conversation are delivered by the bot in platform order. Core is nonetheless tolerant: an edit or delete for an unknown message is ignored (or parked briefly), not an error that blocks the bot. |
| BOT-10 | Should | fully tested | Core's notion of "what the bot has already delivered" (e.g. last platform timestamp per conversation) is queryable, so a bot that lost its own state can resync. |
| BOT-11 | Must | fully tested | **Outbound pull channel (Core → bot).** A bot fetches the queued outbound items addressed to its bot instance, namely deliveries such as reminders (§4.6) and lifecycle notices (BOT-16), via long-poll or streaming, claims each with a lease, and reports the outcome: done, failed-transient, or failed-permanent with a reason. Unclaimed or lease-expired items are offered again. Pull-based so bots need no inbound network exposure and Core needs no bot addresses. The channel is part of the minimal contract; reminder deliveries on it are a Should. |
| BOT-12 | Should | fully tested | A delivery names its target: external identity plus conversation ID. Core learns the conversation from linking and message events (BOT-2/BOT-3) and keeps the most recent direct-message conversation per identity. |
| BOT-13 | Should | fully tested | Each delivery has a unique ID, which the bot uses to make sending idempotent where the platform allows (e.g. a Matrix transaction ID), so a restart between sending and acknowledging does not visibly duplicate the message. After sending, the bot reports the platform message ID(s) it created, so that a user's reply to a reminder (`!snooze`, `!done`) can be mapped back to that delivery. |
| BOT-14 | Should | fully tested | **Command events.** Beyond `link`/`unlink`/`help`, the bot forwards recognised chat commands (`remind`, `snooze`, `done`) to Core as platform-neutral command events: command name, raw argument text, sender identity, conversation, and the replied-to message ID. Core interprets them and returns the outcome plus a localised reply text for the bot to show. |
| BOT-15 | Should | fully tested | **Attachment download for deliveries.** A delivery lists its attachments (filename, media type, size) and the bot can download them through the bot API, but only attachments referenced by deliveries addressed to that bot instance; bot credentials never grant general read access to a user's attachments (AUTH-B2). |
| BOT-16 | Must | fully tested | **Lifecycle notices.** When an identity is unlinked (AUTH-B5) or its user is deleted (AUTH-U9), Core queues a notice for the bot instance on the BOT-11 channel, so the bot can discard everything it holds for that identity. |

### 6.2 Bot behaviour requirements (all bots)

| ID | Pri | State | Requirement |
|---|---|---|---|
| BOT-B1 | Must | implemented | Bots are thin: no note logic, no categorisation, no grouping decisions. |
| BOT-B2 | Must | fully tested | Bots must not lose messages: after downtime or restart they catch up on messages sent meanwhile (using the platform's sync mechanism plus their durable cursor) and rely on idempotent ingestion for duplicates. |
| BOT-B3 | Must | fully tested | Feedback in chat is minimal and low-noise. Preferred default: a reaction/tick on the original message on success, a short reply on failure or when the identity is unlinked. Users can silence success feedback. |
| BOT-B4 | Must | fully tested | Bots are horizontally safe: running two replicas by mistake must not double-create notes (dedupe by BOT-7) — although a single active replica / leader election per bot instance is acceptable. |
| BOT-B5 | Must | fully tested | Bots persist any durable state they need (sync cursors, platform crypto keys) in PostgreSQL or another declared durable store, never on ephemeral container storage. |
| BOT-B6 | Should | implemented | Bots expose health, readiness and metrics endpoints and structured logs. |
| BOT-B7 | Must | fully tested | On a lifecycle notice (BOT-16) a bot deletes all per-identity and per-conversation state it stores (cursors, room mappings, cached content) and stops processing that conversation. |

### 6.3 Message → note grouping (owned by Core)

Goal: what the user perceives as *one* piece of information becomes *one* note, even if the chat platform produces several messages for it (e.g. Element sends a file as its own message, separate from its caption/text).

**Definitions**: a message is *media-only* if it contains attachments and no text; *text-only* if it has text and no attachments.

| ID | Pri | State | Requirement |
|---|---|---|---|
| GRP-1 | Must | fully tested | **Explicit relations win.** A message that replies to a message already belonging to a note, or is in a platform thread that belongs to a note, is appended to that note as a new part. This is the deterministic way for a user to say "this belongs together", and it works at any time (not limited by a time window). |
| GRP-2 | Must | fully tested | **Media adjacency.** Absent an explicit relation, a message is grouped with the sender's adjacent message in the same conversation when it falls within the **grouping window**, in either direction: (a) a *media-only* message is merged into the sender's previous note in that conversation if that note's last part is within the window and adding it does not violate GRP-4; (b) a *text-only* message is merged into the sender's previous media-only note if that note's last part is within the window and it has no text yet. |
| GRP-3 | Must | fully tested | Consecutive **media-only** messages (e.g. several photos/pages sent in a burst) within the window form one note. |
| GRP-4 | Must | fully tested | Two separate **text-only** messages are *not* merged by timing alone — quickly sent todo items must stay separate notes. A note receives at most one auto-grouped text body (a caption before or after the media); further text needs an explicit relation (GRP-1). |
| GRP-5 | Must | fully tested | The grouping window is measured from the last part added to the note, is configurable (deployment default, per-user override), and defaults to a short period (proposed: 60 seconds). The window is evaluated on **platform event timestamps**, not arrival time, so a burst delivered after bot downtime is grouped exactly as it would have been live. |
| GRP-6 | Must | fully tested | The note is created immediately on the first message (no waiting for a possible companion) and **updated in place** as related messages arrive. Users see the note in the Inbox instantly; realtime updates (CORE-S1) make later parts appear. |
| GRP-7 | Must | fully tested | Auto-grouping (GRP-2..4) only ever targets `active` notes. A deleted note never receives auto-grouped parts; a new note is created instead. An explicit relation (GRP-1) to a message of a deleted note also creates a new note, which records the relation. |
| GRP-8 | Must | fully tested | Grouping decisions are deterministic and explainable: each part records why it was attached (`first`, `reply`, `thread`, `media-adjacency`). |
| GRP-9 | Should | fully tested | The grouping policy is an isolated, replaceable module (strategy) so it can be tuned without touching bots or API contracts. |
| GRP-10 | Should | fully tested | Users can fix wrong outcomes afterwards by merging/splitting in the app (CORE-N14). |
| GRP-11 | Could | unimplemented | Optional chat-side override, e.g. a command or marker that forces "new note" or "start a batch of several messages". |

### 6.4 Edits and deletions from the chat side (owned by Core)

| ID | Pri | State | Requirement |
|---|---|---|---|
| EDT-1 | Must | fully tested | Every note part created from a chat message stores its source reference, so later events can find it. |
| EDT-2 | Must | fully tested | When the chat message is **edited**, the corresponding note part is updated in place; the note's modification time changes and clients are notified (CORE-S1). For text parts, the new text replaces the old text. |
| EDT-3 | Must | fully tested | Every version of a part's text is retained with timestamp and origin (chat or app), for chat edits and app edits alike, so that under latest-wins nothing is irrecoverably lost. History is viewable and restorable in the app (WEB-13). |
| EDT-4 | Must | fully tested | When the chat message is **deleted/redacted** on the platform, the part is removed from the note. If it was the last part, the note is moved to the Trash (not permanently deleted) **with its content kept**, so restoring it restores what was written (decision 51). |
| EDT-5 | Must | fully tested | **The latest edit wins**, regardless of origin: a chat edit replaces the part's text even if it was edited in the app before, and vice versa. "Latest" is when the edit was *made* (platform event timestamp for chat edits, server time for app edits), not when it arrives: a chat edit delivered late (e.g. after bot downtime) that is older than the part's last app edit goes into history only and does not overwrite. Clocks are assumed reasonably synchronised. |
| EDT-6 | Must | fully tested | Edits/deletes of messages that Core does not know (sent before linking, ignored, unsupported) are ignored without error. |
| EDT-7 | Must | fully tested | Edits and deletes apply also to notes in the Trash or in categories (the note stays where it is). |
| EDT-8 | Should | unimplemented | Edit events that arrive for a message which changed its attachments (where the platform allows it) update/replace the attachment part consistently. |

## 7. Matrix bot

### 7.1 Functional requirements

| ID | Pri | State | Requirement |
|---|---|---|---|
| MX-1 | Must | fully tested | The bot has its own Matrix account on a configured homeserver. It works in **direct-message rooms only**: rooms with exactly two joined members, the bot and one user. Group rooms are out of scope. |
| MX-2 | Must | fully tested | The bot accepts invites to direct-message rooms only (rate-limited) and declines other invites. If a third member joins a DM room, the bot stops processing it and says so once. Messages are processed only from linked identities; unlinked users receive linking instructions (AUTH-B6). |
| MX-3 | Must | fully tested | **End-to-end-encrypted rooms must work**, since Element creates encrypted DMs by default: the bot participates in Olm/Megolm, verifies/cross-signs as needed, decrypts messages and encrypted attachments (`m.file` / `m.image` / `m.audio` / `m.video` with encryption info), and handles key requests/backfill. |
| MX-4 | Must | fully tested | Message types handled: `m.text`, `m.notice` (ignored — used by the bot itself), `m.emote` (treated as text), `m.image`, `m.file`, `m.audio`, `m.video`, `m.location` (as a text/link part). Unknown types become `unsupported` parts with a description rather than being dropped. |
| MX-5 | Must | fully tested | Message text is taken from the `body` the user typed, which Element and other clients fill with the Markdown source, so formatting and task lists arrive exactly as written; `formatted_body` HTML is not converted (decision 42). Captions on media (`filename` + `body` semantics) are recognised so caption + file arrive as one message with two parts. Task-list syntax (`- [ ]`, `- [x]`) is preserved (CORE-N17). |
| MX-6 | Must | fully tested | Edits (`m.replace` relations) map to `message_edited`; redactions map to `message_deleted`. Replies (`m.in_reply_to`) and threads (`m.thread`) map to relationship hints (BOT-5). |
| MX-7 | Must | fully tested | Feedback: a reaction on the source message on success (default ✅); a short text reply for errors (unlinked, too large, quota) — see BOT-B3. |
| MX-8 | Must | fully tested | Commands are minimal and unambiguous: `!link <code>`, `!unlink`, `!help`; with reminders also `!remind`, `!snooze`, `!done` (CORE-R11, BOT-14). Everything else is a note. A message starting with a command prefix that is not a known command is treated as a note (nothing is ever silently swallowed). A known command with invalid arguments is answered with an error and never turns into a note. |
| MX-9 | Must | fully tested | Catch-up after downtime via the Matrix sync token stored durably, and by filling any gap the homeserver leaves in a room's timeline (`limited` sync responses) from the room's history, back to what Core already holds (BOT-B2, BOT-B5, BOT-10, decision 64). |
| MX-10 | Must | fully tested | Only messages sent after the identity was linked (or after the bot joined the room, whichever is later) are processed. History import is out of scope: older room history is never backfilled into notes. |
| MX-11 | Could | unimplemented | Support for bot-side "typing"/read-receipt to signal processing, if it reduces uncertainty for the user. |
| MX-12 | Should | fully tested | **Reminder delivery** (BOT-11..15): the bot posts the reminder as a message in the linked DM (plain text plus formatted body, with the deep link), then re-sends each attachment as Matrix media (encrypted upload in encrypted rooms), falling back to a name plus link if the homeserver refuses it. It derives the Matrix transaction ID from the delivery ID, reports the sent event IDs (BOT-13), and reports a permanent failure if the room is gone or the user has left. |
| MX-13 | Should | fully tested | On a lifecycle notice the bot leaves and forgets the DM room (with a short final message if the user unlinked themselves). |

### 7.2 Matrix-specific non-functional requirements

| ID | Pri | State | Requirement |
|---|---|---|---|
| MX-N1 | Must | fully tested | Cryptographic device keys and session state are persisted durably (Postgres) and encrypted at rest with a key from a Kubernetes secret. Losing the pod must not lose the device identity, or messages in encrypted rooms would become undecryptable. |
| MX-N2 | Must | fully tested | Uses a single active instance per Matrix bot account (one device identity); a rolling update must not run two active instances that would fight over the same device keys (e.g. `Recreate` strategy or leader lock in Postgres). |
| MX-N3 | Must | implemented | Works against any spec-compliant homeserver (Synapse, Conduit, Dendrite, matrix.org); homeserver URL and credentials are configuration. |

## 8. Web app

### 8.1 Views and functionality

| ID | Pri | State | Requirement |
|---|---|---|---|
| WEB-1 | Must | fully tested | **Page view**: shows the selected page's categories as horizontally arranged columns of note cards. |
| WEB-2 | Must | fully tested | **Inbox**: the uncategorised notes are always reachable from any page (e.g. a persistent side panel or tray) so notes can be dragged straight from the Inbox into a column of the current page. The Inbox has a visible count. |
| WEB-3 | Must | fully tested | **Drag and drop**: a note can be dragged between columns (also across the Inbox), and reordered within a column. The UI updates immediately (optimistic) and reconciles with the server. |
| WEB-4 | Must | fully tested | Moving a note to a category on **another page** is possible (e.g. via a "move to..." menu; dragging onto a page in the navigation is a nice extra). |
| WEB-5 | Must | fully tested | Every drag-and-drop action has a **non-drag alternative** (keyboard and menu "move to...") for accessibility and for touch devices where drag is awkward. |
| WEB-6 | Must | fully tested | **Dismiss** button on every note (one click, no confirmation dialog), followed by a transient **Undo** affordance (toast) of at least ~10 seconds. |
| WEB-7 | Must | fully tested | **Trash view**: list of deleted notes with restore and permanent-delete actions (CORE-N10), and indication of where each came from. |
| WEB-8 | Must | fully tested | Notes render: text (formatted, links clickable), image attachments shown inline (lazy-loaded, scaled by the browser) with a full-size viewer, other attachments as downloadable items (filename, size, type), creation time and origin ("via Matrix"). Notes with several parts render as one card. |
| WEB-9 | Must | fully tested | Notes can be edited inline (text) and attachments can be added/removed manually in the app. New notes can also be created directly in the app, into the Inbox or into any existing category (at the top of that column), with text (including checklist items) and attachments. |
| WEB-10 | Must | implemented | Page and category management (create, rename, reorder, delete) with clear feedback about what happens to contained notes (CORE-P4). |
| WEB-11 | Must | fully tested | Live updates: a note arriving from a bot appears in the Inbox within seconds, without reload, including when the user is mid-drag or editing (no jarring reflow of what is being edited). If a change to a note arrives while the user has unsaved edits in it, the draft is never overwritten: a banner shows that the note changed elsewhere (with a way to view the incoming version), saving the draft is a normal later edit that wins under EDT-5, and the incoming version stays in history. |
| WEB-12 | Must | fully tested | Account settings: password, sessions, linked chat identities (link/unlink via the pairing flow of AUTH-B3, and which identities receive reminders), timezone, bot status, grouping window. Also: sign out everywhere (AUTH-U10), revoke all share links (CORE-SH14), and which security notices are muted (AUTH-U11). |
| WEB-13 | Should | fully tested | Note history: view earlier text versions of a note (including versions overwritten by chat edits) and restore one (EDT-3). Notes changed from chat show a subtle "edited" marker. |
| WEB-14 | Must | fully tested | **Global search**, reachable from every view (persistent search field plus keyboard shortcut): searches all pages, categories and the Inbox, optionally the Trash. Results show a snippet, where the note lives (page/category, Inbox or Trash) and its date; selecting one opens the note in place. Filters: page, category, has attachment, and (once reminders ship, §4.6) has reminder. Backed by CORE-N13. |
| WEB-15 | Should | fully tested | Merge/split notes (CORE-N14). |
| WEB-16 | Should | fully tested | Keyboard shortcuts for common actions (new note, search, dismiss, move, focus Inbox). |
| WEB-17 | Could | unimplemented | Alternative layouts for a page (list, compact) — exact look is deferred (see below). |
| WEB-18 | Should | fully tested | Reminders on notes: set, change, snooze and clear a reminder with a date/time picker and quick options; a visible indicator on cards with a pending reminder; list of upcoming reminders; in-app notification when one is due (CORE-R1..R9). |
| WEB-19 | Must | fully tested | **Admin section**, visible only to the admin: create users and hand out activation links, disable/enable/delete users, set storage quotas, view storage usage, register bot instances and rotate their credentials (AUTH-U6). |
| WEB-20 | Should | fully tested | Checklist checkboxes on cards can be toggled directly, without entering edit mode (CORE-N17). |
| WEB-21 | Must | fully tested | **Sharing UI.** A "Share" action on every note: choose an expiry, create the link, copy it (and use the device share sheet where the browser offers one), see existing links for the note and revoke them. A settings view lists all active links (CORE-SH3). Notes with an active link show an indicator. |
| WEB-22 | Should | fully tested | **Columns can be moved.** A column is dragged by its title to another place on its page, or to another page (dropped on that page's tab, which puts it last, or held over the tab until the page opens and dropped between its columns). The column menu does the same without dragging: one step left or right, or to another page. The change shows at once, moving to another page can be undone, and other open windows follow (CORE-P2, CORE-P3, WEB-5). |
| WEB-23 | Should | fully tested | **Pages can be reordered.** A page tab is dragged to another place among the tabs (the tab strip scrolls while it is held near an edge), or moved with the page menu: one step left or right. The change shows at once and other open windows follow (CORE-P1, WEB-5). |

### 8.2 Web app non-functional requirements

| ID | Pri | State | Requirement |
|---|---|---|---|
| WEB-N1 | Must | fully tested | **Responsive**: fully usable on a phone-sized viewport, since the app must be reachable "from every device I own". |
| WEB-N2 | Must | fully tested | Only the user API is used (plus the public share API on the share page), so the same functionality is available to a future Android client. |
| WEB-N3 | Must | fully tested | Interaction feels instant: user actions are reflected within 100 ms (optimistic UI); initial page load ≤ 2 s on a typical broadband connection for a page with up to 500 notes. |
| WEB-N4 | Should | fully tested | Accessible (WCAG 2.1 AA): keyboard operable, screen-reader labelled, sufficient contrast, respects reduced-motion and dark mode. |
| WEB-N5 | Must | fully tested | All user-supplied content (note text, filenames, formatted chat content) is sanitised before rendering; attachments are served with safe content types and headers to prevent XSS. |
| WEB-N6 | Must | implemented | Supports current versions of major evergreen browsers (Firefox, Chromium-based, Safari). |
| WEB-N8 | Should | fully tested | Installable as a PWA (manifest, service worker for the app shell), so the web app can serve as the "app" on phones until a native client exists. |
| WEB-N7 | — | — | *Exact visual design (columns vs other arrangements, theming) is intentionally undefined and will be specified separately.* |

## 9. Android client (future — constraints on the design now)

No Android requirements are in scope for v1. To keep the option open:

| ID | State | Requirement |
|---|---|---|
| AND-1 | unimplemented | All functionality is available through the versioned, documented user API (OpenAPI); the web app has no private endpoints. |
| AND-2 | unimplemented | Native-friendly auth (AUTH-C3): OAuth 2.0 code + PKCE, refresh tokens, per-device session listing/revocation. |
| AND-3 | unimplemented | Sync-friendly API (CORE-S3, S4, S5): change feed with tombstones, stable client-generatable IDs, versions, idempotent writes — so offline-first operation can be added without redesigning the API. |
| AND-4 | unimplemented | The realtime channel (CORE-S1) works over plain HTTP(S)/WebSocket so a mobile client can use it. Notekeeper itself sends no push notifications: reminders arrive as chat messages, and the chat app's notification settings decide how the user is alerted. |
| AND-5 | unimplemented | Attachment endpoints support range requests and conditional requests so they can be cached and downloaded efficiently on mobile networks. |
| AND-6 | unimplemented | A future Android **share target** ("share to Notekeeper") is just another note-creation client and needs no special backend support beyond the user-facing note-creation API (with attachments). |
| AND-7 | unimplemented | API stability policy: backwards-compatible changes only within a major version, and an explicit deprecation period, because installed mobile apps cannot be force-updated. |

## 10. End-to-end flows

**F0 — Create an account.** The admin opens Admin → Users → "New user" and enters a username → Core creates the account without a password and shows a one-time activation link → the admin sends it to the person by any channel → they open it, choose a password and land in their empty account.

**F1 — Link a chat account.** User logs in to the web app → Settings → "Connect Matrix" → sees a code → sends `!link 7GQ4-K2XM` to the bot in Element → bot redeems the code with Core, identity is linked → bot replies "Linked to your account" → the web app shows the link.

**F2 — Send a text note.** User types "buy milk, eggs" in the bot DM → bot receives it (decrypting if needed) → bot posts `message_created` to Core → Core resolves identity → creates a note in the Inbox → responds `note_created` → bot reacts ✅ → web app (open on another device) shows the note in the Inbox within seconds.

**F3 — Send a file with a caption.** User sends a PDF, then types "concert Friday" within the window. → PDF message: Core creates a note with an attachment (GRP-6) → text message: Core appends it to that note via media adjacency (GRP-2) → one card, "concert Friday" + PDF.

**F4 — Two quick todo items.** User sends "call dentist", then "renew passport" 5 s later. → Two notes (GRP-4). They can be merged manually if desired (CORE-N14).

**F5 — Edit in chat.** User edits "buy milk, eggs" to "buy milk, eggs, bread" in Element → bot posts `message_edited` → Core updates the part → note is updated everywhere. Whichever edit is latest wins (EDT-5); the earlier text stays available in the note's history (EDT-3).

**F6 — Organise.** In the web app, the user opens the "Chores" page, drags the note from the Inbox into the "This week" column. Order and location are persisted; other devices update.

**F7 — Dismiss and undo.** User clicks dismiss on a note → it disappears and a toast "Note dismissed — Undo" appears → clicking Undo restores it to its previous column and position. Later, the user opens the Trash and restores another note from last week.

**F8 — Revoke a bot link.** The user removes the Matrix link in Settings → the next message from that Matrix ID is rejected, and the bot answers with linking instructions.

**F9 — Reminder.** In the app the user sets a reminder on the "concert Friday" note for Friday 09:00 → at that time a scheduler in any Core replica claims the due reminder and queues a delivery for the user's Matrix identity → the bot, long-polling for deliveries, claims it, posts a message with the note text and a link in the DM, and reports it delivered → the app marks the reminder as sent. If the bot was down at 09:00, the message goes out when it returns, flagged as late.

**F10 — Search.** From any view the user presses the search shortcut, types "concert" → results from all pages, the Inbox (and the Trash if enabled) with their locations → selecting one opens the note in its column.

**F11 — Share a note.** The user opens a note, chooses Share → "7 days" → the app shows a link → the user pastes it into any chat or e-mail → the recipient opens it without an account and sees the note read-only, with its attachments → after 7 days, or when the owner revokes it or dismisses the note, the link stops working.

## 11. Non-functional requirements (system-wide)

### 11.1 Architecture and deployment

| ID | Pri | State | Requirement |
|---|---|---|---|
| NFR-D1 | Must | fully tested | **Stateless services.** Core and the web frontend hold no state between requests that isn't in PostgreSQL. Any replica can serve any request; pods can be killed at any time without data loss. |
| NFR-D2 | Must | fully tested | **PostgreSQL is the only stateful dependency** (data, attachments per CORE-A2, sessions, search index, reminder schedule and delivery queue, bot cursors/keys). No requirement for Redis, a message queue, an external search engine or persistent volumes in v1. Cross-replica coordination (realtime fan-out, locks, job claiming, reminder scheduling) uses Postgres (e.g. `LISTEN/NOTIFY`, advisory locks, `SKIP LOCKED`). |
| NFR-D3 | Must | unimplemented | Runs on Kubernetes: container images per component, configuration by environment/config files, secrets from Kubernetes Secrets, liveness/readiness/startup probes, graceful shutdown (drain in-flight requests and streams). |
| NFR-D4 | Must | fully tested | Schema changes via versioned migrations, applied in a controlled way (init container or Job), backwards-compatible across one release so rolling updates need no downtime. |
| NFR-D5 | Must | implemented | Components are independently deployable and scalable: Core, web app, and each bot are separate deployables. A bot outage never affects the web app; a Core outage never loses chat messages (bots retry, chat platform retains history). |
| NFR-D6 | Should | fully tested | **Example** Kubernetes manifests (Deployments, Services, Ingress, ConfigMap/Secret templates, migration Job, probes) that show how to run the components, plus a docker-compose setup for local development. No packaged Helm chart or operator, and no management of a complete cluster setup; the operator adapts the examples. |
| NFR-D7 | Should | unimplemented | Bots, Core and web app can be versioned and released independently (contract versioned via BOT-1). |
| NFR-D8 | Must | fully tested | Works on **PostgreSQL 16 and later**. CI runs against 16 and the newest stable release, and nothing that only exists in newer versions is required (for example, identifiers such as UUIDv7 are generated by the application). |

### 11.2 Extensibility

| ID | Pri | State | Requirement |
|---|---|---|---|
| NFR-X1 | Must | fully tested | Adding a new chat platform requires **only** a new bot implementing the bot contract (§6) — no Core changes except registering a new bot type. |
| NFR-X2 | Must | fully tested | Any number of bot instances per platform and platforms per user; notes record their origin (bot type/instance) so the UI can show it. |
| NFR-X3 | Should | unimplemented | Core is structured so that additional note types (checklists, reminders/due dates) can be added without breaking existing notes or clients (extensible/versioned content schema, unknown fields preserved by clients). |

### 11.3 Security and privacy

These are the general security requirements. The detailed "must not be possible" list, access matrix and accepted risks are in [security-requirements.md](security-requirements.md).

| ID | Pri | State | Requirement |
|---|---|---|---|
| NFR-S1 | Must | unimplemented | TLS for all external traffic; secrets never logged or committed; credentials stored hashed (users, bots) or encrypted (Matrix keys). |
| NFR-S2 | Must | fully tested | Least privilege between components: bots only reach the bot-facing API (and their own durable state); Web/Android only reach the user API (and the web app's share page the public share API). Network policies restrict database access to Core (and the bots for their own tables/schema). |
| NFR-S3 | Must | fully tested | Multi-tenant isolation is tested (automated tests asserting that user A can never read/modify/enumerate user B's notes, pages, attachments or links). Consider database row-level security as defence in depth. Public share endpoints are covered too: tests assert that a link exposes only its own note and attachments. |
| NFR-S4 | Must | fully tested | Inputs are validated and size-limited (message length, attachments, number of parts). Rate limits on all public endpoints, with stricter limits on auth, pairing-code redemption and ingestion. |
| NFR-S5 | Must | implemented | **Privacy note (accepted trade-off):** notes originate from E2EE chat but are stored readable by the Notekeeper server. Documentation must state this clearly. Optional encryption at rest of attachments/DB is a Should. |
| NFR-S6 | Should | fully tested | Audit log for security-relevant events; dependency and image vulnerability scanning in CI. |
| NFR-S7 | Must | fully tested | Personal data handling: data export and full deletion on request (AUTH-U4/U5); logs contain no note content. |

### 11.4 Reliability and data integrity

| ID | Pri | State | Requirement |
|---|---|---|---|
| NFR-R1 | Must | fully tested | **No note is silently lost.** After Core has acknowledged an event, it is durably stored; if Core is unavailable, bots retry with backoff and continue from their cursor. |
| NFR-R2 | Must | fully tested | Delivery is at-least-once with idempotent handling, so duplicates never produce duplicate notes. |
| NFR-R3 | Must | fully tested | Deleting is always soft first (Trash); nothing is permanently deleted without an explicit user action (or account deletion by the admin, AUTH-U6). |
| NFR-R4 | Must | fully tested | Backup and restore of PostgreSQL is possible with standard tooling (e.g. `pg_dump`, WAL archiving/PITR); a restore procedure is documented and includes attachments (hence attachment storage must be part of that backup, cf. CORE-A2). |
| NFR-R5 | Should | unimplemented | Target availability for a personal/small-team deployment: ≥ 99.5 % monthly for Core; short outages are acceptable because capture is buffered by chat platforms. |

### 11.5 Performance and scale

Targets assume friends-and-family use (see §12).

| ID | Pri | State | Requirement |
|---|---|---|---|
| NFR-P1 | Must | fully tested | Ingest latency from bot receiving a message to the note visible in the web app: p95 ≤ 3 s (excluding attachment transfer time). |
| NFR-P2 | Must | fully tested | API read latency p95 ≤ 300 ms for standard queries (page with 500 notes, trash listing, search) at the sizing below. |
| NFR-P3 | Must | fully tested | Sizing: up to 50 users, 50 000 notes per user (typical usage far lower), 50 GB attachments in total, with a single Postgres instance and 2 replicas of Core. |
| NFR-P4 | Should | fully tested | Lists are paginated / lazily loaded (Trash, large categories); the change feed is paginated. |

### 11.6 Observability and operations

| ID | Pri | State | Requirement |
|---|---|---|---|
| NFR-O1 | Must | fully tested | Structured (JSON) logs to stdout with request/correlation IDs propagated from bot → Core, so one chat message can be traced end to end. |
| NFR-O2 | Must | fully tested | Prometheus-compatible metrics for every component (request rates and latencies, ingest outcomes, grouping decisions, reminder scheduling lag and delivery outcomes, bot lag, realtime connections, DB pool). |
| NFR-O4 | Must | fully tested | Health endpoints distinguish *alive* from *ready* (DB reachable, migrations current). |
| NFR-O5 | Must | fully tested | All configuration is externalised and documented; no config requires a rebuild. |

### 11.7 API and compatibility

| ID | Pri | State | Requirement |
|---|---|---|---|
| NFR-API1 | Must | fully tested | The user, bot and public share APIs are each described by an OpenAPI document that is the source of truth for clients (web, Android, bots); clients/SDKs can be generated from it. |
| NFR-API2 | Must | fully tested | Versioned (major version in path or header); backwards-compatible evolution within a version; deprecation policy (see AND-7). |
| NFR-API3 | Must | fully tested | Consistent conventions: UUID IDs, RFC 3339 UTC timestamps, cursor-based pagination, problem-details error format, client-chosen ids for creations (CORE-S5). |
| NFR-API4 | Must | fully tested | Uploads/downloads for attachments follow standard HTTP semantics (streaming, `Range`, `ETag`/conditional requests). |

### 11.8 Quality and maintainability

| ID | Pri | State | Requirement |
|---|---|---|---|
| NFR-Q1 | Must | fully tested | Grouping and edit-handling rules (§6.3, §6.4) are covered by automated scenario tests derived from the flows in §10. |
| NFR-Q2 | Must | fully tested | CI runs unit, integration (real PostgreSQL) and end-to-end API tests; the Matrix bot is testable against a local homeserver in CI. |
| NFR-Q3 | Should | unimplemented | The UI and everything bots say in chat are **English only** in v1, but user-facing strings are externalised (message catalogue, no hard-coded text in logic; Core supplies bot-facing text per BOT-8) and dates, times and numbers are formatted per locale, so other languages, Dutch first, can be added later without changing application logic. |
| NFR-Q4 | Should | implemented | Developer documentation: architecture, API, bot-writing guide (how to add a new chat platform), deployment, backup/restore. |
| NFR-Q5 | Must | implemented | **Tests are easy to run, in tiers, through `make` targets**, all listed by `make help`: `make test` (unit tests of every component; no Docker or network needed, only the language toolchains and, for the Matrix bot, a C compiler and the libolm library with its headers) with `make test-core`, `make test-bot` and `make test-web` per component; `make test-integration` (per-component integration tests against a real PostgreSQL, Docker required); `make test-e2e` (the whole stack in docker-compose: Core, bot, a Matrix homeserver and the web app driven by a browser); `make lint`; and `make check`, which runs everything CI runs. |

## 12. Assumptions

1. Users are friends and family of the operator; sign-up is closed and there is a single admin, who is also a normal user.
2. Bots are deployed by the operator. Each bot instance may serve many users; users may use many bots; users talk to bots in direct messages only.
3. A single Notekeeper deployment is operated by one party (self-hosted); there is no multi-organisation tenancy.
4. Notes are primarily text plus a few files (tickets, photos, PDFs); very large media is uncommon. Object storage is unavailable, so attachments live in PostgreSQL.
5. No e-mail sending and no identity provider are available; every flow (activation, password reset, notifications) works without them.
6. Users have reliable connectivity when organising notes; offline use is a later concern.
7. Server clocks and homeserver clocks are reasonably synchronised (NTP), which "latest edit wins" relies on.

## 13. Decisions log

Answers given after the first draft, and where they are reflected.

| # | Topic | Decision | Reflected in |
|---|---|---|---|
| 1 | Users | Friends and family, closed sign-up, single admin who creates accounts | AUTH-U3, U6, U7, U8, WEB-19, F0 |
| 2 | Inbox | One global Inbox per user | WEB-2 |
| 3 | Bots | A bot serves many users; any number of bots allowed | AUTH-B1, NFR-X2 |
| 4 | Attachment storage | PostgreSQL only for now, abstracted so object storage can be added later | CORE-A2, A7, A8 |
| 5 | Grouping | Proposed policy accepted | GRP-2..5 |
| 6 | Edit conflicts | Latest edit wins; every version kept in history | EDT-3, EDT-5, CORE-S4, WEB-13 |
| 7 | Trash | Keep forever; permanent delete on explicit action only | CORE-N10, N11 |
| 8 | History import | None | MX-10, §2.2 |
| 9 | Login | Local passwords only, no OIDC, no e-mail dependency | AUTH-C1, U8 |
| 10 | Undo | Dismissal only | CORE-N8, §2.2 |
| 11 | Search / reminders | Global search is a Must; reminders (delivered to chat and in-app) are a Should | CORE-N13, WEB-14, §4.6, BOT-11..13, MX-12 |
| 12 | Group chats | DM only | MX-1, MX-2 |
| 13 | Routing from chat | None; everything lands in the Inbox | §2.2 |
| 14 | Reminders from chat | Wanted: `!remind`, `!snooze`, `!done` (Should) | CORE-R11, R13, BOT-14, MX-8 |
| 15 | Recurring reminders | Wanted (Should) | CORE-R10 |
| 16 | Reminder targets | Each user picks reminder targets, default the first linked chat identity | CORE-R3 |
| 17 | Reminder attachments | Re-sent into the chat, with fallback to a link | CORE-R6, BOT-15, MX-12 |
| 18 | Languages | English only in v1: UI, bot messages, search and reminder time input. Dutch can be added later | CORE-N13, CORE-R11, NFR-Q3 |
| 19 | Metrics / tracing | Prometheus metrics are a Must; OpenTelemetry tracing dropped | NFR-O2 |
| 20 | Kubernetes | Example manifests are sufficient; no Helm chart, no full cluster management | NFR-D6, §2.2 |
| 21 | PDF/attachment content search | Not required | §2.2 |
| 22 | Checklists | Markdown task lists as interactive checkboxes (Should) | CORE-N17, WEB-20 |
| 23 | Share links | Must: read-only, openable without an account, always expiring. The share page is a route of the SPA on a second hostname (token in the URL fragment); no server-rendered page, no no-JavaScript support | §4.7, WEB-21 |
| 24 | Push notifications | Not a Notekeeper requirement; reminders reach the chat, whose notifications alert the user | CORE-R12 removed, AND-4, §2.2 |
| 25 | Review gaps | All seven fixed: conditional reminder filter, failed attachments never drop text, platform timestamps for notes, no overwrite of drafts, complete user deletion, no push contradiction | WEB-14, CORE-A9, CORE-N18, WEB-11, CORE-A4, AUTH-U9, BOT-16, BOT-B7 |
| 26 | Security requirements | Kept in a separate file, written as abuse cases that must fail | [security-requirements.md](security-requirements.md) |
| 27 | Operator vs admin | Not differentiated further: the admin is the operator, trusted, with full database access; the app just doesn't expose other users' content | security-requirements.md R1, SEC-ADM |
| 28 | Persistent sessions | Users stay signed in for a configurable time (sliding, default 90 days), with silent token renewal | AUTH-C9, C10 |
| 29 | Security suggestions | Accepted: sign out everywhere, revoke all links, security notices. Dropped: link passwords, CSP report endpoint, signed images/SBOM, incident procedure | AUTH-U10, AUTH-U11, CORE-SH14 |
| 30 | Thumbnails | Not required: originals are served as stored, no server-side image processing | CORE-A4, WEB-8, SEC-CNT-5 |
| 31 | PostgreSQL version | 16 and later | NFR-D8 |
| 32 | Test tooling | Tiered `make` targets: unit, integration, end-to-end | NFR-Q5 |
| 33 | Share page | SPA route on a second, cookie-free hostname rather than a separately rendered page | CORE-SH8, CORE-SH10 |
| 34 | Tech stack | Go (Core and Matrix bot), React SPA, PostgreSQL 16+; see [tech-stack.md](tech-stack.md) | tech-stack.md |
| 35 | Technical design | Written as [design/](design/README.md): schema, APIs, auth, ingestion, realtime and outbox, Matrix bot, web app, deployment and tests, with a requirement-to-design traceability table | design/ |
| 36 | Inbox ordering | The Inbox is sorted by created time (no manual order); manual order exists inside categories. Resolves the conflict between CORE-N4 and CORE-N18 | CORE-N2, CORE-N4, CORE-N18 |
| 37 | Olm library | The Matrix bot uses libolm from the system (cgo), as the mautrix bridges do, not pure-Go goolm; `make test-bot` therefore needs libolm and a C compiler installed | NFR-Q5, tech-stack.md §4 |
| 38 | Matrix sync token | Found in the M0 spike: mautrix-go saves its sync token before processing events, so the bot commits it only after processing (`syncack`), otherwise a failure mid-batch loses messages | BOT-B2, NFR-R1, design/06 §3 |
| 39 | Visual direction | **Paper** chosen (warm, calm, book serif for notes, terracotta accent); **Quiet** kept as a possible alternative theme; Ink removed | docs/design/ui/ |
| 40 | Creating notes in the app | Notes can be created directly into the Inbox or any existing column, from a column's "Add a note" row, a New note button and the N key | WEB-9, WEB-16, design/02 §1.2, design/07 |
| 41 | Repository | github.com/Niboor/notekeeper; Go module paths use it. Integrating with the operator's own Kubernetes stack is out of scope (only generic example manifests, NFR-D6) | tech-stack.md §11 |
| 42 | Message text source | The bot uses the `body` of a Matrix message (the Markdown the user typed) instead of converting `formatted_body` HTML back to Markdown: converting would lose or mangle what the user wrote, and Element's `body` already carries the source | MX-5, design/06 §5 |
| 43 | Action paths | Action endpoints are sub-paths (`POST /notes/{id}/move`, `/dismiss`, `/restore`, `/reminders/{id}/snooze`, `/me/sessions/revoke-all`, `/admin/users/{id}/activation-link`) rather than `:verb` suffixes, which the chi router used by the generated server cannot match | design/02 |
| 44 | Authorisation source of truth | Who may call an operation is declared once, in its OpenAPI `security` (anonymous, user, or the `admin` scope); the router enforces it fail-closed, and the authorisation matrix test is generated from the same declarations. A route not in the document is not served | SEC-ISO-1, SEC-API-2, design/02, design/08 §5 |
| 45 | Event stream start | A fresh event stream begins with `event: hello` carrying the current change number; the client refetches its views on it, which closes the gap between its initial fetch and the subscription. Reconnects resume from `Last-Event-ID` | CORE-S1, design/05 §2 |
| 46 | Page limits | A `limit` above the maximum (200) is capped, not refused | SEC-API-3, design/README §3 |
| 47 | Rebalancing | A category, page or column whose position keys grow past 48 characters is rebalanced inline, under the user lock, in the transaction that triggered it, instead of by a queued job: it is rare, bounded by the size of one list, and inline needs no second mechanism to reason about. Clients get change entries for every rewritten key | design/01 §7, design/05 §3 |
| 48 | Per-user ids | Ids that clients may choose (pages, categories, notes, attachments) are unique per user (composite primary key), so creating something under an id that belongs to someone else behaves exactly like an unused id and reveals nothing (SEC-ISO-3). Blobs get server-generated ids and an upload is found by the client's attachment id | SEC-ISO-3, design/01 §1, §6 |
| 49 | Upload headers | The upload body is `application/octet-stream` (the only type the generated server hands through raw); the file's name and media type travel in `X-Filename` and `X-Media-Type` | design/02 §1.3 |
| 50 | Authentication order | Authentication runs before the generated code parses parameters and bodies (a route-group middleware), so an unauthenticated caller always gets 401, never a validation error | SEC-API-2, design/README §2 |
| 51 | Chat deletion of a last part | Deleting the chat message that produced a note's last part dismisses the note and keeps the part, instead of leaving an empty note in the Trash. The Trash is the undo (EDT-4), nothing a person wrote disappears because a chat message was deleted, and restore is meaningful | EDT-4 |
| 52 | Event ids per user | An ingest event id is unique per bot instance and user. Answering a repeated id with the stored outcome only when the same user sent it stops a colliding id from returning another user's note id | BOT-7, SEC-ISO-1 |
| 53 | Chat edits target the caption | Only text is edited from chat: the k-th text of an edit replaces the k-th text of the message, so a caption on a file can be edited. Replacing the file itself (EDT-8) is not possible on Matrix and stays unimplemented in v1 | EDT-2, EDT-8 |
| 54 | Share lookups | Share links are resolved by token hash without a user context (the table has no row-level security), then everything is read as the owner, scoped to the one note. A note in the Trash, a revoked or expired link, a disabled owner and an unknown token all give the same 404. Public rate limits are per replica and in memory; creation limits are in PostgreSQL | CORE-SH5, CORE-SH6, CORE-SH9, SEC-SHR-3 |
| 55 | Scheduler policy | The reminder scheduler is the only code that reads a table across users. It does so through a policy on `reminders` that a transaction opts into with `app.scheduler`, then works one user at a time under that user's own row-level security. The bot outbox, notifications and share links are the other cross-user lookups, and they have no row-level security because they are addressed by their own keys | CORE-R5, SEC-ISO-10 |
| 56 | Reminder time expressions | Chat times are parsed by Core in the user's zone relative to the command's platform timestamp: relative (`in 2 hours`), day and time (`tomorrow 9am`, `friday 18:30`, `12 dec`), bare times (next occurrence), a weekday alone (09:00, next such day). A time that has already passed is refused, except a weekday, which moves to next week. Recurrence exists through the app only (daily, weekly, monthly, weekday sets) and is stored as an RFC 5545 subset | CORE-R10, CORE-R11, CORE-R13 |
| 57 | Deletion in two phases | Deleting an account first marks it `deleting` (it stops working everywhere, because every entry point checks the status live, and the bots are told to forget the chat), then a background job removes attachment data in small batches and finally the account row, whose foreign keys remove everything else. Completeness is checked by a test that scans every table with a `user_id` column, so a new table that forgets to cascade fails it | AUTH-U9, SEC-DATA-5 |
| 58 | Blob backend migration deferred | CORE-A7 (moving attachments between storage backends online) stays unimplemented: v1 has one backend, PostgreSQL, by the requirement that it be the only stateful dependency (NFR-D2). The blob code is already behind `blobs.Service`, so a second backend and the tool can be added later without API changes | CORE-A2, CORE-A7 |
| 59 | Rate limits and their scope | Request limits per address, per signed-in user, per bot instance and per linked person are in-memory token buckets per replica, configurable (`NK_RATE_*`), and counted in `nk_rate_limited_total`. Limits that must hold across replicas live in PostgreSQL: login and pairing attempts, link creation, exports. Uploads are capped at a few at once per caller, and every database connection carries a statement and an idle-transaction timeout | SEC-API-4, SEC-BOT-10, NFR-S4 |
| 60 | Features not built in v1 | These stay unimplemented on purpose, and nothing depends on them: a second factor and personal access tokens (AUTH-C7, AUTH-C8, SEC-AUTH-14), per-user bot tokens (AUTH-B9), native-client authorisation with PKCE (SEC-AUTH-10: there is no native client yet), bulk operations, per-category colours, alternative page layouts (CORE-N15, CORE-P7, WEB-17), a chat-side "force new note" marker and typing indicators (GRP-11, MX-11), extending a share link, sharing a page and `!share` (CORE-SH13), replacing a file from a chat edit (EDT-8, decision 53), an antivirus hook (SEC-CNT-9), logging and trusting new Matrix devices (SEC-MX-6), and moving blobs between backends (CORE-A7, decision 58). The design leaves room for each | AUTH-C7, AUTH-C8, AUTH-B9, SEC-AUTH-10, SEC-AUTH-14, CORE-N15, CORE-P7, WEB-17, GRP-11, MX-11, CORE-SH13, SEC-CNT-9, SEC-MX-6 |
| 61 | Implemented, not fully demonstrated | These rows stay `implemented` because an honest test is missing or impossible here: NFR-D3 (the manifests are validated and the images run in Docker, but no cluster is available to the tests), NFR-D5 and NFR-D7 (independent deployment and versioning are properties of the layout and the `/bot/v1` contract), NFR-X3 (checklists and reminders were added without breaking notes or clients), NFR-S1 (TLS is the ingress's job; the rest is tested piecemeal), NFR-R5 (an availability target is measured by the operator's monitoring, not a test), NFR-Q3 and NFR-Q5 (message catalogue and `make help` are reviewed), CORE-A2 (the seam is `blobs.Service`, not an interface with a second implementation), CORE-P6, WEB-10, BOT-B1, BOT-B6, MX-N3 (only Synapse is available to the tests), AUTH-B8 (rejected bot requests are counted in metrics, not audited), WEB-N6 (in CI, Firefox and WebKit each pass all seven tagged browser tests and both block; WebKit needs https for its Secure cookies; Safari itself is not tested, only its engine) and SEC-OPS-6 (minimal pinned images are tested; the trivy scan of the built images runs in CI) SEC-BASE-4 (see decision 63) and six rows whose only verification is a review of the design or the documentation, not a test: CORE-A4, CORE-N11, NFR-Q4, NFR-S5, SEC-CNT-5 and SEC-DATA-7 (the other rows that the traceability table lists under the `Review` tier also cite tests, and keep `fully tested`). Also worth knowing: SEC-OPS-3's NetworkPolicies are checked as manifests only and have never run on a cluster CNI | NFR-D3, NFR-R5, WEB-N6, SEC-OPS-6, SEC-BASE-4, SEC-OPS-3, CORE-A4, CORE-N11, NFR-Q4, NFR-S5, SEC-CNT-5, SEC-DATA-7 |
| 62 | No `Idempotency-Key` header | Found in the review: the header was designed (README §3, NFR-API3, SEC-ISO-8) but never built. Creations take a client-chosen id, unique per user, which makes a retry safe; chat events and commands are applied once per platform message. The unused `idempotency_keys` table is dropped (migration 0009). Retrying the creation of a share link or a pairing code makes a second one, which is harmless: both are limited, listed and revocable | CORE-S5, NFR-API3, SEC-ISO-8 |
| 63 | Security wording made true | Requirements now say what holds: row-level security covers the content tables and is a defence against a forgotten filter, not against arbitrary SQL (the user is a settable session value); the admin who issues an activation link could use it first (accepted risk R1: sessions revoked, audited, announced); rejected bot requests are counted in `nk_bot_requests_rejected_total`, not audit rows; `MX_PICKLE_KEY` cannot be rotated without a new device (SEC-BASE-4 is `implemented`). A Matrix bot instance must have an identity domain. Not done: the dev database passwords in `deploy/sql/roles.sql` are still fixed (the operator replaces them, documented), and a stolen bot key can still redirect a linked user's reminders by sending events as that user (accepted risk R3) | SEC-ISO-10, SEC-ADM-2, SEC-AUD-1, SEC-BASE-4, SEC-BOT-5, SEC-BOT-11 |
| 64 | Bot never drops what it cannot yet judge | A `limited` sync timeline is filled from room history back to Core's newest message for the room (`GET /conversations/{id}/cursor`), before the batch is handled; "could not find out whether this is a two-person chat" is retried and then stops the batch (replayed after restart) instead of dropping the message; the SDK stops retrying a request after ten consecutive `500`s (a poison event) while outages are retried without limit; NUL bytes and invalid UTF-8 in chat text are repaired in Core; undecryptable messages get a short reply; reminders are only sent after a live check of the room and the recipient; an alert fires when the sync stalls | MX-9, BOT-B2, BOT-10, NFR-R1, SEC-MX-2, design/06 §3 |
| 65 | Login throttle | One attempt is counted against three keys before anything is checked, in a locked step each: the account from one address (strict), the account from anywhere (50 free attempts, never more than 30 seconds), and the address (20 free). So bursts cannot all pass and an outsider only slows their own address. Password confirmation and activation have keys of their own; activation looks at its token before hashing. Failed logins are audited with the address. Multi-range downloads are refused with `416` | SEC-AUTH-2, SEC-API-4, SEC-SHR-8, design/03 §3 |
| 66 | Notes and text limits | An account holds at most `NK_MAX_NOTES_PER_USER` notes and `NK_MAX_TEXT_BYTES_PER_USER` bytes of text (history included), counted by triggers and enforced when a change commits, only against growth; history keeps the newest 200 versions per part. From chat a full account gets a readable reply, never an error to retry | SEC-API-3, SEC-CNT-6, design/01 §6.0 |
| 67 | Outbox, commands and reminders | Queued chat deliveries are cancelled when their reminder, note or chat is removed or reminders are switched off; finished items lose their text at once and are deleted after 30 days; state-changing chat commands are applied once per message; the time of linking is the platform's time of the `!link` message; a firing reminder that fails is set aside for ten minutes and does not stop the others; recurring reminders follow the profile time zone (the reminder's `tz` is informational); "in N days" is calendar days | BOT-7, CORE-R2, SEC-DATA-5, design/05 §5 |
| 68 | Reads, deletion and jobs | Read transactions are REPEATABLE READ so a list and what is loaded for it agree (the export's snapshot is held open while it streams, bounded by the idle-transaction timeout); account deletion works in batches of short transactions; housekeeping jobs continue past one failing account; the change feed tells stale clients to resync when what they missed was purged or they are ahead of it | AUTH-U9, CORE-S3, design/03 §4.3, design/05 §2 |
| 69 | Menus, controls and the bot's chat address | Found in a review of the web app: menus float above the page (rendered in `<body>`, kept inside the window, bottom sheets on phones) instead of living inside scrolling columns; one look for form controls; editors grow with their text; dialogs fit a phone. The Matrix bot reports its own user id with the heartbeat and Core shows it in the pairing instructions, when it belongs to the instance's identity domain (design/07 §2, design/02) | WEB-N1, WEB-N4, WEB-12, BOT-1 |
| 70 | Notice on the share page | Removed: the public page no longer says that the content was shared by a Notekeeper user and has not been checked or endorsed. SEC-SHR-10 is withdrawn | SEC-SHR-10 removed, design/07 §7 |

## 14. Open questions

None at the moment. New questions will be added here as design starts.
