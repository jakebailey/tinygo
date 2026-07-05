package builder

import (
	"errors"
	"io"
	"os"
	"path/filepath"

	"github.com/tinygo-org/tinygo/goenv"
)

type buildCache struct {
	dir       string
	prog      *cacheProg
	keepLocal bool
}

func newBuildCache(dir string) (*buildCache, error) {
	cache := &buildCache{dir: dir}
	progAndArgs := goenv.Get("GOCACHEPROG")
	if progAndArgs == "" {
		return cache, nil
	}

	prog, err := startCacheProg(progAndArgs)
	if err != nil {
		return nil, err
	}
	cache.prog = prog
	return cache, nil
}

func (c *buildCache) Dir() string {
	return c.dir
}

func (c *buildCache) Path(elem ...string) string {
	parts := append([]string{c.dir}, elem...)
	return filepath.Join(parts...)
}

func (c *buildCache) Close() error {
	if c.prog == nil {
		return nil
	}
	return c.prog.close()
}

func (c *buildCache) Get(kind, key string) (string, bool, error) {
	localPath := c.filePath(kind, key)
	if c.prog != nil {
		progPath, ok, err := c.prog.getFile(kind, key)
		if err != nil {
			return "", false, err
		}
		if ok {
			if c.keepLocal && progPath != localPath {
				if err := c.materializeLocal(progPath, localPath); err != nil {
					return "", false, err
				}
				return localPath, true, nil
			}
			return progPath, true, nil
		}
	}

	if _, err := os.Stat(localPath); err == nil {
		if c.prog != nil {
			if _, _, err := c.prog.putFile(kind, key, localPath); err != nil {
				return "", false, err
			}
		}
		return localPath, true, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", false, err
	}
	return "", false, nil
}

func (c *buildCache) Put(kind, key, tmpPath string) (string, error) {
	if c.prog != nil {
		path, ok, err := c.prog.putFile(kind, key, tmpPath)
		if err != nil {
			os.Remove(tmpPath)
			return "", err
		}
		if ok && !c.keepLocal {
			os.Remove(tmpPath)
			return path, nil
		}
	}

	localPath := c.filePath(kind, key)
	if err := publishCacheFile(tmpPath, localPath); err != nil {
		return "", err
	}
	return localPath, nil
}

func (c *buildCache) materializeLocal(src, dst string) error {
	if _, err := os.Stat(dst); err == nil {
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o777); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp, err := os.CreateTemp(filepath.Dir(dst), "tmp-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	if _, err := io.Copy(tmp, in); err != nil {
		tmp.Close()
		os.Remove(tmpPath)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpPath)
		return err
	}
	if err := robustRename(tmpPath, dst); err != nil {
		os.Remove(tmpPath)
		return err
	}
	return nil
}

func (c *buildCache) filePath(kind, key string) string {
	name := kind + "-" + key
	switch kind {
	case "pkg":
		name += ".bc"
	case "obj":
		name += ".bc"
	case "lib":
		name += ".a"
	case "lib-crt1", "asm":
		name += ".o"
	}
	return c.Path(name)
}
