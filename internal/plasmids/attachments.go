package plasmids

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// DNAAttachmentExtensions are the file extensions accepted for managed DNA
// attachments. They match the formats the external PlasmidViewer_3 app opens.
var DNAAttachmentExtensions = []string{".gb", ".gbk", ".fa", ".fasta", ".fna"}

// ManagedAttachmentRefPrefix marks MapFile values that reference a file
// managed by this application. Only refs of the exact shape produced by
// SaveManagedAttachment are managed: the prefix followed by a 32-character
// lowercase hex token and a supported lowercase extension. Every other
// MapFile value — including older simple shapes like "attachments/foo.gb" —
// is legacy free text and is never resolved, executed, downloaded or deleted.
const ManagedAttachmentRefPrefix = "attachments/"

// AttachmentsDir returns the private directory that stores the managed
// attachment files for this store's database. The directory is resolved once
// when the store opens (absolute, symlink-canonical database path plus a
// ".attachments" suffix) and stays stable for the lifetime of the store. The
// directory itself is created on the first save, not here.
func (s *Store) AttachmentsDir() (string, error) {
	if s.attachmentsDir == "" {
		return "", errors.New("managed attachments require a database file path")
	}
	return s.attachmentsDir, nil
}

// IsManagedAttachmentRef reports whether ref points at a file managed by this
// application. Legacy MapFile text (absolute paths, URLs or arbitrary notes
// from imports) never matches, so UI code can use it to decide whether a
// record has a viewable DNA file.
func IsManagedAttachmentRef(ref string) bool {
	_, ok := managedAttachmentName(ref)
	return ok
}

// managedAttachmentName validates a managed ref and returns its file name.
// Only the exact generated shape is accepted: a single path segment made of a
// 32-character lowercase hex token plus a supported lowercase extension. This
// rejects hand-written or legacy refs, so a stored value can never escape the
// attachments directory or point at a file this application did not copy.
func managedAttachmentName(ref string) (string, bool) {
	ref = strings.TrimSpace(ref)
	if !strings.HasPrefix(ref, ManagedAttachmentRefPrefix) {
		return "", false
	}
	name := strings.TrimPrefix(ref, ManagedAttachmentRefPrefix)
	// Cut splits at the first dot and drops it; the extension list is stored
	// with the dot, so re-attach it. Anything after the first dot that is not
	// exactly one supported extension (e.g. "<token>.gb.exe") is rejected.
	token, rest, found := strings.Cut(name, ".")
	if !found || !isHexToken(token) || !isDNAAttachmentExt("."+rest) {
		return "", false
	}
	return name, true
}

// isHexToken reports whether token is exactly 32 lowercase hexadecimal
// characters, the shape randomAttachmentToken produces.
func isHexToken(token string) bool {
	if len(token) != 32 {
		return false
	}
	for _, r := range token {
		switch {
		case r >= '0' && r <= '9':
		case r >= 'a' && r <= 'f':
		default:
			return false
		}
	}
	return true
}

// isDNAAttachmentExt reports whether ext is one of the supported extensions.
// The comparison is exact: managed refs always carry the lowercase extension
// SaveManagedAttachment generated. Source files are checked case-insensitively
// by their callers.
func isDNAAttachmentExt(ext string) bool {
	for _, candidate := range DNAAttachmentExtensions {
		if ext == candidate {
			return true
		}
	}
	return false
}

// ValidateDNAAttachmentSource checks that src is a local regular file with a
// supported extension and returns its lowercased extension. It does not read
// the file contents; the copy happens only when SaveManagedAttachment runs.
func ValidateDNAAttachmentSource(src string) (string, error) {
	src = strings.TrimSpace(src)
	if src == "" {
		return "", errors.New("no file selected")
	}
	ext := strings.ToLower(filepath.Ext(src))
	if !isDNAAttachmentExt(ext) {
		return "", fmt.Errorf("unsupported file type %q; supported extensions: %s", ext, strings.Join(DNAAttachmentExtensions, ", "))
	}
	st, err := os.Stat(src)
	if err != nil {
		return "", fmt.Errorf("attached file is not readable: %w", err)
	}
	if !st.Mode().IsRegular() {
		return "", errors.New("attached file must be a regular file")
	}
	return ext, nil
}

// SaveManagedAttachment copies src unchanged into the store's attachments
// directory and returns its managed ref ("attachments/<32-hex>.<ext>"). The
// copy is written to a uniquely created temporary file in the same directory
// and published with a hard link, which fails instead of overwriting an
// existing target; hard-link publication requires hard-link support on the
// filesystem (staging and target are in the same directory, so there is no
// cross-device issue). The temporary file is created by os.CreateTemp, so
// removing it on failure never touches a file this function does not own.
// Every call generates a fresh random name, so an existing attachment is
// never overwritten and the returned ref is unreferenced in the database
// until the caller persists it.
func (s *Store) SaveManagedAttachment(src string) (string, error) {
	ext, err := ValidateDNAAttachmentSource(src)
	if err != nil {
		return "", err
	}
	dir, err := s.AttachmentsDir()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("create attachments directory: %w", err)
	}
	if err := checkAttachmentsDir(dir); err != nil {
		return "", err
	}
	token, err := randomAttachmentToken()
	if err != nil {
		return "", err
	}
	name := token + ext
	temp, err := os.CreateTemp(dir, ".partial-*"+ext)
	if err != nil {
		return "", fmt.Errorf("create temporary attachment: %w", err)
	}
	tempName := temp.Name()
	published := false
	defer func() {
		if !published {
			_ = os.Remove(tempName)
		}
	}()
	copyErr := copyFileUnchanged(src, temp)
	closeErr := temp.Close()
	if copyErr != nil {
		return "", fmt.Errorf("copy attachment: %w", copyErr)
	}
	if closeErr != nil {
		return "", fmt.Errorf("finalize attachment copy: %w", closeErr)
	}
	finalPath := filepath.Join(dir, name)
	if err := os.Link(tempName, finalPath); err != nil {
		return "", fmt.Errorf("publish attachment: %w", err)
	}
	published = true
	// The attachment is published; removing the staging copy is best effort
	// and a leftover temp file is harmless.
	_ = os.Remove(tempName)
	return ManagedAttachmentRefPrefix + name, nil
}

// DiscardManagedAttachment removes a managed attachment file. It is only safe
// for a ref that SaveManagedAttachment produced in the current session and
// whose database save then failed: the freshly generated random name cannot be
// referenced by any stored record, so removing it cannot orphan anything. It
// must never be applied to refs read from the database — older attachments may
// be shared by duplicated or other records and are deliberately kept. Only a
// real regular file at the exact generated name is removed; symlinks and other
// non-regular entries are refused.
func (s *Store) DiscardManagedAttachment(ref string) error {
	name, ok := managedAttachmentName(ref)
	if !ok {
		return errors.New("not a managed attachment reference")
	}
	dir, err := s.AttachmentsDir()
	if err != nil {
		return err
	}
	if err := checkAttachmentsDir(dir); err != nil {
		return err
	}
	path := filepath.Join(dir, name)
	st, err := os.Lstat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("discard attachment: %w", err)
	}
	if !st.Mode().IsRegular() {
		return fmt.Errorf("refusing to discard non-regular file: %s", path)
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("discard attachment: %w", err)
	}
	return nil
}

// ResolveManagedAttachment maps a managed ref to its absolute file path. It
// fails for legacy refs, a symlinked or missing attachments directory, and
// missing or non-regular files, so the UI can show a friendly error instead of
// passing an unexpected path to the viewer.
func (s *Store) ResolveManagedAttachment(ref string) (string, error) {
	name, ok := managedAttachmentName(ref)
	if !ok {
		return "", errors.New("not a managed DNA attachment reference")
	}
	dir, err := s.AttachmentsDir()
	if err != nil {
		return "", err
	}
	if err := checkAttachmentsDir(dir); err != nil {
		return "", err
	}
	path := filepath.Join(dir, name)
	st, err := os.Lstat(path)
	if err != nil {
		return "", fmt.Errorf("attached DNA file is missing: %s (expected in %s)", name, dir)
	}
	if !st.Mode().IsRegular() {
		return "", fmt.Errorf("attached DNA file is not a regular file: %s", path)
	}
	return path, nil
}

// checkAttachmentsDir verifies that dir exists as a real directory and is not
// a symlink. Managed files must never live behind a symlinked directory.
func checkAttachmentsDir(dir string) error {
	st, err := os.Lstat(dir)
	if err != nil {
		return fmt.Errorf("attachments directory: %w", err)
	}
	if st.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("attachments directory must not be a symlink: %s", dir)
	}
	if !st.IsDir() {
		return fmt.Errorf("attachments path is not a directory: %s", dir)
	}
	return nil
}

func randomAttachmentToken() (string, error) {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", fmt.Errorf("generate attachment name: %w", err)
	}
	return hex.EncodeToString(buf[:]), nil
}

// copyFileUnchanged copies src into the already-created destination file dst
// without transforming the bytes. The opened source is re-checked to be a
// regular file before copying, closing the gap between validation and open.
// dst is synced but not closed here; the caller owns its lifecycle.
func copyFileUnchanged(src string, dst *os.File) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	if st, err := in.Stat(); err != nil {
		return err
	} else if !st.Mode().IsRegular() {
		return errors.New("attached file must be a regular file")
	}
	if _, err := io.Copy(dst, in); err != nil {
		return err
	}
	return dst.Sync()
}
