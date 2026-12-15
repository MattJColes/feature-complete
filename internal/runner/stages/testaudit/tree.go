package testaudit

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
)

// RevertTree builds the revert check's tree at dst: the base checkout, less
// its .git directory, with the head's versions of the given test files laid
// over it. dst must not exist yet. Base is copied as it is, links included;
// the head files are read through the head checkout's root, so a path or
// link that leads outside it is refused. dst's parent folders are made if
// they are missing.
func RevertTree(base, head, dst string, tests []string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
		return fmt.Errorf("revert tree: %w", err)
	}
	if err := os.Mkdir(dst, 0o750); err != nil {
		return fmt.Errorf("revert tree: %w", err)
	}
	dstRoot, err := os.OpenRoot(dst)
	if err != nil {
		return fmt.Errorf("revert tree: %w", err)
	}
	defer func() { _ = dstRoot.Close() }()
	if err := copyBase(base, dstRoot); err != nil {
		return fmt.Errorf("revert tree: copy base: %w", err)
	}
	headRoot, err := os.OpenRoot(head)
	if err != nil {
		return fmt.Errorf("revert tree: open the head checkout: %w", err)
	}
	defer func() { _ = headRoot.Close() }()
	for _, name := range tests {
		src, err := readFile(headRoot, name)
		if err != nil {
			return fmt.Errorf("revert tree: %w", err)
		}
		if err := writeFile(dstRoot, name, src); err != nil {
			return fmt.Errorf("revert tree: %w", err)
		}
	}
	return nil
}

func writeFile(root *os.Root, name string, data []byte) error {
	if err := root.MkdirAll(path.Dir(name), 0o750); err != nil {
		return fmt.Errorf("write %s: %w", name, err)
	}
	if err := root.WriteFile(name, data, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", name, err)
	}
	return nil
}

// copyBase copies the base checkout into dst: directories, regular files with
// their permission bits, and links as links. Anything else is left out. Both
// sides go through a root, so no link in base can redirect the copy.
func copyBase(base string, dst *os.Root) error {
	src, err := os.OpenRoot(base)
	if err != nil {
		return fmt.Errorf("open the base checkout: %w", err)
	}
	defer func() { _ = src.Close() }()
	return fs.WalkDir(src.FS(), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p == "." {
			return nil
		}
		if p == ".git" {
			return fs.SkipDir
		}
		info, err := d.Info()
		if err != nil {
			return fmt.Errorf("%s: %w", p, err)
		}
		switch {
		case d.IsDir():
			if err := dst.Mkdir(p, info.Mode().Perm()|0o700); err != nil {
				return fmt.Errorf("%s: %w", p, err)
			}
		case info.Mode()&fs.ModeSymlink != 0:
			link, err := src.Readlink(p)
			if err != nil {
				return fmt.Errorf("%s: %w", p, err)
			}
			if err := dst.Symlink(link, p); err != nil {
				return fmt.Errorf("%s: %w", p, err)
			}
		case info.Mode().IsRegular():
			data, err := src.ReadFile(p)
			if err != nil {
				return fmt.Errorf("%s: %w", p, err)
			}
			if err := dst.WriteFile(p, data, info.Mode().Perm()|0o600); err != nil {
				return fmt.Errorf("%s: %w", p, err)
			}
		}
		return nil
	})
}
