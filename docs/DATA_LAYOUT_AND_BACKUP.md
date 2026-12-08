# Data Layout and Backup Contract

This page describes where Raven keeps mail and what a backup must copy to restore it. OpenGovMail's backups depend on it. If you change anything described here, update this page in the same pull request and tell the OpenGovMail maintainers, or backups may silently stop being restorable.

Raven keeps mail in two places:

- **SQLite databases** in the data directory: mailboxes, messages, headers, small message parts, and the index of stored attachments.
- **An S3-compatible bucket** (optional): the content of large message parts and attachments.

## Data directory

Both services (`imap-server` and `raven-delivery`) take the directory from the `-db` flag, which defaults to `/app/data/databases`. The Docker images pass `DB_PATH` to it. The flag always overrides `database.path` in `delivery.yaml`. Both services must use the same directory.

```text
/app/data/databases/
├── shared.db                          # attachment index, shared by all mailboxes
├── user_alice@example.com.db          # one database per user mailbox
├── user_bob@mail.example.com.db
└── role_admin@example.com.db          # one database per role mailbox
```

| File | Created when | Holds |
|---|---|---|
| `shared.db` | A service starts | The `blobs` table: one row per distinct stored part, shared by all mailboxes. See [Blobs](#blobs). |
| `user_<email>.db` | The first message is delivered to the user, or the user first logs in | Everything for one user's mailbox. See [Mailbox databases](#mailbox-databases). |
| `role_<role>@<domain>.db` | The first message is delivered to a role address, such as `admin@example.com`, or someone first logs in to that role mailbox | The same tables as a user database, for a mailbox shared by everyone with that role. |

File naming:

- **User mailboxes:** `user_` + the email address + `.db`. Raven lowercases the domain and keeps the local part as given, so `Alice@Example.COM` is stored in `user_Alice@example.com.db`.
- **Role mailboxes:** `role_` + the role name + `@` + the domain + `.db`. The role name and domain are lowercased. There is no `user_` prefix.
- **Extra files:** a database may have `-journal`, `-wal` or `-shm` files next to it while Raven runs. A `-wal` file holds committed data that may not be in the `.db` file yet. See [How to copy a database](#how-to-copy-a-database).

Every database file in the directory belongs to the backup. Don't copy a chosen subset. Raven creates mailbox databases on demand, so a new one can appear at any time.

### Mailbox databases

Each user and role mailbox database has these tables:

| Table | Holds |
|---|---|
| `mailboxes` | Folders, with their UID validity and next UID |
| `messages` | One row per message: subject, date, size, threading fields |
| `message_mailbox` | Which folder each message is in, with its UID and flags |
| `message_headers` | Every header of every message, in order |
| `addresses` | From, To, Cc and other addresses of each message |
| `message_parts` | The MIME structure of each message. A small part keeps its content in `text_content`. A large part or attachment has `blob_id` set instead, pointing to a row in `shared.db`. |
| `subscriptions` | Subscribed folders |
| `aliases`, `deliveries`, `outbound_queue` | Alias and delivery bookkeeping |

`message_parts.blob_id` is the **`id` of a row in `shared.db`'s `blobs` table**. SQLite can't enforce a foreign key across two files, so a mailbox database is only complete together with a `shared.db` that has those rows.

### Blobs

When Raven stores a message, through LMTP delivery or IMAP `APPEND`, it moves a part out of the mailbox database if the part is larger than 1024 bytes or has a file name. The part's content then goes to one of two places:

| `blobs.storage_type` | Content is in | When |
|---|---|---|
| `s3` | The bucket, under `blobs/<s3_blob_id>`. The row only points to it. | `blob_storage.enabled` is true and the upload succeeded |
| `local` | `blobs.content`, inside `shared.db` | Blob storage is disabled, **or the upload to the bucket failed** |

So `shared.db` can hold attachment content even when the bucket is in use.

Columns of `blobs`:

| Column | Meaning |
|---|---|
| `id` | What `message_parts.blob_id` refers to |
| `sha256_hash` | SHA-256 of the part's **decoded** content (base64 or quoted-printable removed). Used to store identical content once. Unique. |
| `s3_blob_id` | The bucket key without the `blobs/` prefix. This is the link from a row to its object. |
| `content` | The part's text for `local` rows |
| `reference_count` | How many parts use the row |
| `size_bytes`, `storage_type`, `created_at` | As named |

## Attachment store (S3 bucket)

The bucket is set by `blob_storage.bucket` in `raven.yaml` and `delivery.yaml`. Both services must use the same bucket.

- **Key:** `blobs/<sha256>`, where `<sha256>` is the hex SHA-256 of the part's text **as it appears in the message**, still encoded. It is not the same value as `blobs.sha256_hash`, which hashes the decoded content. Use `blobs.s3_blob_id` to find a row's object.
- **Content-addressed:** an object's key is derived from its content, so an object never changes once written.
- **Deduplicated:** Raven uploads a key only if it isn't already in the bucket, and the `blobs` table stores identical decoded content once across all mailboxes. One object can therefore serve many messages in many mailboxes.
- **Unreferenced objects are possible:** for example, when an upload succeeds but writing the `blobs` row fails. They are harmless, and nothing in Raven reads them.

## Backup contract

### What Raven guarantees today

1. **Raven never deletes blobs.** Nothing removes rows from `blobs` or objects from the bucket. Expunging a message leaves its blob in place.
2. **Writes go in one order:** the object to the bucket, then the row to `shared.db`, then the part to the mailbox database. A reference is never written before the thing it refers to.

Together these mean that anything one copy refers to exists in every copy taken later.

### How to take a consistent backup

Copy in the reverse order of writing:

1. **Every mailbox database** (`user_*.db` and `role_*.db`).
2. **`shared.db`.**
3. **The bucket.**

Each step's copy is then a superset of what the previous step refers to. Every `blob_id` in a mailbox copy exists in the `shared.db` copy, and every `s3_blob_id` in the `shared.db` copy exists in the bucket copy.

The reverse order is not safe. If `shared.db` is copied before the mailbox databases, a message delivered in between can be restored with a `blob_id` that the restored `shared.db` doesn't have. Its attachment is then lost.

A restored `shared.db` may have `reference_count` values higher than the restored mailboxes need, and the restored bucket may hold objects that nothing refers to. Both are harmless while Raven never deletes blobs.

### How to copy a database

Copy each database with the SQLite online backup API, for example the `sqlite3` shell's `.backup` command or `VACUUM INTO`. It produces a consistent copy while Raven keeps running.

Don't copy a live `.db` file with `cp`, `rsync` or a volume snapshot. A copy taken during a write can be corrupt, and in WAL mode the file alone misses recent commits held in its `-wal` file. If you must copy files, stop Raven first, or copy each `.db` file together with its `-wal` file in one filesystem snapshot.

### Rules for future blob clean-up

Any change that deletes blob rows or bucket objects breaks guarantee 1 and must:

- **Keep every blob that a restorable backup can refer to.** A database backup from N days ago can refer to a blob that has since become unused. For example, only delete a blob after it has been unused for longer than the longest backup retention period.
- **Keep the write order** of guarantee 2.
- **Update this page and the backup procedure** in OpenGovMail in the same change.

The same applies to any change to the file names, the directory layout, the bucket key format, or which database holds which data.

## Encryption at rest (#207)

Raven doesn't encrypt its databases yet. [#207](https://github.com/OpenGovMail/raven/issues/207) plans to add SQLite encryption. Once it is in place:

- **A backup is useless without its key.** Back up the key separately from the data, through a secret manager or another channel. Never store it in the same backup set: whoever gets that set would get both the data and the key.
- **Keep old keys** for as long as any backup made with them is kept. If the key is rotated, a backup made before the rotation still needs the old key.
- **The online backup copies stay encrypted.** They need the same key to restore. Test a restore with the key from the secret store, not from the running server.

Database encryption doesn't cover the bucket. Encrypt the bucket separately, for example with the object store's server-side encryption, and back up its keys under the same rules.
