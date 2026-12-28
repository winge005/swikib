# Mobile incremental database update

## Status

Proposal / future feature. Not implemented yet.

## Goal

When only data changes, update the SQLite database on the Android device by
inserting/updating only the changed records instead of replacing the entire
`swiki.db`.

The current flows remain:

- **Export to mobile**: builds a complete mobile database in
  `export-mobile<timestamp>/swiki.db`.
- **Deploy to mobile**: builds/installs the APK and pushes the complete
  `swiki.db`.
- **Update mobile database**: pushes the latest complete `swiki.db` without
  rebuilding or reinstalling the APK.

This proposal adds a delta-based update flow on top of those.

## Why the current full database push is needed

- The Android app opens `swiki.db` read-only (`Db.java` uses
  `SQLiteDatabase.OPEN_READONLY`), so it cannot insert records itself.
- Mobile page IDs are generated with `AUTOINCREMENT` during every export and
  are not stable identifiers for matching rows on the phone.
- Android usually has no usable `sqlite3` CLI, so the server cannot easily run
  `INSERT` statements through `adb shell`.
- The mobile schema stores rendered HTML (`pages.content_html`) and images in a
  separate `images` table, while the local server database stores Markdown and
  raw blobs. A delta still needs to be produced by the mobile export code.

## Proposed architecture

### 1. Stable identifiers in the mobile schema

Add stable source identifiers to the mobile database, for example:

- `categories.source_id` (or keep category name as stable key)
- `pages.source_id` (remote/local page identifier)
- `pages.updated` already exists; use it for change detection
- `images.key` is already stable
- `meta` gets `last_batch_id` / `schema_version`

Example migration:

```sql
ALTER TABLE categories ADD COLUMN source_id TEXT;
ALTER TABLE pages ADD COLUMN source_id TEXT;
ALTER TABLE pages ADD COLUMN content_hash TEXT;
CREATE UNIQUE INDEX idx_pages_source_id ON pages(source_id);
CREATE UNIQUE INDEX idx_categories_source_id ON categories(source_id);
```

`source_id` should remain stable across exports even if the remote database
changes IDs; if remote IDs are not stable, use a deterministic key such as
`category + title` or persist the mapping.

### 2. Delta database format

Create a separate SQLite file, for example `swiki-delta.db`, containing only
changed data:

- `meta(key, value)` with `batch_id`, `base_batch_id`, `schema_version`
- `categories` with changed/inserted categories
- `pages` with changed/inserted pages and rendered HTML
- `images` with new/changed image blobs
- tombstones for deletions, e.g. `deleted_pages(source_id)`,
  `deleted_images(key)`, `deleted_categories(source_id)`

The delta can reuse the mobile schema plus deletion tables. Keep the complete
`swiki.db` export as a fallback and as the initial install.

### 3. Server-side change tracking

- Generate the mobile export as today.
- Compare the new export with the previously successfully deployed mobile
  database (or maintain a baseline snapshot).
- Build `swiki-delta.db` containing inserts, updates, and tombstones.
- Track deployment state on the server, or include `base_batch_id` so the app
  can reject a delta that does not match its current `last_batch_id`.
- Push the delta file to the app's private files directory, e.g.
  `/data/data/com.swiki.mobile/files/swiki-delta.db`.
- Restart the app after the push.
- Only advance the server's deployed baseline after the push succeeds.

If the delta cannot be applied safely, fall back to pushing the full
`swiki.db`.

### 4. Android app merge logic

The app must be changed once to support incremental updates:

- Open `swiki.db` writable, at least while applying a pending delta.
- On startup, check for a pending delta file.
- Verify `schema_version` and `base_batch_id` match the current database state.
- Apply the delta in a single SQLite transaction:
  - `INSERT OR REPLACE` / upsert categories and pages by `source_id`/`key`
  - insert or replace images by `key`
  - apply tombstones
  - update `meta.last_batch_id`
- Delete or mark the delta file as applied.
- Refresh the UI after merge.

Keep the merge idempotent so a failed or repeated deployment is safe.

### 5. Server handlers/UI

Possible additions:

- New endpoint such as `POST /swiki/update-mobile-db-delta` or an option on the
  existing update endpoint.
- New export output `swiki-delta.db`.
- Optional UI action **Update mobile database (delta only)**.
- Keep **Deploy to mobile** and **Update mobile database** as full-database
  fallbacks.

## Recommended implementation order

1. Add stable source IDs and `last_batch_id` to the mobile schema/export.
2. Update Android app to open writable and merge a delta in a transaction.
3. Generate `swiki-delta.db` by comparing complete exports.
4. Push delta files via `adb`, with fallback to the full database.
5. Add UI/help text and tests.

## Testing checklist

- New page inserted on phone.
- Updated page content replaced on phone.
- Deleted page removed (tombstone).
- New/changed/deleted image handled.
- Categories inserted/renamed/reordered.
- Re-applying the same delta is idempotent.
- Wrong `base_batch_id` rejected and full database fallback offered.
- App restart after merge shows updated data.
- Existing full database update still works.

## Notes

- If the Android app must remain unchanged, incremental updates are not
  possible because it cannot write to the database and has no import logic.
- Deleting/reordering records requires either tombstones/metadata or a full
  database replacement.
- Images are the largest part of the database; moving them to delta updates is
  where most of the transfer savings will come from.
