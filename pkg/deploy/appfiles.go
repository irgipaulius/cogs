package deploy

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const appFilesComplete = ".cogs-complete"

// snapshotAppFiles copies the files git tracks under buildDir (a worktree at the
// release commit) into dest. The app keeps running in its live directory (.env,
// data), but runtime files it reads, such as scripts, must come from the commit
// that was deployed rather than whatever that directory last checked out.
func snapshotAppFiles(ctx context.Context, buildDir, dest string) error {
	if _, err := os.Stat(filepath.Join(dest, appFilesComplete)); err == nil {
		return nil
	}
	out, err := exec.CommandContext(ctx, "git", "-C", buildDir, "ls-files", "-z").Output()
	if err != nil {
		return fmt.Errorf("list app files: %w", err)
	}
	tmp := dest + ".tmp"
	_ = os.RemoveAll(tmp)
	for _, rel := range bytes.Split(out, []byte{0}) {
		if len(rel) == 0 {
			continue
		}
		r := filepath.FromSlash(string(rel))
		if strings.HasPrefix(r, "..") {
			continue
		}
		if err := copyTracked(filepath.Join(buildDir, r), filepath.Join(tmp, r)); err != nil {
			_ = os.RemoveAll(tmp)
			return fmt.Errorf("snapshot %s: %w", rel, err)
		}
	}
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(tmp, appFilesComplete), nil, 0o644); err != nil {
		return err
	}
	_ = os.RemoveAll(dest)
	return os.Rename(tmp, dest)
}

func copyTracked(src, dst string) error {
	fi, err := os.Lstat(src)
	if os.IsNotExist(err) {
		return nil // deleted in the worktree (sparse or submodule paths)
	}
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	switch {
	case fi.Mode()&os.ModeSymlink != 0:
		target, err := os.Readlink(src)
		if err != nil {
			return err
		}
		return os.Symlink(target, dst)
	case fi.IsDir():
		return nil // submodule
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, fi.Mode().Perm())
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
