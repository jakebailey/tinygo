package builder

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func quoteCacheProgArgs(args ...string) string {
	quoted := make([]string, len(args))
	for i, arg := range args {
		if arg == "" || strings.ContainsAny(arg, " \t\n\r\"'") {
			if strings.ContainsRune(arg, '\'') {
				quoted[i] = `"` + arg + `"`
			} else {
				quoted[i] = `'` + arg + `'`
			}
		} else {
			quoted[i] = arg
		}
	}
	return strings.Join(quoted, " ")
}

func TestCacheProg(t *testing.T) {
	storeDir := filepath.Join(t.TempDir(), "cache store")
	if err := os.MkdirAll(storeDir, 0o777); err != nil {
		t.Fatal(err)
	}
	cacheDir := t.TempDir()
	inputPath := filepath.Join(t.TempDir(), "input")
	if err := os.WriteFile(inputPath, []byte("hello cacheprog"), 0o666); err != nil {
		t.Fatal(err)
	}

	t.Setenv("GOCACHEPROG", quoteCacheProgArgs(os.Args[0], "cacheprog", storeDir))
	cache, err := newBuildCache(cacheDir)
	if err != nil {
		t.Fatal(err)
	}
	path, err := cache.Put("test", "key", inputPath)
	if err != nil {
		t.Fatal(err)
	}
	if path == inputPath {
		t.Fatal("cache program returned the input path instead of a cache path")
	}
	if err := cache.Close(); err != nil {
		t.Fatal(err)
	}

	cache, err = newBuildCache(cacheDir)
	if err != nil {
		t.Fatal(err)
	}
	path, ok, err := cache.Get("test", "key")
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("cache program missed an entry it just stored")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "hello cacheprog" {
		t.Fatalf("unexpected cache data: %q", data)
	}
	if err := cache.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestCacheProgEmptyBody(t *testing.T) {
	storeDir := t.TempDir()
	cacheDir := t.TempDir()
	inputPath := filepath.Join(t.TempDir(), "empty")
	if err := os.WriteFile(inputPath, nil, 0o666); err != nil {
		t.Fatal(err)
	}

	t.Setenv("GOCACHEPROG", quoteCacheProgArgs(os.Args[0], "cacheprog", storeDir))
	cache, err := newBuildCache(cacheDir)
	if err != nil {
		t.Fatal(err)
	}
	defer cache.Close()

	if _, err := cache.Put("test", "empty", inputPath); err != nil {
		t.Fatal(err)
	}
	path, ok, err := cache.Get("test", "empty")
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("expected hit for empty body")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) != 0 {
		t.Fatalf("unexpected empty body length: %d", len(data))
	}
}

func TestCacheProgOutOfOrder(t *testing.T) {
	storeDir := t.TempDir()
	cacheDir := t.TempDir()

	// Seed two entries first.
	t.Setenv("GOCACHEPROG", quoteCacheProgArgs(os.Args[0], "cacheprog", storeDir))
	seed, err := newBuildCache(cacheDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"k1", "k2"} {
		p := filepath.Join(t.TempDir(), k)
		if err := os.WriteFile(p, []byte("val-"+k), 0o666); err != nil {
			t.Fatal(err)
		}
		if _, err := seed.Put("test", k, p); err != nil {
			t.Fatal(err)
		}
	}
	if err := seed.Close(); err != nil {
		t.Fatal(err)
	}

	// Query concurrently with a helper that reverses two consecutive gets.
	t.Setenv("GOCACHEPROG", quoteCacheProgArgs(os.Args[0], "cacheprog", storeDir, "reverse-two"))
	cache, err := newBuildCache(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer cache.Close()

	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for _, k := range []string{"k1", "k2"} {
		wg.Add(1)
		go func(k string) {
			defer wg.Done()
			p, ok, err := cache.Get("test", k)
			if err != nil {
				errs <- err
				return
			}
			if !ok {
				errs <- fmt.Errorf("missed %s", k)
				return
			}
			data, err := os.ReadFile(p)
			if err != nil {
				errs <- err
				return
			}
			if string(data) != "val-"+k {
				errs <- fmt.Errorf("key %s got %q, want %q", k, data, "val-"+k)
			}
		}(k)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
}

func TestCacheProgPartialCapabilities(t *testing.T) {
	storeDir := t.TempDir()
	cacheDir := t.TempDir()
	inputPath := filepath.Join(t.TempDir(), "input")
	if err := os.WriteFile(inputPath, []byte("local fallback"), 0o666); err != nil {
		t.Fatal(err)
	}

	t.Setenv("GOCACHEPROG", quoteCacheProgArgs(os.Args[0], "cacheprog", storeDir, "get-only"))
	cache, err := newBuildCache(cacheDir)
	if err != nil {
		t.Fatal(err)
	}
	path, err := cache.Put("test", "k", inputPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(path, cacheDir) {
		t.Fatalf("get-only helper put returned %q, want path under %q", path, cacheDir)
	}
	if err := cache.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestCacheProgStartupAndProtocolErrors(t *testing.T) {
	for _, mode := range []string{"no-commands", "early-eof"} {
		t.Run(mode, func(t *testing.T) {
			t.Setenv("GOCACHEPROG", quoteCacheProgArgs(os.Args[0], "cacheprog", t.TempDir(), mode))
			if _, err := newBuildCache(t.TempDir()); err == nil {
				t.Fatalf("newBuildCache(%s) succeeded, want error", mode)
			}
		})
	}

	t.Run("get-error", func(t *testing.T) {
		t.Setenv("GOCACHEPROG", quoteCacheProgArgs(os.Args[0], "cacheprog", t.TempDir(), "error-on-get"))
		cache, err := newBuildCache(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		defer cache.Close()
		if _, _, err := cache.Get("test", "k"); err == nil || !strings.Contains(err.Error(), "boom") {
			t.Fatalf("Get() error = %v, want boom", err)
		}
	})
}

func TestCacheProgLocalHitPopulatesHelper(t *testing.T) {
	storeDir := t.TempDir()
	cacheDir := t.TempDir()

	// Populate local cache without GOCACHEPROG.
	t.Setenv("GOCACHEPROG", "")
	localOnly, err := newBuildCache(cacheDir)
	if err != nil {
		t.Fatal(err)
	}
	inputPath := filepath.Join(t.TempDir(), "input")
	if err := os.WriteFile(inputPath, []byte("seeded locally"), 0o666); err != nil {
		t.Fatal(err)
	}
	if _, err := localOnly.Put("obj", "localkey", inputPath); err != nil {
		t.Fatal(err)
	}
	localOnly.Close()

	// Opening with GOCACHEPROG should hit locally and upload to the helper.
	t.Setenv("GOCACHEPROG", quoteCacheProgArgs(os.Args[0], "cacheprog", storeDir))
	withProg, err := newBuildCache(cacheDir)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok, err := withProg.Get("obj", "localkey"); err != nil || !ok {
		t.Fatalf("Get() = %v, %v, want local hit", ok, err)
	}
	if err := withProg.Close(); err != nil {
		t.Fatal(err)
	}

	// A fresh local cache directory should now hit the helper.
	fresh, err := newBuildCache(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer fresh.Close()
	p, ok, err := fresh.Get("obj", "localkey")
	if err != nil || !ok {
		t.Fatalf("fresh Get() = %v, %v, want helper hit", ok, err)
	}
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "seeded locally" {
		t.Fatalf("fresh cache data = %q, want %q", data, "seeded locally")
	}
}

func TestCacheProgKeepLocalSurvivesClose(t *testing.T) {
	storeDir := t.TempDir()
	cacheDir := t.TempDir()

	t.Setenv("GOCACHEPROG", quoteCacheProgArgs(os.Args[0], "cacheprog", storeDir, "ephemeral"))
	cache, err := newBuildCache(cacheDir)
	if err != nil {
		t.Fatal(err)
	}
	cache.keepLocal = true

	inputPath := filepath.Join(t.TempDir(), "obj")
	if err := os.WriteFile(inputPath, []byte("debug object"), 0o666); err != nil {
		t.Fatal(err)
	}
	putPath, err := cache.Put("obj", "dbg", inputPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := cache.Close(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(putPath)
	if err != nil {
		t.Fatalf("put path did not survive helper close: %v", err)
	}
	if string(data) != "debug object" {
		t.Fatalf("put path data = %q, want %q", data, "debug object")
	}

	// Now test Get hitting the helper into a fresh durable local cache.
	freshDir := t.TempDir()
	cache2, err := newBuildCache(freshDir)
	if err != nil {
		t.Fatal(err)
	}
	cache2.keepLocal = true
	getPath, ok, err := cache2.Get("obj", "dbg")
	if err != nil || !ok {
		t.Fatalf("Get() = %v, %v, want hit", ok, err)
	}
	if err := cache2.Close(); err != nil {
		t.Fatal(err)
	}
	data, err = os.ReadFile(getPath)
	if err != nil {
		t.Fatalf("get path did not survive helper close: %v", err)
	}
	if string(data) != "debug object" {
		t.Fatalf("get path data = %q, want %q", data, "debug object")
	}
}

func runTestCacheProg(args []string) {
	dir := args[0]
	mode := ""
	if len(args) > 1 {
		mode = args[1]
	}

	enc := json.NewEncoder(os.Stdout)
	dec := json.NewDecoder(os.Stdin)

	switch mode {
	case "early-eof":
		return
	case "no-commands":
		_ = enc.Encode(cacheProgResponse{})
		return
	case "get-only":
		if err := enc.Encode(cacheProgResponse{
			KnownCommands: []cacheProgCmd{cacheProgCmdGet},
		}); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	default:
		if err := enc.Encode(cacheProgResponse{
			KnownCommands: []cacheProgCmd{
				cacheProgCmdGet,
				cacheProgCmdPut,
				cacheProgCmdClose,
			},
		}); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}

	var pending []*cacheProgResponse
	var ephemeralPaths []string

	respondGet := func(req cacheProgRequest, path string) *cacheProgResponse {
		if mode == "error-on-get" {
			return &cacheProgResponse{ID: req.ID, Err: "boom"}
		}
		data, err := os.ReadFile(path)
		if os.IsNotExist(err) {
			return &cacheProgResponse{ID: req.ID, Miss: true}
		}
		if err != nil {
			return &cacheProgResponse{ID: req.ID, Err: err.Error()}
		}
		diskPath := path
		if mode == "ephemeral" {
			tmp, err := os.CreateTemp(dir, "ephemeral-*")
			if err != nil {
				return &cacheProgResponse{ID: req.ID, Err: err.Error()}
			}
			tmpPath := tmp.Name()
			_, writeErr := tmp.Write(data)
			closeErr := tmp.Close()
			if writeErr != nil || closeErr != nil {
				return &cacheProgResponse{ID: req.ID, Err: "ephemeral write failed"}
			}
			ephemeralPaths = append(ephemeralPaths, tmpPath)
			diskPath = tmpPath
		}
		out := sha256Bytes(data)
		now := time.Now()
		return &cacheProgResponse{
			ID:       req.ID,
			OutputID: out,
			Size:     int64(len(data)),
			Time:     &now,
			DiskPath: diskPath,
		}
	}

	for {
		var req cacheProgRequest
		if err := dec.Decode(&req); err != nil {
			if err == io.EOF {
				return
			}
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}

		path := filepath.Join(dir, base64.RawURLEncoding.EncodeToString(req.ActionID))
		switch req.Command {
		case cacheProgCmdGet:
			res := respondGet(req, path)
			if mode == "reverse-two" {
				pending = append(pending, res)
				if len(pending) == 2 {
					_ = enc.Encode(pending[1])
					_ = enc.Encode(pending[0])
					pending = nil
				}
				continue
			}
			_ = enc.Encode(res)
		case cacheProgCmdPut:
			var body string
			if req.BodySize != 0 {
				if err := dec.Decode(&body); err != nil {
					_ = enc.Encode(cacheProgResponse{ID: req.ID, Err: err.Error()})
					continue
				}
			}
			data, err := base64.StdEncoding.DecodeString(body)
			if err != nil {
				_ = enc.Encode(cacheProgResponse{ID: req.ID, Err: err.Error()})
				continue
			}
			if err := os.WriteFile(path, data, 0o666); err != nil {
				_ = enc.Encode(cacheProgResponse{ID: req.ID, Err: err.Error()})
				continue
			}
			diskPath := path
			if mode == "ephemeral" {
				tmp, err := os.CreateTemp(dir, "ephemeral-*")
				if err == nil {
					tmpPath := tmp.Name()
					_, _ = tmp.Write(data)
					_ = tmp.Close()
					ephemeralPaths = append(ephemeralPaths, tmpPath)
					diskPath = tmpPath
				}
			}
			_ = enc.Encode(cacheProgResponse{ID: req.ID, DiskPath: diskPath})
		case cacheProgCmdClose:
			for _, p := range ephemeralPaths {
				_ = os.Remove(p)
			}
			_ = enc.Encode(cacheProgResponse{ID: req.ID})
			return
		default:
			_ = enc.Encode(cacheProgResponse{ID: req.ID, Err: "unknown command"})
		}
	}
}

func sha256Bytes(data []byte) []byte {
	sum := sha256.Sum256(data)
	return sum[:]
}
