package sync

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"strings"

	"github.com/lsj5031/joplin-lite/internal/e2ee"
	"github.com/lsj5031/joplin-lite/internal/models"
	"github.com/lsj5031/joplin-lite/internal/store"
)

// requireEncryptionKey refuses all pushes when encryption is required but its
// active key is unavailable. Never silently fall back to plaintext.
func requireEncryptionKey(db *store.DB, svc *e2ee.Service) error {
	active, err := db.GetActiveMasterKeyID()
	if err != nil {
		return err
	}
	enabled, err := db.GetSetting("sync.e2ee.enabled")
	if err != nil {
		return err
	}
	if (enabled == "true" || active != "") && (active == "" || svc == nil || !svc.HasMasterKey(active)) {
		return fmt.Errorf("sync refused: unlock the active encryption key before uploading")
	}
	return nil
}

// PushChanges uploads local changes, encrypting them when E2EE is configured.
// Metadata-only items checkpoint the uploaded revision. A save that happens
// during the PUT must still qualify for the next pass.
func PushChanges(backend SyncBackend, db *store.DB, e2eeSvc *e2ee.Service) error {
	if err := requireEncryptionKey(db, e2eeSvc); err != nil {
		return err
	}
	syncTarget := backend.SyncTarget()
	activeMasterKeyID, _ := db.GetActiveMasterKeyID()
	encryptBeforePush := e2eeSvc != nil && activeMasterKeyID != "" && e2eeSvc.HasMasterKey(activeMasterKeyID)

	var partial PartialPushError
	for _, group := range []struct {
		name string
		push func(SyncBackend, *store.DB, int, bool, *e2ee.Service, string) error
	}{
		{"notes", pushNotes}, {"folders", pushFolders}, {"tags", pushTags},
		{"note_tags", pushNoteTags}, {"resources", pushResources},
	} {
		partial.add(group.name, group.push(backend, db, syncTarget, encryptBeforePush, e2eeSvc, activeMasterKeyID))
	}
	partial.add("deletions", pushDeletes(backend, db, syncTarget))
	if len(partial.causes) != 0 {
		return &partial
	}
	return nil
}

// PartialPushError reports an incomplete pass. Successfully pushed items have
// already been checkpointed; every failure is available to errors.Is/As.
type PartialPushError struct {
	causes  []error
	summary []string
}

func (e *PartialPushError) add(group string, err error) {
	if err == nil {
		return
	}
	e.causes = append(e.causes, err)
	if batch, ok := err.(interface{ Unwrap() []error }); ok {
		failures := batch.Unwrap()
		e.summary = append(e.summary, fmt.Sprintf("%s (%d failed): %v", group, len(failures), failures[0]))
	} else {
		e.summary = append(e.summary, fmt.Sprintf("%s: %v", group, err))
	}
}

func (e *PartialPushError) Error() string {
	return "incomplete push; unsynced changes remain: " + strings.Join(e.summary, "; ")
}

func (e *PartialPushError) Unwrap() []error { return e.causes }

// itemPlain returns the plaintext bytes to push for an item and whether they
// are newly serialized (as opposed to the exact bytes that were pulled).
// Unchanged items are pushed back byte-for-byte from the raw store
// (losslessness by construction); changed items are re-serialized from the raw
// text so unknown metadata keys survive verbatim in their original positions.
func itemPlain(db *store.DB, id string, updatedTime int64, fields map[string]string, fresh string) ([]byte, bool) {
	raw, rawTime, ok, err := db.GetItemRaw(id)
	if err != nil || !ok {
		return []byte(fresh), true
	}
	if rawTime == updatedTime {
		// An untouched legacy note can take this shortcut after a target switch.
		// Repair only its missing separator, keeping all other bytes verbatim.
		if fields["type_"] == "1" {
			if pi, err := models.ParseItem(string(raw)); err == nil && pi.HasLegacyNoteHead() {
				pi.Head = pi.Title + "\n\n" + pi.Body
				return []byte(pi.Bytes()), true
			}
		}
		return raw, false
	}
	pi, perr := models.ParseItem(string(raw))
	if perr != nil {
		return []byte(fresh), true
	}
	return []byte(pi.SerializeWithOverrides(fields)), true
}

// envelopeMeta reduces a field map to Joplin's keep-keys set for an encrypted
// envelope (BaseItem.serializeForSync) plus the encryption fields. This is an
// intermediate object, not the wire schema: SerializeEncryptedEnvelope must
// still emit blank placeholders for every other schema metadata field.
func envelopeMeta(fields map[string]string, cipherText, masterKeyID string) map[string]string {
	keep := map[string]bool{
		"id": true, "note_id": true, "tag_id": true, "parent_id": true,
		"share_id": true, "updated_time": true, "deleted_time": true,
		"type_": true, "master_key_id": true,
	}
	out := make(map[string]string)
	for k, v := range fields {
		if keep[k] {
			out[k] = v
		}
	}
	out["encryption_applied"] = "1"
	out["encryption_cipher_text"] = cipherText
	out["master_key_id"] = masterKeyID
	return out
}

// itemOverrides returns the formatted field map for the merge path, including
// title/body so edits to the head section survive re-serialization.
func noteOverrides(n *models.Note) map[string]string {
	f := models.NoteFields(n)
	f["title"], f["body"] = n.TitleBody()
	return f
}

func folderOverrides(f *models.Folder) map[string]string {
	m := models.FolderFields(f)
	m["title"] = f.Title
	return m
}

func tagOverrides(t *models.Tag) map[string]string {
	m := models.TagFields(t)
	m["title"] = t.Title
	return m
}

func resourceOverrides(r *models.Resource) map[string]string {
	m := models.ResourceFields(r)
	m["title"] = r.Title
	return m
}

// storePushedRaw records the serialized plaintext after a successful push of
// newly serialized content, so later pushes of the unchanged item pass through
// these exact bytes.
func storePushedRaw(db *store.DB, id string, plain []byte, changed bool, updatedTime int64) {
	if !changed {
		return
	}
	if err := db.SaveItemRaw(id, plain, updatedTime); err != nil {
		slog.Error("failed to store raw item copy", "id", id, "error", err)
	}
}

func pushNotes(backend SyncBackend, db *store.DB, syncTarget int, encryptBeforePush bool, e2eeSvc *e2ee.Service, activeMasterKeyID string) error {
	// Find notes that have been modified locally but not synced
	rows, err := db.Query(`SELECT n.id FROM notes n
		LEFT JOIN sync_items si ON si.item_id = n.id AND si.sync_target = ?
		WHERE si.id IS NULL OR n.updated_time > si.sync_time`, syncTarget)
	if err != nil {
		return err
	}
	defer rows.Close()

	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return err
		}
		ids = append(ids, id)
	}

	if err := rows.Err(); err != nil {
		return err
	}
	return parallelEach(len(ids), pushConcurrency(backend, pushWorkers), func(i int) error {
		id := ids[i]
		note, err := db.GetNote(id)
		if err != nil {
			return err
		}
		if note == nil {
			return nil
		}

		plain, changed := itemPlain(db, id, note.UpdatedTime, noteOverrides(note), models.SerializeNote(note))
		content := serializeNoteForSync(note, plain, changed, db, encryptBeforePush, e2eeSvc, activeMasterKeyID)
		if content == nil {
			return fmt.Errorf("cannot serialize note %s for sync", id)
		}
		itemName := id + ".md"
		path := fmt.Sprintf("/api/items/root:/%s:/content", url.PathEscape(itemName))

		if err := backend.Put(path, content); err != nil {
			return fmt.Errorf("note %s: %w", id, err)
		}

		if err := db.UpsertSyncItemAt(id, models.TypeNote, syncTarget, note.UpdatedTime); err != nil {
			return err
		}
		slog.Debug("pushed note", "id", id, "title", note.Title)
		return nil
	})
}

func serializeNoteForSync(note *models.Note, plain []byte, changed bool, db *store.DB, encrypt bool, e2eeSvc *e2ee.Service, masterKeyID string) []byte {
	if encrypt && note.EncryptionApplied == 0 && e2eeSvc != nil && masterKeyID != "" {
		cipherText, err := e2eeSvc.EncryptString(masterKeyID, string(plain))
		if err != nil {
			slog.Error("failed to encrypt note for sync", "id", note.ID, "error", err)
			return nil
		}
		storePushedRaw(db, note.ID, plain, changed, note.UpdatedTime)
		return []byte(models.SerializeEncryptedEnvelope(envelopeMeta(models.NoteFields(note), cipherText, masterKeyID)))
	}
	storePushedRaw(db, note.ID, plain, changed, note.UpdatedTime)
	return plain
}

func pushFolders(backend SyncBackend, db *store.DB, syncTarget int, encryptBeforePush bool, e2eeSvc *e2ee.Service, activeMasterKeyID string) error {
	rows, err := db.Query(`SELECT f.id FROM folders f
		LEFT JOIN sync_items si ON si.item_id = f.id AND si.sync_target = ?
		WHERE si.id IS NULL OR f.updated_time > si.sync_time`, syncTarget)
	if err != nil {
		return err
	}
	defer rows.Close()

	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return err
		}
		ids = append(ids, id)
	}

	if err := rows.Err(); err != nil {
		return err
	}
	return parallelEach(len(ids), pushConcurrency(backend, pushWorkers), func(i int) error {
		id := ids[i]
		folder, err := db.GetFolder(id)
		if err != nil {
			return err
		}
		if folder == nil {
			return nil
		}

		plain, changed := itemPlain(db, id, folder.UpdatedTime, folderOverrides(folder), models.SerializeFolder(folder))
		content := serializeFolderForSync(folder, plain, changed, db, encryptBeforePush, e2eeSvc, activeMasterKeyID)
		if content == nil {
			return fmt.Errorf("cannot serialize folder %s for sync", id)
		}
		itemName := id + ".md"
		path := fmt.Sprintf("/api/items/root:/%s:/content", url.PathEscape(itemName))

		if err := backend.Put(path, content); err != nil {
			return fmt.Errorf("folder %s: %w", id, err)
		}

		if err := db.UpsertSyncItemAt(id, models.TypeFolder, syncTarget, folder.UpdatedTime); err != nil {
			return err
		}
		slog.Debug("pushed folder", "id", id, "title", folder.Title)
		return nil
	})
}

func serializeFolderForSync(folder *models.Folder, plain []byte, changed bool, db *store.DB, encrypt bool, e2eeSvc *e2ee.Service, masterKeyID string) []byte {
	if encrypt && folder.EncryptionApplied == 0 && e2eeSvc != nil && masterKeyID != "" {
		cipherText, err := e2eeSvc.EncryptString(masterKeyID, string(plain))
		if err != nil {
			slog.Error("failed to encrypt folder for sync", "id", folder.ID, "error", err)
			return nil
		}
		storePushedRaw(db, folder.ID, plain, changed, folder.UpdatedTime)
		return []byte(models.SerializeEncryptedEnvelope(envelopeMeta(models.FolderFields(folder), cipherText, masterKeyID)))
	}
	storePushedRaw(db, folder.ID, plain, changed, folder.UpdatedTime)
	return plain
}

func pushTags(backend SyncBackend, db *store.DB, syncTarget int, encryptBeforePush bool, e2eeSvc *e2ee.Service, activeMasterKeyID string) error {
	rows, err := db.Query(`SELECT t.id FROM tags t
		LEFT JOIN sync_items si ON si.item_id = t.id AND si.sync_target = ?
		WHERE si.id IS NULL OR t.updated_time > si.sync_time`, syncTarget)
	if err != nil {
		return err
	}
	defer rows.Close()

	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return err
		}
		ids = append(ids, id)
	}

	if err := rows.Err(); err != nil {
		return err
	}
	return parallelEach(len(ids), pushConcurrency(backend, pushWorkers), func(i int) error {
		id := ids[i]
		tag, err := db.GetTag(id)
		if err != nil {
			return err
		}
		if tag == nil {
			return nil
		}

		plain, changed := itemPlain(db, id, tag.UpdatedTime, tagOverrides(tag), models.SerializeTag(tag))
		content := serializeTagForSync(tag, plain, changed, db, encryptBeforePush, e2eeSvc, activeMasterKeyID)
		if content == nil {
			return fmt.Errorf("cannot serialize tag %s for sync", id)
		}
		itemName := id + ".md"
		path := fmt.Sprintf("/api/items/root:/%s:/content", url.PathEscape(itemName))

		if err := backend.Put(path, content); err != nil {
			return fmt.Errorf("tag %s: %w", id, err)
		}

		if err := db.UpsertSyncItemAt(id, models.TypeTag, syncTarget, tag.UpdatedTime); err != nil {
			return err
		}
		slog.Debug("pushed tag", "id", id, "title", tag.Title)
		return nil
	})
}

func serializeTagForSync(tag *models.Tag, plain []byte, changed bool, db *store.DB, encrypt bool, e2eeSvc *e2ee.Service, masterKeyID string) []byte {
	if encrypt && tag.EncryptionApplied == 0 && e2eeSvc != nil && masterKeyID != "" {
		cipherText, err := e2eeSvc.EncryptString(masterKeyID, string(plain))
		if err != nil {
			slog.Error("failed to encrypt tag for sync", "id", tag.ID, "error", err)
			return nil
		}
		storePushedRaw(db, tag.ID, plain, changed, tag.UpdatedTime)
		return []byte(models.SerializeEncryptedEnvelope(envelopeMeta(models.TagFields(tag), cipherText, masterKeyID)))
	}
	storePushedRaw(db, tag.ID, plain, changed, tag.UpdatedTime)
	return plain
}

func pushNoteTags(backend SyncBackend, db *store.DB, syncTarget int, encryptBeforePush bool, e2eeSvc *e2ee.Service, activeMasterKeyID string) error {
	rows, err := db.Query(`SELECT nt.id, nt.note_id, nt.tag_id, nt.created_time, nt.updated_time,
		nt.user_created_time, nt.user_updated_time, nt.encryption_cipher_text,
		nt.encryption_applied, nt.is_shared
		FROM note_tags nt
		LEFT JOIN sync_items si ON si.item_id = nt.id AND si.sync_target = ?
		WHERE si.id IS NULL OR nt.updated_time > si.sync_time`, syncTarget)
	if err != nil {
		return err
	}
	defer rows.Close()

	var noteTags []*models.NoteTag
	for rows.Next() {
		nt := &models.NoteTag{}
		if err := rows.Scan(&nt.ID, &nt.NoteID, &nt.TagID, &nt.CreatedTime, &nt.UpdatedTime,
			&nt.UserCreatedTime, &nt.UserUpdatedTime, &nt.EncryptionCipherText,
			&nt.EncryptionApplied, &nt.IsShared); err != nil {
			return err
		}
		noteTags = append(noteTags, nt)
	}

	if err := rows.Err(); err != nil {
		return err
	}
	return parallelEach(len(noteTags), pushConcurrency(backend, pushWorkers), func(i int) error {
		nt := noteTags[i]
		plain, changed := itemPlain(db, nt.ID, nt.UpdatedTime, models.NoteTagFields(nt), models.SerializeNoteTag(nt))
		content := serializeNoteTagForSync(nt, plain, changed, db, encryptBeforePush, e2eeSvc, activeMasterKeyID)
		if content == nil {
			return fmt.Errorf("cannot serialize note_tag %s for sync", nt.ID)
		}
		itemName := nt.ID + ".md"
		path := fmt.Sprintf("/api/items/root:/%s:/content", url.PathEscape(itemName))

		if err := backend.Put(path, content); err != nil {
			return fmt.Errorf("note_tag %s: %w", nt.ID, err)
		}

		if err := db.UpsertSyncItemAt(nt.ID, models.TypeNoteTag, syncTarget, nt.UpdatedTime); err != nil {
			return err
		}
		slog.Debug("pushed note_tag", "id", nt.ID)
		return nil
	})
}

func serializeResourceForSync(r *models.Resource, plain []byte, changed bool, db *store.DB, encrypt bool, e2eeSvc *e2ee.Service, masterKeyID string) []byte {
	if encrypt && r.EncryptionApplied == 0 && e2eeSvc != nil && masterKeyID != "" {
		cipherText, err := e2eeSvc.EncryptString(masterKeyID, string(plain))
		if err != nil {
			slog.Error("failed to encrypt resource for sync", "id", r.ID, "error", err)
			return nil
		}
		storePushedRaw(db, r.ID, plain, changed, r.UpdatedTime)
		return []byte(models.SerializeEncryptedEnvelope(envelopeMeta(models.ResourceFields(r), cipherText, masterKeyID)))
	}
	storePushedRaw(db, r.ID, plain, changed, r.UpdatedTime)
	return plain
}

func serializeNoteTagForSync(nt *models.NoteTag, plain []byte, changed bool, db *store.DB, encrypt bool, e2eeSvc *e2ee.Service, masterKeyID string) []byte {
	if encrypt && nt.EncryptionApplied == 0 && e2eeSvc != nil && masterKeyID != "" {
		cipherText, err := e2eeSvc.EncryptString(masterKeyID, string(plain))
		if err != nil {
			slog.Error("failed to encrypt note_tag", "id", nt.ID, "error", err)
			return nil
		}
		storePushedRaw(db, nt.ID, plain, changed, nt.UpdatedTime)
		return []byte(models.SerializeEncryptedEnvelope(envelopeMeta(models.NoteTagFields(nt), cipherText, masterKeyID)))
	}
	storePushedRaw(db, nt.ID, plain, changed, nt.UpdatedTime)
	return plain
}

func resourceUploadKey(target int, scope, id string) string {
	return fmt.Sprintf("sync.resourceUpload.%d.%s.%s", target, scope, id)
}

// A resource has two independent PUTs. Remember the exact wire data, since
// encrypted files use fresh randomness and a lost response can hide a commit.
type resourceUpload struct {
	Blob, Metadata string
	PendingBlob    string `json:",omitempty"`
}

func readResourceUpload(db *store.DB, key string) (resourceUpload, error) {
	var upload resourceUpload
	raw, err := db.GetSetting(key)
	if err == nil && raw != "" {
		err = json.Unmarshal([]byte(raw), &upload)
	}
	return upload, err
}

func (u resourceUpload) save(db *store.DB, key string) error {
	data, err := json.Marshal(u)
	if err != nil {
		return err
	}
	return db.SetSetting(key, string(data))
}

func resourceWireHash(data []byte) string {
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

func pushResources(backend SyncBackend, db *store.DB, syncTarget int, encryptBeforePush bool, e2eeSvc *e2ee.Service, activeMasterKeyID string) error {
	rows, err := db.Query(`SELECT r.id FROM resources r
		LEFT JOIN sync_items si ON si.item_id = r.id AND si.sync_target = ?
		WHERE si.id IS NULL OR r.updated_time > si.sync_time`, syncTarget)
	if err != nil {
		return err
	}
	defer rows.Close()

	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return err
		}
		ids = append(ids, id)
	}

	if err := rows.Err(); err != nil {
		return err
	}
	return parallelEach(len(ids), pushConcurrency(backend, resourcePushWorkers), func(i int) error {
		id := ids[i]
		resource, err := db.GetResource(id)
		if err != nil {
			return err
		}
		if resource == nil {
			return nil
		}

		blobData, readErr := os.ReadFile(db.GetResourceFile(id))
		metadataOnly := false
		if errors.Is(readErr, os.ErrNotExist) {
			// The clipper accepts JSON-only resources with no declared blob.
			// An existing target can also retain its unchanged, uncached blob.
			metadataOnly = resource.Size == 0 && resource.BlobUpdatedTime == 0 && resource.EncryptionBlobEncrypted == 0 && resource.EncryptionApplied == 0
			if !metadataOnly {
				si, err := db.GetSyncItem(id, syncTarget)
				if err != nil {
					return err
				}
				metadataOnly = si != nil && resource.BlobUpdatedTime <= si.SyncTime
			}
		}
		if readErr != nil && !metadataOnly {
			return fmt.Errorf("cannot read resource %s blob: %w", id, readErr)
		}

		// With E2EE the blob pushed below is FileV1-encrypted, and the item
		// plaintext must say so (encryption_blob_encrypted = 1) — that flag is
		// how the pulling client knows the blob needs decrypting. The local
		// record keeps 0: the on-disk blob stays plaintext (plaintext at rest).
		encrypt := encryptBeforePush && resource.EncryptionApplied == 0 && e2eeSvc != nil && activeMasterKeyID != ""
		pushRes := resource
		if encrypt && (!metadataOnly || resource.Size != 0 || resource.BlobUpdatedTime != 0) {
			r := *resource
			r.EncryptionBlobEncrypted = 1
			pushRes = &r
		}

		// Push metadata (raw-passthrough like other items)
		plain, changed := itemPlain(db, id, resource.UpdatedTime, resourceOverrides(pushRes), models.SerializeResource(pushRes))
		content := serializeResourceForSync(resource, plain, changed, db, encrypt, e2eeSvc, activeMasterKeyID)
		if content == nil {
			return fmt.Errorf("cannot serialize resource %s for sync", id)
		}
		itemName := id + ".md"
		path := fmt.Sprintf("/api/items/root:/%s:/content", url.PathEscape(itemName))

		// Publish metadata only once its referenced blob is available.
		key := resourceUploadKey(syncTarget, deleteScope(backend), id)
		upload, err := readResourceUpload(db, key)
		if err != nil {
			return err
		}
		if !metadataOnly {
			if encrypt {
				cipherText, err := e2eeSvc.EncryptFile(activeMasterKeyID, blobData)
				if err != nil {
					return fmt.Errorf("cannot encrypt resource %s blob: %w", id, err)
				}
				blobData = []byte(cipherText)
			}
			blobItemName := ".resource/" + id
			blobAPIPath := fmt.Sprintf("/api/items/root:/%s:/content", url.PathEscape(blobItemName))
			// Until the PUT is confirmed, either the previous blob or this
			// one can be returned on the next pull.
			upload.PendingBlob = resourceWireHash(blobData)
			if err := upload.save(db, key); err != nil {
				return fmt.Errorf("record pending resource %s blob: %w", id, err)
			}
			if err := backend.Put(blobAPIPath, blobData); err != nil {
				return fmt.Errorf("resource %s blob: %w", id, err)
			}
			upload.Blob, upload.PendingBlob = upload.PendingBlob, ""
		}
		upload.Metadata = resourceWireHash(content)
		if err := upload.save(db, key); err != nil {
			return fmt.Errorf("record pending resource %s metadata: %w", id, err)
		}

		if err := backend.Put(path, content); err != nil {
			return fmt.Errorf("resource %s metadata: %w", id, err)
		}

		// A save during either PUT must remain pending.
		if err := db.UpsertSyncItemAt(id, models.TypeResource, syncTarget, resource.UpdatedTime); err != nil {
			return err
		}
		slog.Debug("pushed resource", "id", id)
		return nil
	})
}

func deleteInScope(backend SyncBackend, path, scope string) error {
	if b, ok := backend.(interface{ deleteInScope(string, string) error }); ok {
		return b.deleteInScope(path, scope)
	}
	return backend.Delete(path)
}

func pushDeletes(backend SyncBackend, db *store.DB, syncTarget int) error {
	scope := deleteScope(backend)
	deleted, err := db.PushableDeletedItems(syncTarget, scope)
	if err != nil {
		return err
	}

	for _, item := range deleted {
		if item.ItemType == models.TypeResource {
			blobItemName := ".resource/" + item.ItemID
			blobPath := fmt.Sprintf("/api/items/root:/%s:/content", url.PathEscape(blobItemName))
			if err := deleteInScope(backend, blobPath, scope); err != nil {
				return fmt.Errorf("cannot delete remote resource blob %s: %w", item.ItemID, err)
			}
		}

		itemName := item.ItemID + ".md"
		path := fmt.Sprintf("/api/items/root:/%s:/content", url.PathEscape(itemName))

		if err := deleteInScope(backend, path, scope); err != nil {
			return fmt.Errorf("cannot delete remote item %s: %w", item.ItemID, err)
		}

		if err := db.RemoveDeletedItem(item.ID); err != nil {
			return err
		}
		_ = db.DeleteItemRaw(item.ItemID)
		slog.Debug("deleted remote item", "id", item.ItemID)
	}
	return nil
}
