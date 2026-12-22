package bookclone

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/vinizap/lumi/tui-client/i18n"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/vinizap/lumi/tui-client/account"
	"github.com/vinizap/lumi/tui-client/attachments"
	"github.com/vinizap/lumi/tui-client/books"
	"github.com/vinizap/lumi/tui-client/feed"
	"github.com/vinizap/lumi/tui-client/filesystem"
)

// FileAPI is the slice of account.Client the attachment sync needs.
type FileAPI interface {
	ListFiles(ctx context.Context, vaultID, prefix string) ([]account.RemoteFile, error)
	DownloadFile(ctx context.Context, vaultID, rel string, w io.Writer) (string, error)
	UploadFile(ctx context.Context, vaultID, rel string, body io.Reader, size int64, createOnly bool) (*account.RemoteFile, error)
}

// FileOptions drives one attachment pass (SPEC.md "Files").
type FileOptions struct {
	API     FileAPI
	VaultID string
	Root    string // absolute book folder
	// Upload sends local attachments the server does not have, and local
	// edits of files the server did not change since the last sync.
	Upload bool
	// KeepLocal leaves a differing local file alone (clone onto an
	// existing folder); Force overwrites it with the server's instead.
	KeepLocal bool
	Force     bool
	DryRun    bool
	// Base maps path → sha256 at the last sync (updated in place). nil:
	// no history; every two-sided difference is then a conflict.
	Base map[string]string
	// Line reports one action ("downloaded", "uploaded", "conflict", …).
	Line func(action, rel string)
	// Warn reports a per-file failure; the pass continues.
	Warn func(rel string, err error)
}

// FileStats counts what a pass did.
type FileStats struct {
	Downloaded, Uploaded, Skipped, Conflicts, Failed int
	Planned                                          int
	// Unsupported: the server has no attachment routes; nothing was done.
	Unsupported bool
	// Written lists absolute paths this pass created or replaced.
	Written []string
}

func (o FileOptions) line(action, rel string) {
	if o.Line != nil {
		o.Line(action, rel)
	}
}

func (o FileOptions) warn(rel string, err error) {
	if o.Warn != nil {
		o.Warn(rel, err)
	}
}

// SyncFiles reconciles the book's attachments with the server:
//
//   - remote file missing locally → download;
//   - same sha256 on both sides → nothing;
//   - local unchanged since the base → download the server's version;
//   - server unchanged since the base and Upload → upload the local one;
//   - both changed (or no base) → the server's version wins the path and
//     the local bytes are kept as "<name>.conflict-<ts>.<ext>";
//   - KeepLocal (clone) leaves any differing local file alone, Force
//     replaces it;
//   - local file the server lacks and Upload → create-only upload, unless
//     the base says the server deleted it (then it is left alone).
//
// It never deletes anything, local or remote.
func SyncFiles(ctx context.Context, o FileOptions) (FileStats, error) {
	var st FileStats
	remote, err := o.API.ListFiles(ctx, o.VaultID, "")
	if errors.Is(err, account.ErrFilesUnsupported) {
		st.Unsupported = true
		return st, nil
	}
	if err != nil {
		return st, fmt.Errorf("list files: %w", err)
	}
	remoteBy := make(map[string]account.RemoteFile, len(remote))
	for _, rf := range remote {
		remoteBy[rf.Path] = rf
	}

	for _, rf := range remote {
		if err := ctx.Err(); err != nil {
			return st, err
		}
		if err := attachments.ValidRel(rf.Path); err != nil {
			st.Failed++
			o.warn(rf.Path, fmt.Errorf("refusing server path: %w", err))
			continue
		}
		dest := filepath.Join(o.Root, filepath.FromSlash(rf.Path))
		if !filesystem.Inside(o.Root, dest) {
			st.Failed++
			o.warn(rf.Path, filesystem.ErrOutside)
			continue
		}
		localSum, exists, err := fileSum(dest)
		if err != nil {
			st.Failed++
			o.warn(rf.Path, err)
			continue
		}
		base, hasBase := "", false
		if o.Base != nil {
			base, hasBase = o.Base[rf.Path]
		}
		switch {
		case exists && localSum == rf.SHA256:
			st.Skipped++
			o.setBase(rf.Path, rf.SHA256)
			continue
		case !exists, o.Force:
			o.fetch(ctx, &st, rf, dest, "downloaded")
		case o.KeepLocal:
			// Clone onto an existing folder: keep what is there.
			st.Skipped++
			o.line("kept local", rf.Path)
		case hasBase && localSum == base:
			o.fetch(ctx, &st, rf, dest, "downloaded")
		case o.Upload && hasBase && rf.SHA256 == base:
			o.push(ctx, &st, rf.Path, dest, false)
		default:
			if o.DryRun {
				st.Planned++
				o.line("conflict (planned)", rf.Path)
				continue
			}
			keep := conflictName(dest, time.Now())
			if err := os.Rename(dest, keep); err != nil {
				st.Failed++
				o.warn(rf.Path, err)
				continue
			}
			st.Conflicts++
			o.line("conflict", rf.Path)
			if !o.fetch(ctx, &st, rf, dest, "downloaded") {
				_ = os.Rename(keep, dest) // put the local bytes back
			}
		}
	}

	if !o.Upload {
		return st, nil
	}
	locals, err := localAttachments(o.Root)
	if err != nil {
		return st, fmt.Errorf("scan local files: %w", err)
	}
	for _, rel := range locals {
		if err := ctx.Err(); err != nil {
			return st, err
		}
		if _, ok := remoteBy[rel]; ok {
			continue
		}
		if o.Base != nil {
			if _, synced := o.Base[rel]; synced {
				// It was on the server at the last sync and is gone now:
				// deleted there. Sync never deletes, nor resurrects.
				st.Skipped++
				o.line("skip (deleted on server)", rel)
				continue
			}
		}
		o.push(ctx, &st, rel, filepath.Join(o.Root, filepath.FromSlash(rel)), true)
	}
	return st, nil
}

func (o FileOptions) setBase(rel, sum string) {
	if o.Base != nil && !o.DryRun {
		o.Base[rel] = sum
	}
}

// fetch downloads rf into dest through a temp file and checks the bytes
// against the listed sha256 before landing them.
func (o FileOptions) fetch(ctx context.Context, st *FileStats, rf account.RemoteFile, dest, action string) bool {
	if o.DryRun {
		st.Planned++
		o.line(action+" (planned)", rf.Path)
		return true
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		st.Failed++
		o.warn(rf.Path, err)
		return false
	}
	tmp, err := os.CreateTemp(filepath.Dir(dest), ".lumi-download-*")
	if err != nil {
		st.Failed++
		o.warn(rf.Path, err)
		return false
	}
	h := sha256.New()
	_, derr := o.API.DownloadFile(ctx, o.VaultID, rf.Path, io.MultiWriter(tmp, h))
	cerr := tmp.Close()
	sum := hex.EncodeToString(h.Sum(nil))
	switch {
	case derr != nil:
		err = derr
	case cerr != nil:
		err = cerr
	case rf.SHA256 != "" && sum != rf.SHA256:
		err = errors.New(i18n.T(i18n.CliFileChecksum))
	}
	if err == nil {
		_ = os.Chmod(tmp.Name(), 0o644)
		if err = filesystem.ErrOutside; filesystem.Inside(o.Root, dest) {
			err = os.Rename(tmp.Name(), filesystem.RealPath(dest))
		}
	}
	if err != nil {
		_ = os.Remove(tmp.Name())
		st.Failed++
		o.warn(rf.Path, err)
		return false
	}
	st.Downloaded++
	st.Written = append(st.Written, dest)
	o.setBase(rf.Path, sum)
	o.line(action, rf.Path)
	return true
}

func (o FileOptions) push(ctx context.Context, st *FileStats, rel, src string, createOnly bool) {
	if o.DryRun {
		st.Planned++
		o.line("upload (planned)", rel)
		return
	}
	f, err := os.Open(src)
	if err != nil {
		st.Failed++
		o.warn(rel, err)
		return
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		st.Failed++
		o.warn(rel, err)
		return
	}
	got, err := o.API.UploadFile(ctx, o.VaultID, rel, f, fi.Size(), createOnly)
	if err != nil {
		st.Failed++
		o.warn(rel, uploadError(err))
		return
	}
	st.Uploaded++
	o.setBase(rel, got.SHA256)
	o.line("uploaded", rel)
}

// uploadError explains the contract's refusals in plain words.
func uploadError(err error) error {
	var api *account.APIError
	if errors.As(err, &api) {
		switch api.Status {
		case 413:
			return fmt.Errorf(i18n.T(i18n.CliFileTooLarge), err)
		case 415:
			return fmt.Errorf(i18n.T(i18n.CliFileBadType), err)
		case 403:
			return fmt.Errorf(i18n.T(i18n.CliFileNoPerm), err)
		}
	}
	if errors.Is(err, account.ErrFileExists) {
		return errors.New(i18n.T(i18n.CliFileAppeared))
	}
	return err
}

// fileSum hashes a local file (exists=false when missing).
func fileSum(p string) (sum string, exists bool, err error) {
	f, err := os.Open(p)
	if errors.Is(err, os.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return "", false, err
	}
	if !fi.Mode().IsRegular() {
		return "", true, fmt.Errorf("%s is not a regular file", p)
	}
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", false, err
	}
	return hex.EncodeToString(h.Sum(nil)), true, nil
}

// localAttachments lists the book's allow-listed files (slash paths),
// skipping hidden entries, symlinks, notes and conflict copies.
func localAttachments(root string) ([]string, error) {
	var out []string
	err := filesystem.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			if p == root {
				return err
			}
			return nil
		}
		if p == root {
			return nil
		}
		if strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if attachments.ValidRel(rel) != nil || attachments.IsConflictCopy(rel) {
			return nil
		}
		out = append(out, rel)
		return nil
	})
	sort.Strings(out)
	return out, err
}

// conflictName is "<dir>/<stem>.conflict-YYYYMMDD-HHMMSS<ext>".
func conflictName(p string, now time.Time) string {
	ext := filepath.Ext(p)
	return strings.TrimSuffix(p, ext) + ".conflict-" + now.Format("20060102-150405") + ext
}

// ---- per-book file base (sync history) -------------------------------------

type fileBaseDisk struct {
	VaultID   string            `json:"vault_id"`
	ServerURL string            `json:"server_url"`
	Files     map[string]string `json:"files"`
}

// FileBase is the per-book record of each attachment's sha256 at the last
// sync, kept next to the note bases in the user cache dir (never in the
// book folder).
type FileBase struct {
	path, vaultID, server string
	Files                 map[string]string
}

// LoadFileBase opens the file base of the book bound to vaultID (keyed
// like SyncerFor). A missing or foreign file is an empty base.
func LoadFileBase(server, vaultID string, reg *books.Registry) *FileBase {
	bookID, bookServer := bookKey(server, vaultID, reg)
	fb := &FileBase{vaultID: strings.ToLower(vaultID), server: bookServer, Files: map[string]string{}}
	dir, err := feed.CacheDir()
	if err != nil || dir == "" {
		return fb
	}
	fb.path = filepath.Join(dir, bookID+".files.json")
	data, err := os.ReadFile(fb.path)
	if err != nil {
		return fb
	}
	var disk fileBaseDisk
	if json.Unmarshal(data, &disk) != nil || disk.VaultID != fb.vaultID || disk.ServerURL != fb.server || disk.Files == nil {
		return fb
	}
	fb.Files = disk.Files
	return fb
}

// Save writes the base (0600; derived data, best effort for callers).
func (fb *FileBase) Save() error {
	if fb == nil || fb.path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(fb.path), 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(fileBaseDisk{VaultID: fb.vaultID, ServerURL: fb.server, Files: fb.Files})
	if err != nil {
		return err
	}
	tmp := fb.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, fb.path)
}
