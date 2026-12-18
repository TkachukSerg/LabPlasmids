package plasmids

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// opaqueFixture is deliberately meaningless content: the tests verify byte
// copying and path safety, never biological semantics.
const opaqueFixture = "opaque fixture bytes\nnot a real sequence\n"

func writeSourceFile(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("WriteFile(%s) error = %v", path, err)
	}
	return path
}

func TestValidateDNAAttachmentSourceAcceptsSupportedExtensions(t *testing.T) {
	for _, ext := range DNAAttachmentExtensions {
		src := writeSourceFile(t, "fixture"+ext, opaqueFixture)
		got, err := ValidateDNAAttachmentSource(src)
		if err != nil {
			t.Fatalf("ValidateDNAAttachmentSource(%s) error = %v", src, err)
		}
		if got != ext {
			t.Fatalf("ValidateDNAAttachmentSource(%s) = %q, want %q", src, got, ext)
		}
	}
}

func TestValidateDNAAttachmentSourceRejectsInvalidSources(t *testing.T) {
	dir := t.TempDir()
	if _, err := ValidateDNAAttachmentSource(""); err == nil {
		t.Fatal("empty source accepted")
	}
	if _, err := ValidateDNAAttachmentSource(writeSourceFile(t, "notes.txt", opaqueFixture)); err == nil {
		t.Fatal("unsupported extension accepted")
	}
	missing := filepath.Join(dir, "missing.gb")
	if _, err := ValidateDNAAttachmentSource(missing); err == nil {
		t.Fatal("missing file accepted")
	}
	if _, err := ValidateDNAAttachmentSource(dir); err == nil {
		t.Fatal("directory accepted as regular file")
	}
}

func TestAttachmentsDirIsDatabaseSpecific(t *testing.T) {
	st := newTestStore(t)
	dir, err := st.AttachmentsDir()
	if err != nil {
		t.Fatalf("AttachmentsDir() error = %v", err)
	}
	if !strings.HasSuffix(dir, ".attachments") {
		t.Fatalf("AttachmentsDir() = %q, want suffix .attachments", dir)
	}
	if !filepath.IsAbs(dir) {
		t.Fatalf("AttachmentsDir() = %q, want absolute path", dir)
	}
	other, err := NewStore(filepath.Join(t.TempDir(), "other.db"))
	if err != nil {
		t.Fatalf("NewStore() error = %v", err)
	}
	t.Cleanup(func() { _ = other.Close() })
	otherDir, err := other.AttachmentsDir()
	if err != nil {
		t.Fatalf("AttachmentsDir() error = %v", err)
	}
	if otherDir == dir {
		t.Fatalf("two databases share attachments dir %q", dir)
	}
}

func TestSaveManagedAttachmentCopiesBytesUnchanged(t *testing.T) {
	st := newTestStore(t)
	src := writeSourceFile(t, "record.gb", opaqueFixture)

	ref, err := st.SaveManagedAttachment(src)
	if err != nil {
		t.Fatalf("SaveManagedAttachment() error = %v", err)
	}
	if !IsManagedAttachmentRef(ref) {
		t.Fatalf("ref %q is not managed", ref)
	}
	if !strings.HasPrefix(ref, ManagedAttachmentRefPrefix) {
		t.Fatalf("ref %q missing prefix", ref)
	}
	if !validGeneratedRefShape(ref) {
		t.Fatalf("ref %q does not match the generated 32-hex.<ext> shape", ref)
	}
	dir, err := st.AttachmentsDir()
	if err != nil {
		t.Fatalf("AttachmentsDir() error = %v", err)
	}
	got, err := os.ReadFile(filepath.Join(dir, strings.TrimPrefix(ref, ManagedAttachmentRefPrefix)))
	if err != nil {
		t.Fatalf("read published attachment: %v", err)
	}
	if string(got) != opaqueFixture {
		t.Fatalf("attachment content changed: %q", got)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir(%s) error = %v", dir, err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".partial-") {
			t.Fatalf("incomplete copy left behind: %s", entry.Name())
		}
	}
}

func TestSaveManagedAttachmentGeneratesUniqueRefs(t *testing.T) {
	st := newTestStore(t)
	src := writeSourceFile(t, "same.fa", opaqueFixture)

	first, err := st.SaveManagedAttachment(src)
	if err != nil {
		t.Fatalf("SaveManagedAttachment() error = %v", err)
	}
	second, err := st.SaveManagedAttachment(src)
	if err != nil {
		t.Fatalf("SaveManagedAttachment() error = %v", err)
	}
	if first == second {
		t.Fatalf("two saves produced the same ref %q", first)
	}
}

func TestSaveManagedAttachmentRejectsInvalidSource(t *testing.T) {
	st := newTestStore(t)
	if _, err := st.SaveManagedAttachment(writeSourceFile(t, "notes.txt", opaqueFixture)); err == nil {
		t.Fatal("unsupported extension accepted")
	}
	dir, err := st.AttachmentsDir()
	if err != nil {
		t.Fatalf("AttachmentsDir() error = %v", err)
	}
	if _, err := os.Stat(dir); err == nil {
		// The attachments directory is only created for a valid save; an
		// invalid source must not leave artifacts behind.
		entries, _ := os.ReadDir(dir)
		if len(entries) != 0 {
			t.Fatalf("invalid save left artifacts in %s", dir)
		}
	}
}

func TestResolveManagedAttachmentLifecycle(t *testing.T) {
	st := newTestStore(t)
	src := writeSourceFile(t, "record.gbk", opaqueFixture)
	ref, err := st.SaveManagedAttachment(src)
	if err != nil {
		t.Fatalf("SaveManagedAttachment() error = %v", err)
	}

	path, err := st.ResolveManagedAttachment(ref)
	if err != nil {
		t.Fatalf("ResolveManagedAttachment(%q) error = %v", ref, err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read resolved attachment: %v", err)
	}
	if string(got) != opaqueFixture {
		t.Fatalf("resolved content changed: %q", got)
	}

	dir, err := st.AttachmentsDir()
	if err != nil {
		t.Fatalf("AttachmentsDir() error = %v", err)
	}
	name := strings.TrimPrefix(ref, ManagedAttachmentRefPrefix)
	if err := os.Remove(filepath.Join(dir, name)); err != nil {
		t.Fatalf("remove attachment: %v", err)
	}
	if _, err := st.ResolveManagedAttachment(ref); err == nil || !strings.Contains(err.Error(), "missing") {
		t.Fatalf("ResolveManagedAttachment after deletion error = %v, want missing-file error", err)
	}
}

func TestResolveManagedAttachmentRejectsUnsafeOrLegacyRefs(t *testing.T) {
	st := newTestStore(t)
	// A ref this application actually generated must be accepted.
	src := writeSourceFile(t, "record.gb", opaqueFixture)
	validRef, err := st.SaveManagedAttachment(src)
	if err != nil {
		t.Fatalf("SaveManagedAttachment() error = %v", err)
	}
	if !IsManagedAttachmentRef(validRef) {
		t.Fatalf("IsManagedAttachmentRef(%q) = false, want true", validRef)
	}

	for _, ref := range []string{
		"",
		"/etc/passwd",
		"map/legacy.gb",
		"attachments/",
		"attachments/../secret.gb",
		"attachments/sub/dir.gb",
		"attachments\\..\\secret.gb",
		"attachments/notes.txt",
		// Legacy simple shapes and hand-written names are never managed, even
		// with a supported extension.
		"attachments/foo.gb",
		"attachments/record.fasta",
		"attachments/notes.txt.gb",
		// Token shape violations: wrong length, non-hex, uppercase.
		"attachments/0123456789abcdef0123456789abcde.gb",      // 31 hex chars
		"attachments/0123456789abcdef0123456789abcdef0.gb",    // 33 hex chars
		"attachments/0123456789abcdef0123456789xyzabcde.gb",   // non-hex char
		"attachments/0123456789ABCDEF0123456789ABCDEF.gb",     // uppercase hex
		"attachments/0123456789abcdef0123456789abcdef.GB",     // uppercase extension
		"attachments/0123456789abcdef0123456789abcdef",        // no extension
		"attachments/0123456789abcdef0123456789abcdef.gb.exe", // trailing junk
	} {
		if _, err := st.ResolveManagedAttachment(ref); err == nil {
			t.Fatalf("ResolveManagedAttachment(%q) accepted unsafe or legacy ref", ref)
		}
		if IsManagedAttachmentRef(ref) {
			t.Fatalf("IsManagedAttachmentRef(%q) = true, want false", ref)
		}
	}
}

// validGeneratedRefShape reports whether ref has the exact shape
// SaveManagedAttachment produces: prefix + 32 lowercase hex chars + dot +
// supported lowercase extension.
func validGeneratedRefShape(ref string) bool {
	name, ok := strings.CutPrefix(ref, ManagedAttachmentRefPrefix)
	if !ok {
		return false
	}
	token, ext, ok := strings.Cut(name, ".")
	if !ok || len(token) != 32 {
		return false
	}
	for _, r := range token {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f')) {
			return false
		}
	}
	return isDNAAttachmentExt("." + ext)
}

func TestSaveAndResolveRejectSymlinkedAttachmentsDir(t *testing.T) {
	st := newTestStore(t)
	dir, err := st.AttachmentsDir()
	if err != nil {
		t.Fatalf("AttachmentsDir() error = %v", err)
	}
	// Replace the (not yet created) attachments directory with a symlink to a
	// different directory: managed files must never live behind a symlink.
	real := t.TempDir()
	if err := os.Symlink(real, dir); err != nil {
		t.Skipf("symlinks unavailable on this system: %v", err)
	}
	src := writeSourceFile(t, "record.gb", opaqueFixture)
	if _, err := st.SaveManagedAttachment(src); err == nil {
		t.Fatal("SaveManagedAttachment accepted a symlinked attachments directory")
	}
	ref := ManagedAttachmentRefPrefix + "0123456789abcdef0123456789abcdef.gb"
	if _, err := st.ResolveManagedAttachment(ref); err == nil {
		t.Fatal("ResolveManagedAttachment accepted a symlinked attachments directory")
	}
	if err := st.DiscardManagedAttachment(ref); err == nil {
		t.Fatal("DiscardManagedAttachment accepted a symlinked attachments directory")
	}
	if _, err := os.Stat(filepath.Join(real, "0123456789abcdef0123456789abcdef.gb")); !os.IsNotExist(err) {
		t.Fatalf("symlinked directory was written through: %v", err)
	}
}

func TestResolveAndDiscardRejectSymlinkedAttachmentFile(t *testing.T) {
	st := newTestStore(t)
	dir, err := st.AttachmentsDir()
	if err != nil {
		t.Fatalf("AttachmentsDir() error = %v", err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatalf("MkdirAll(%s) error = %v", dir, err)
	}
	// Plant a symlink with a valid generated name pointing outside the
	// attachments directory: Resolve and Discard must refuse it.
	target := writeSourceFile(t, "target.gb", opaqueFixture)
	name := "0123456789abcdef0123456789abcdef.gb"
	link := filepath.Join(dir, name)
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks unavailable on this system: %v", err)
	}
	ref := ManagedAttachmentRefPrefix + name
	if _, err := st.ResolveManagedAttachment(ref); err == nil || !strings.Contains(err.Error(), "not a regular file") {
		t.Fatalf("ResolveManagedAttachment(%q) error = %v, want not-a-regular-file error", ref, err)
	}
	if err := st.DiscardManagedAttachment(ref); err == nil {
		t.Fatal("DiscardManagedAttachment removed a symlinked attachment")
	}
	if _, err := os.Lstat(link); err != nil {
		t.Fatalf("symlinked attachment was removed: %v", err)
	}
	if _, err := os.Stat(target); err != nil {
		t.Fatalf("symlink target was touched: %v", err)
	}
}

func TestDiscardManagedAttachment(t *testing.T) {
	st := newTestStore(t)
	src := writeSourceFile(t, "record.fasta", opaqueFixture)
	ref, err := st.SaveManagedAttachment(src)
	if err != nil {
		t.Fatalf("SaveManagedAttachment() error = %v", err)
	}
	if err := st.DiscardManagedAttachment(ref); err != nil {
		t.Fatalf("DiscardManagedAttachment(%q) error = %v", ref, err)
	}
	dir, err := st.AttachmentsDir()
	if err != nil {
		t.Fatalf("AttachmentsDir() error = %v", err)
	}
	name := strings.TrimPrefix(ref, ManagedAttachmentRefPrefix)
	if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
		t.Fatalf("attachment survived discard: %v", err)
	}
	// Discarding an already absent file is a no-op, not an error.
	if err := st.DiscardManagedAttachment(ref); err != nil {
		t.Fatalf("DiscardManagedAttachment on missing file error = %v", err)
	}
	if err := st.DiscardManagedAttachment("/etc/passwd"); err == nil {
		t.Fatal("DiscardManagedAttachment accepted a legacy ref")
	}
}

func TestSaveManagedAttachmentNeverOverwritesExistingFile(t *testing.T) {
	st := newTestStore(t)
	src := writeSourceFile(t, "record.fna", opaqueFixture)
	ref, err := st.SaveManagedAttachment(src)
	if err != nil {
		t.Fatalf("SaveManagedAttachment() error = %v", err)
	}
	path, err := st.ResolveManagedAttachment(ref)
	if err != nil {
		t.Fatalf("ResolveManagedAttachment() error = %v", err)
	}
	// A second save of different content must land under a new name.
	other := writeSourceFile(t, "other.fna", "different opaque bytes\n")
	otherRef, err := st.SaveManagedAttachment(other)
	if err != nil {
		t.Fatalf("SaveManagedAttachment() error = %v", err)
	}
	if otherRef == ref {
		t.Fatal("second save reused the first ref")
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("original attachment disappeared: %v", err)
	}
	if string(got) != opaqueFixture {
		t.Fatalf("original attachment content changed: %q", got)
	}
}
