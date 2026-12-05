package models

import (
	"math"
	"strconv"
	"strings"
	"time"
)

// TitleBody moves extra title lines into the body, where the sync format
// can represent them. Keep intervening blank lines and the original body.
func (n *Note) TitleBody() (string, string) {
	if !strings.ContainsAny(n.Title, "\r\n") {
		return n.Title, n.Body
	}
	title := strings.ReplaceAll(strings.ReplaceAll(n.Title, "\r\n", "\n"), "\r", "\n")
	first, rest, _ := strings.Cut(title, "\n")
	if rest == "" {
		return first, n.Body
	}
	if n.Body != "" {
		rest += "\n\n" + n.Body
	}
	return first, rest
}

// SerializeNote converts a Note to Joplin's text format for sync.
// Layout follows Joplin's BaseItem.serialize: title, body (only when
// non-empty) and the metadata block joined by blank lines.
func SerializeNote(n *Note) string {
	var b strings.Builder
	title, body := n.TitleBody()
	b.WriteString(title)
	if body != "" {
		b.WriteString("\n\n")
		b.WriteString(body)
	}
	b.WriteString("\n\n")
	writeMetadata(&b, NoteFields(n))
	return b.String()
}

// NoteFields returns a Note's metadata fields formatted per Joplin's
// serialize_format rules.
func NoteFields(n *Note) map[string]string {
	return map[string]string{
		"id":                     n.ID,
		"parent_id":              n.ParentID,
		"created_time":           fmtTime(n.CreatedTime),
		"updated_time":           fmtTime(n.UpdatedTime),
		"is_conflict":            strconv.Itoa(n.IsConflict),
		"latitude":               fmtFloat(n.Latitude, 8),
		"longitude":              fmtFloat(n.Longitude, 8),
		"altitude":               fmtFloat(n.Altitude, 4),
		"author":                 n.Author,
		"source_url":             n.SourceURL,
		"is_todo":                strconv.Itoa(n.IsTodo),
		"todo_due":               fmtMs(n.TodoDue),
		"todo_completed":         fmtMs(n.TodoCompleted),
		"source":                 n.Source,
		"source_application":     n.SourceApplication,
		"application_data":       n.ApplicationData,
		"order":                  fmtOrder(n.Order),
		"user_created_time":      fmtTime(n.UserCreatedTime),
		"user_updated_time":      fmtTime(n.UserUpdatedTime),
		"encryption_cipher_text": n.EncryptionCipherText,
		"encryption_applied":     strconv.Itoa(n.EncryptionApplied),
		"markup_language":        strconv.Itoa(n.MarkupLanguage),
		"is_shared":              strconv.Itoa(n.IsShared),
		"share_id":               n.ShareID,
		"conflict_original_id":   n.ConflictOriginalID,
		"master_key_id":          n.MasterKeyID,
		"user_data":              n.UserData,
		"deleted_time":           fmtMs(n.DeletedTime),
		"type_":                  strconv.Itoa(TypeNote),
	}
}

// SerializeFolder converts a Folder to Joplin's text format.
func SerializeFolder(f *Folder) string {
	var b strings.Builder
	b.WriteString(f.Title)
	b.WriteString("\n\n")
	writeMetadata(&b, FolderFields(f))
	return b.String()
}

// FolderFields returns a Folder's metadata fields formatted per Joplin's rules.
func FolderFields(f *Folder) map[string]string {
	return map[string]string{
		"id":                     f.ID,
		"created_time":           fmtTime(f.CreatedTime),
		"updated_time":           fmtTime(f.UpdatedTime),
		"user_created_time":      fmtTime(f.UserCreatedTime),
		"user_updated_time":      fmtTime(f.UserUpdatedTime),
		"encryption_cipher_text": f.EncryptionCipherText,
		"encryption_applied":     strconv.Itoa(f.EncryptionApplied),
		"parent_id":              f.ParentID,
		"is_shared":              strconv.Itoa(f.IsShared),
		"share_id":               f.ShareID,
		"master_key_id":          f.MasterKeyID,
		"icon":                   f.Icon,
		"user_data":              f.UserData,
		"deleted_time":           fmtMs(f.DeletedTime),
		"type_":                  strconv.Itoa(TypeFolder),
	}
}

// SerializeTag converts a Tag to Joplin's text format.
func SerializeTag(t *Tag) string {
	var b strings.Builder
	b.WriteString(t.Title)
	b.WriteString("\n\n")
	writeMetadata(&b, TagFields(t))
	return b.String()
}

// TagFields returns a Tag's metadata fields formatted per Joplin's rules.
func TagFields(t *Tag) map[string]string {
	return map[string]string{
		"id":                     t.ID,
		"created_time":           fmtTime(t.CreatedTime),
		"updated_time":           fmtTime(t.UpdatedTime),
		"user_created_time":      fmtTime(t.UserCreatedTime),
		"user_updated_time":      fmtTime(t.UserUpdatedTime),
		"encryption_cipher_text": t.EncryptionCipherText,
		"encryption_applied":     strconv.Itoa(t.EncryptionApplied),
		"is_shared":              strconv.Itoa(t.IsShared),
		"parent_id":              t.ParentID,
		"user_data":              t.UserData,
		"type_":                  strconv.Itoa(TypeTag),
	}
}

// SerializeNoteTag converts a NoteTag to Joplin's text format (metadata only).
func SerializeNoteTag(nt *NoteTag) string {
	var b strings.Builder
	writeMetadata(&b, NoteTagFields(nt))
	return b.String()
}

// NoteTagFields returns a NoteTag's metadata fields formatted per Joplin's rules.
func NoteTagFields(nt *NoteTag) map[string]string {
	return map[string]string{
		"id":                     nt.ID,
		"note_id":                nt.NoteID,
		"tag_id":                 nt.TagID,
		"created_time":           fmtTime(nt.CreatedTime),
		"updated_time":           fmtTime(nt.UpdatedTime),
		"user_created_time":      fmtTime(nt.UserCreatedTime),
		"user_updated_time":      fmtTime(nt.UserUpdatedTime),
		"encryption_cipher_text": nt.EncryptionCipherText,
		"encryption_applied":     strconv.Itoa(nt.EncryptionApplied),
		"is_shared":              strconv.Itoa(nt.IsShared),
		"type_":                  strconv.Itoa(TypeNoteTag),
	}
}

// SerializeResource converts a Resource to Joplin's text format (metadata only).
func SerializeResource(r *Resource) string {
	var b strings.Builder
	b.WriteString(r.Title)
	b.WriteString("\n\n")
	writeMetadata(&b, ResourceFields(r))
	return b.String()
}

// ResourceFields returns a Resource's metadata fields formatted per Joplin's rules.
func ResourceFields(r *Resource) map[string]string {
	return map[string]string{
		"id":                        r.ID,
		"mime":                      r.Mime,
		"filename":                  r.Filename,
		"created_time":              fmtTime(r.CreatedTime),
		"updated_time":              fmtTime(r.UpdatedTime),
		"user_created_time":         fmtTime(r.UserCreatedTime),
		"user_updated_time":         fmtTime(r.UserUpdatedTime),
		"file_extension":            r.FileExtension,
		"encryption_cipher_text":    r.EncryptionCipherText,
		"encryption_applied":        strconv.Itoa(r.EncryptionApplied),
		"encryption_blob_encrypted": strconv.Itoa(r.EncryptionBlobEncrypted),
		"size":                      strconv.FormatInt(r.Size, 10),
		"is_shared":                 strconv.Itoa(r.IsShared),
		"share_id":                  r.ShareID,
		"master_key_id":             r.MasterKeyID,
		"user_data":                 r.UserData,
		"blob_updated_time":         fmtMs(r.BlobUpdatedTime),
		"type_":                     strconv.Itoa(TypeResource),
	}
}

// Earlier Lite versions wrote multiline note titles verbatim. If line two
// contains text, it belongs in the body and must survive the next edit.
func bodyLines(itemType int, head []string) []string {
	if len(head) < 2 {
		return nil
	}
	if itemType == TypeNote && head[1] != "" {
		return head[1:]
	}
	return head[2:]
}

// Deserialize parses Joplin's text format and returns the item type and a map of fields.
func Deserialize(content string) (int, map[string]string) {
	fields := make(map[string]string)

	// Skip trailing line breaks and blank lines while retaining spaces on
	// the last metadata line.
	end := len(strings.TrimRight(content, "\n\r "))
	if lineEnd := strings.IndexAny(content[end:], "\n\r"); lineEnd >= 0 {
		content = content[:end+lineEnd]
	}

	// Find the metadata section: last block of "key: value" lines
	lines := strings.Split(content, "\n")

	// Find where metadata starts by scanning from the end
	metaStart := len(lines)
	for i := len(lines) - 1; i >= 0; i-- {
		line := lines[i]
		if line == "" {
			break
		}
		if idx := strings.Index(line, ": "); idx > 0 {
			metaStart = i
		} else {
			break
		}
	}

	// Parse metadata
	for i := metaStart; i < len(lines); i++ {
		line := lines[i]
		if idx := strings.Index(line, ": "); idx > 0 {
			key := line[:idx]
			value := line[idx+2:]
			if key == "type_" && i == len(lines)-1 {
				value = strings.TrimRight(value, " ")
			}
			fields[key] = unescapeMetaValue(key, value)
		}
	}

	// Get type
	itemType := 0
	if t, ok := fields["type_"]; ok {
		itemType, _ = strconv.Atoi(t)
	}

	// Extract title and body
	if metaStart > 0 {
		// Title is the first line
		fields["title"] = lines[0]

		// Body is everything between title and metadata, trimmed
		if metaStart > 2 {
			fields["body"] = strings.Join(bodyLines(itemType, lines[:metaStart-1]), "\n")
		}
	}

	return itemType, fields
}

// DeserializeNote parses text content into a Note.
func DeserializeNote(content string) *Note {
	_, fields := Deserialize(content)
	n := &Note{}
	n.ID = fields["id"]
	n.ParentID = fields["parent_id"]
	n.Title = fields["title"]
	n.Body = fields["body"]
	n.CreatedTime = parseTime(fields["created_time"])
	n.UpdatedTime = parseTime(fields["updated_time"])
	n.IsConflict = parseInt(fields["is_conflict"])
	n.Latitude, _ = strconv.ParseFloat(fields["latitude"], 64)
	n.Longitude, _ = strconv.ParseFloat(fields["longitude"], 64)
	n.Altitude, _ = strconv.ParseFloat(fields["altitude"], 64)
	n.Author = fields["author"]
	n.SourceURL = fields["source_url"]
	n.IsTodo = parseInt(fields["is_todo"])
	n.TodoDue = parseTime(fields["todo_due"])
	n.TodoCompleted = parseTime(fields["todo_completed"])
	n.Source = fields["source"]
	n.SourceApplication = fields["source_application"]
	n.ApplicationData = fields["application_data"]
	n.Order, _ = strconv.ParseFloat(fields["order"], 64)
	n.UserCreatedTime = parseTime(fields["user_created_time"])
	n.UserUpdatedTime = parseTime(fields["user_updated_time"])
	n.EncryptionCipherText = fields["encryption_cipher_text"]
	n.EncryptionApplied = parseInt(fields["encryption_applied"])
	n.MarkupLanguage = parseInt(fields["markup_language"])
	n.IsShared = parseInt(fields["is_shared"])
	n.ShareID = fields["share_id"]
	n.ConflictOriginalID = fields["conflict_original_id"]
	n.MasterKeyID = fields["master_key_id"]
	n.UserData = fields["user_data"]
	n.DeletedTime = parseTime(fields["deleted_time"])
	return n
}

// DeserializeFolder parses text content into a Folder.
func DeserializeFolder(content string) *Folder {
	_, fields := Deserialize(content)
	f := &Folder{}
	f.ID = fields["id"]
	f.Title = fields["title"]
	f.CreatedTime = parseTime(fields["created_time"])
	f.UpdatedTime = parseTime(fields["updated_time"])
	f.UserCreatedTime = parseTime(fields["user_created_time"])
	f.UserUpdatedTime = parseTime(fields["user_updated_time"])
	f.EncryptionCipherText = fields["encryption_cipher_text"]
	f.EncryptionApplied = parseInt(fields["encryption_applied"])
	f.ParentID = fields["parent_id"]
	f.IsShared = parseInt(fields["is_shared"])
	f.ShareID = fields["share_id"]
	f.MasterKeyID = fields["master_key_id"]
	f.Icon = fields["icon"]
	f.UserData = fields["user_data"]
	f.DeletedTime = parseTime(fields["deleted_time"])
	return f
}

// DeserializeTag parses text content into a Tag.
func DeserializeTag(content string) *Tag {
	_, fields := Deserialize(content)
	t := &Tag{}
	t.ID = fields["id"]
	t.Title = fields["title"]
	t.CreatedTime = parseTime(fields["created_time"])
	t.UpdatedTime = parseTime(fields["updated_time"])
	t.UserCreatedTime = parseTime(fields["user_created_time"])
	t.UserUpdatedTime = parseTime(fields["user_updated_time"])
	t.EncryptionCipherText = fields["encryption_cipher_text"]
	t.EncryptionApplied = parseInt(fields["encryption_applied"])
	t.IsShared = parseInt(fields["is_shared"])
	t.ParentID = fields["parent_id"]
	t.UserData = fields["user_data"]
	return t
}

// DeserializeNoteTag parses text content into a NoteTag.
func DeserializeNoteTag(content string) *NoteTag {
	_, fields := Deserialize(content)
	nt := &NoteTag{}
	nt.ID = fields["id"]
	nt.NoteID = fields["note_id"]
	nt.TagID = fields["tag_id"]
	nt.CreatedTime = parseTime(fields["created_time"])
	nt.UpdatedTime = parseTime(fields["updated_time"])
	nt.UserCreatedTime = parseTime(fields["user_created_time"])
	nt.UserUpdatedTime = parseTime(fields["user_updated_time"])
	nt.EncryptionCipherText = fields["encryption_cipher_text"]
	nt.EncryptionApplied = parseInt(fields["encryption_applied"])
	nt.IsShared = parseInt(fields["is_shared"])
	return nt
}

// DeserializeResource parses text content into a Resource.
func DeserializeResource(content string) *Resource {
	_, fields := Deserialize(content)
	r := &Resource{}
	r.ID = fields["id"]
	r.Title = fields["title"]
	r.Mime = fields["mime"]
	r.Filename = fields["filename"]
	r.CreatedTime = parseTime(fields["created_time"])
	r.UpdatedTime = parseTime(fields["updated_time"])
	r.UserCreatedTime = parseTime(fields["user_created_time"])
	r.UserUpdatedTime = parseTime(fields["user_updated_time"])
	r.FileExtension = fields["file_extension"]
	r.EncryptionCipherText = fields["encryption_cipher_text"]
	r.EncryptionApplied = parseInt(fields["encryption_applied"])
	r.EncryptionBlobEncrypted = parseInt(fields["encryption_blob_encrypted"])
	r.Size = parseInt64(fields["size"])
	r.IsShared = parseInt(fields["is_shared"])
	r.ShareID = fields["share_id"]
	r.MasterKeyID = fields["master_key_id"]
	r.UserData = fields["user_data"]
	r.BlobUpdatedTime = parseTime(fields["blob_updated_time"])
	return r
}

// SerializeEncryptedEnvelope writes the reduced item through the full schema,
// just as BaseItem.serializeForSync -> ItemClass.serialize does. Absent values
// are blank, not omitted: the official importer converts blank numbers to zero.
// Never fill these placeholders from plaintext item fields.
func SerializeEncryptedEnvelope(meta map[string]string) string {
	keys, ok := encryptedSchema[parseInt(meta["type_"])]
	if ok {
		lines := make([]string, 0, len(keys)+1)
		for _, key := range keys {
			if key == "title" || key == "body" {
				continue
			}
			lines = append(lines, key+": "+escapeMetaValue(key, meta[key]))
		}
		lines = append(lines, "type_: "+meta["type_"])
		return strings.Join(lines, "\n")
	}
	// Other item types are not produced encrypted by Lite.
	var b strings.Builder
	writeMetadata(&b, meta)
	return b.String()
}

// SerializeMasterKey converts a MasterKey to Joplin's text format (metadata only).
func SerializeMasterKey(mk *MasterKey) string {
	var b strings.Builder
	writeMetadata(&b, MasterKeyFields(mk))
	return b.String()
}

// MasterKeyFields returns a MasterKey's metadata fields formatted per Joplin's rules.
func MasterKeyFields(mk *MasterKey) map[string]string {
	return map[string]string{
		"id":                 mk.ID,
		"created_time":       fmtTime(mk.CreatedTime),
		"updated_time":       fmtTime(mk.UpdatedTime),
		"source_application": mk.SourceApplication,
		"encryption_method":  strconv.Itoa(mk.EncryptionMethod),
		"checksum":           mk.Checksum,
		"content":            mk.Content,
		"type_":              strconv.Itoa(TypeMasterKey),
	}
}

// DeserializeMasterKey parses text content into a MasterKey.
func DeserializeMasterKey(content string) *MasterKey {
	_, fields := Deserialize(content)
	mk := &MasterKey{}
	mk.ID = fields["id"]
	mk.CreatedTime = parseTime(fields["created_time"])
	mk.UpdatedTime = parseTime(fields["updated_time"])
	mk.SourceApplication = fields["source_application"]
	mk.EncryptionMethod = parseInt(fields["encryption_method"])
	mk.Checksum = fields["checksum"]
	mk.Content = fields["content"]
	return mk
}

// metadataKeyOrder for serialization. Mirrors Joplin's field order for the
// fields our models carry; note that Joplin's Note also writes is_locked and
// extracted_resource_ids, which our models don't have — those survive sync
// through the raw-passthrough / RawItem unknown-key preservation instead.
var metadataKeyOrder = []string{
	"id", "parent_id", "note_id", "tag_id",
	"created_time", "updated_time",
	"is_conflict", "latitude", "longitude", "altitude",
	"author", "source_url", "is_todo", "todo_due", "todo_completed",
	"source", "source_application", "application_data", "order",
	"user_created_time", "user_updated_time",
	"encryption_cipher_text", "encryption_applied",
	"markup_language", "is_shared", "share_id", "conflict_original_id",
	"master_key_id", "icon", "user_data", "deleted_time",
	"mime", "filename", "file_extension",
	"encryption_blob_encrypted", "size", "blob_updated_time",
	"encryption_method", "checksum", "content",
	"type_",
}

// escapeMetaValue escapes a metadata value exactly as Joplin's
// serialize_format does: only literal \n / \r sequences and real newlines are
// escaped; a bare backslash is left alone. Private keys (trailing "_", such as
// type_) are emitted raw.
func escapeMetaValue(key, val string) string {
	if strings.HasSuffix(key, "_") {
		return val
	}
	val = strings.ReplaceAll(val, "\\n", "\\\\n")
	val = strings.ReplaceAll(val, "\\r", "\\\\r")
	val = strings.ReplaceAll(val, "\n", "\\n")
	val = strings.ReplaceAll(val, "\r", "\\r")
	return val
}

// unescapeMetaValue reverses Joplin's unserialize_format escaping (the same
// four-replacement chain Joplin applies, in order).
func unescapeMetaValue(key, val string) string {
	if strings.HasSuffix(key, "_") {
		return val
	}
	val = strings.ReplaceAll(val, "\\n", "\n")
	val = strings.ReplaceAll(val, "\\r", "\r")
	val = strings.ReplaceAll(val, "\\\n", "\\n")
	val = strings.ReplaceAll(val, "\\\r", "\\r")
	return val
}

func writeMetadata(b *strings.Builder, meta map[string]string) {
	var lines []string
	for _, key := range metadataKeyOrder {
		if val, ok := meta[key]; ok {
			lines = append(lines, key+": "+escapeMetaValue(key, val))
		}
	}
	if len(lines) > 0 {
		b.WriteString(strings.Join(lines, "\n"))
	}
}

func fmtTime(t int64) string {
	return FmtTimeForSync(t)
}

// FmtTimeForSync formats a timestamp the way Joplin serializes the five ISO
// fields (created_time, updated_time, sync_time, user_created_time,
// user_updated_time): ISO 8601 UTC with milliseconds, empty when zero.
func FmtTimeForSync(t int64) string {
	if t == 0 {
		return ""
	}
	return time.Unix(0, t*int64(time.Millisecond)).UTC().Format("2006-01-02T15:04:05.000Z")
}

// fmtMs formats a plain millisecond number field (order, todo_due,
// todo_completed, deleted_time, blob_updated_time): Joplin writes these as
// raw numbers ("0" when zero), never as ISO strings.
func fmtMs(t int64) string {
	return strconv.FormatInt(t, 10)
}

// fmtOrder formats the note order field. It is normally an integer, but Joplin
// stores fractional values for conflict ordering, so whole numbers print
// without a decimal point and fractions print as-is.
func fmtOrder(f float64) string {
	if f == math.Trunc(f) {
		return strconv.FormatInt(int64(f), 10)
	}
	return strconv.FormatFloat(f, 'f', -1, 64)
}

// fmtFloat formats a float field as Joplin's unserialize_format canonicalizes
// it: fixed 8 decimals for latitude/longitude, 4 for altitude.
func fmtFloat(f float64, places int) string {
	return strconv.FormatFloat(f, 'f', places, 64)
}

func parseInt64(s string) int64 {
	v, _ := strconv.ParseInt(s, 10, 64)
	return v
}

// parseTime parses a timestamp from metadata: ISO 8601 (YYYY-MM-DDTHH:mm:ss.SSSZ) or raw epoch milliseconds.
func parseTime(s string) int64 {
	if s == "" {
		return 0
	}
	if strings.Contains(s, "T") && (strings.HasSuffix(s, "Z") || strings.Contains(s, "+") || len(s) > 20) {
		t, err := time.Parse(time.RFC3339Nano, s)
		if err != nil {
			t, _ = time.Parse("2006-01-02T15:04:05.000Z", s)
		}
		if !t.IsZero() {
			return t.UnixNano() / int64(time.Millisecond)
		}
	}
	return parseInt64(s)
}

func parseInt(s string) int {
	v, _ := strconv.Atoi(s)
	return v
}
