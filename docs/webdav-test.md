# Live WebDAV / Nextcloud rehearsal (sync targets 6 and 5)

The Go suite simulates server failures and runs an encrypted two-vault sync
against a local `golang.org/x/net/webdav` server. Run both sets of tests with
`go test ./internal/sync -run 'WebDAV|TestE2EE_ResourcePushPullRoundTrip'`.
Check your provider separately for redirects, ETags and conditional writes.

Run this rehearsal against a **disposable** folder before pointing the app at a
library you care about.

## 1. Prepare a folder

Use a WebDAV server you control (a Nextcloud instance is the common case) and
create a new, empty folder for the test, for example
`https://cloud.example.com/remote.php/dav/files/alice/Joplin-rehearsal`. The
folder must exist before the first sync; the app creates files and the
`locks/` and `.resource/` folders inside it, not the folder itself.

## 2. Configure a vault

```yaml
sync:
  target: 6            # 6 = WebDAV, 5 = Nextcloud
  webdav:
    url: "https://cloud.example.com/remote.php/dav/files/alice/Joplin-rehearsal"
    username: "${GOJOPLIN_WEBDAV_USERNAME}"
    password: "${GOJOPLIN_WEBDAV_PASSWORD}"
```

Keep the vault disposable too:

```sh
go build -o gojoplin .
GOJOPLIN_WEBDAV_USERNAME=alice GOJOPLIN_WEBDAV_PASSWORD=... \
  GOJOPLIN_DATA_DIR=/tmp/webdav-vault ./gojoplin sync --config rehearsal.yaml
```

## 3. Check the server side

1. **Plaintext round trip.** Add a notebook and a note in the vault, sync, and
   confirm the folder holds `<note-id>.md` with the body in the clear. A second
   empty vault with the same config must pull the note and show the same body.
2. **Attachments.** Add an image, sync, and confirm `.resource/<resource-id>`
   appears next to the `.md` metadata file.
3. **Encryption.** With a master password set, the pushed note must carry
   `encryption_applied: 1` and `info.json` must record the `e2ee` section.
   Neither the note nor the blob may contain plaintext.
4. **Locks.** During a long sync the folder holds `locks/1_3_joplin-lite-*.json`
   and it is gone when the pass ends. Two clients can hold SYNC locks at the
   same time. An active EXCLUSIVE lock must block both clients.
5. **ETags.** If the log says `WebDAV server returns no ETag`, the server does
   not support conditional lock writes; the app still locks, but with the same
   last-writer-wins rules as a local folder. Note it, do not call the run a
   failure on that line alone.
6. **Deletion.** Delete the note in one vault, sync, and confirm both the
   remote file and the other vault's copy are gone.

## 4. What a live run adds

* The exact PROPFIND shape and namespace prefix of your server.
* Whether `Last-Modified` has one-second or one-minute resolution (the engine
  re-reads a two-second window, so coarse timestamps only cost a re-check).
* Whether a large attachment survives a slow link inside the 120-second
  request budget.
* Nextcloud's own redirects, app passwords and Basic-auth policy.

Delete the rehearsal folder from the server when the run is finished. Nothing
in `qa/` depends on a live WebDAV server. Automated tests use only localhost.

## 5. Results of a local rehearsal (rclone serve webdav)

One full rehearsal ran against `rclone serve webdav` (v1.76.1, Windows) on a
folder on the same machine: two vaults, one notebook, two notes, a 25 MB
attachment, a delete, a conflicting edit, a repeated sync, a missing folder, an
empty folder, and the lock path. What that server did, which matters when you
pick another one:

* `MKCOL` on a folder that already exists answers `201`, not `405`. The backend
  accepts both.
* Files carry an `ETag`; collections do not.
* `If-Match` and `If-None-Match` are **ignored**: a `PUT` with a stale
  `If-Match` answers `201` and rewrites the file. The app still sends
  `If-None-Match: *` for a new lock and `If-Match` for a refresh or a delete,
  but this server cannot refuse a stale write. On such a server a lock only
  helps the clients that respect it. The app warns only when a server sends no
  `ETag` at all, so a server like this one cannot be detected from the client.
* `Last-Modified` has one-second resolution. The two-second overlap makes the
  newest items read again on each pass; the apply step drops them.
* A foreign EXCLUSIVE lock refuses the pass (`sync target has an active
  exclusive lock`). A stale SYNC lock file left behind does not block the next
  sync.
* rclone caches directory listings for five minutes by default, which hides
  files written outside rclone. Start it with `--dir-cache-time 100ms` when you
  also check the folder from a shell.
