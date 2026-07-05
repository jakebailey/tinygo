package builder

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gofrs/flock"
	"github.com/tinygo-org/tinygo/compileopts"
	"github.com/tinygo-org/tinygo/goenv"
)

func TestLibraryTrimPathCache(t *testing.T) {
	t.Setenv("GOCACHEPROG", "")
	const triple = "x86_64-unknown-linux-gnu"
	for _, tc := range []struct {
		name       string
		trimPath   bool
		cachedName string
		wantName   string
		rebuild    bool
	}{
		{"trimmed-old-cache", true, "probe+trimpath-v1-" + triple, "probe+trimpath-v2-" + triple, true},
		{"trimmed-current-cache", true, "probe+trimpath-v2-" + triple, "probe+trimpath-v2-" + triple, false},
		{"untrimmed-cache", false, "probe-" + triple, "probe-" + triple, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("XDG_CACHE_HOME", home)
			t.Setenv("LocalAppData", home)
			cache, err := newBuildCache(goenv.Get("GOCACHE"))
			if err != nil {
				t.Fatal(err)
			}
			defer cache.Close()
			sourceDir := t.TempDir()
			if err := os.WriteFile(filepath.Join(sourceDir, "probe.c"), []byte("int probe(void) { return 1; }\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			lib := &Library{
				name:           "probe",
				cflags:         func(string, string) []string { return nil },
				sourceDir:      func() string { return sourceDir },
				librarySources: func(string, bool) ([]string, error) { return []string{"probe.c"}, nil },
			}
			config := &compileopts.Config{
				Options: &compileopts.Options{TrimPath: tc.trimPath},
				Target:  &compileopts.TargetSpec{Triple: triple, GOOS: "linux", GOARCH: "amd64"},
			}
			input, err := lib.cacheInput(config)
			if err != nil {
				t.Fatal(err)
			}
			config.LibraryKeys = map[string]string{lib.name: input.key()}
			suffix := "-h" + input.key()
			cachedArchive := cache.filePath("lib", tc.cachedName+suffix)
			if err := os.MkdirAll(filepath.Dir(cachedArchive), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(cachedArchive, []byte("cached library"), 0o644); err != nil {
				t.Fatal(err)
			}
			jobs, abort, err := lib.load(cache, config, t.TempDir(), input)
			if err != nil {
				t.Fatal(err)
			}
			defer abort()
			if len(jobs) != 1 {
				t.Fatalf("library jobs = %d, want 1", len(jobs))
			}
			job := jobs[0]
			want := cache.filePath("lib", tc.wantName+suffix)
			if got := len(job.dependencies) != 0; got != tc.rebuild {
				t.Fatalf("library rebuild = %t, want %t", got, tc.rebuild)
			}
			if err := runJobs(job, make(chan struct{}, 1)); err != nil {
				t.Fatal(err)
			}
			if job.result != want {
				t.Fatalf("library path = %q, want %q", job.result, want)
			}
			if tc.rebuild {
				if _, err := os.Stat(want); err != nil {
					t.Fatal(err)
				}
				cachedJobs, abort, err := lib.load(cache, config, t.TempDir(), input)
				if err != nil {
					t.Fatal(err)
				}
				defer abort()
				if len(cachedJobs) != 1 {
					t.Fatalf("cached library jobs = %d, want 1", len(cachedJobs))
				}
				cached := cachedJobs[0]
				if cached.result != want || len(cached.dependencies) != 0 {
					t.Fatalf("rebuilt library was not cached: %q", cached.result)
				}
			}
		})
	}
}

func TestLibraryLockEmptyCache(t *testing.T) {
	t.Setenv("GOCACHEPROG", "")
	const triple = "x86_64-unknown-linux-gnu"
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", home)
	t.Setenv("LocalAppData", home)
	cacheDir := goenv.Get("GOCACHE")
	if _, err := os.Stat(cacheDir); !os.IsNotExist(err) {
		t.Fatalf("cache %q exists before the first load: %v", cacheDir, err)
	}
	cache, err := newBuildCache(cacheDir)
	if err != nil {
		t.Fatal(err)
	}
	defer cache.Close()
	if err := os.WriteFile(filepath.Join(home, "probe.c"), []byte("int probe(void) { return 0; }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	lib := &Library{
		name:           "probe",
		cflags:         func(string, string) []string { return nil },
		sourceDir:      func() string { return home },
		librarySources: func(string, bool) ([]string, error) { return []string{"probe.c"}, nil },
	}
	config := &compileopts.Config{
		Options: &compileopts.Options{},
		Target:  &compileopts.TargetSpec{Triple: triple, GOOS: "linux", GOARCH: "amd64"},
	}
	input, err := lib.cacheInput(config)
	if err != nil {
		t.Fatal(err)
	}
	config.LibraryKeys = map[string]string{"probe": input.key()}
	_, abort, err := lib.load(cache, config, t.TempDir(), input)
	if err != nil {
		t.Fatal(err)
	}
	defer abort()
	other := flock.New(filepath.Join(cacheDir, filepath.Base(config.LibraryPath("probe"))+".lock"))
	locked, err := other.TryLock()
	if err != nil {
		t.Fatal(err)
	}
	if locked {
		other.Unlock()
		t.Fatal("another process could lock the library while it was being built")
	}
	abort()
	locked, err = other.TryLock()
	if err != nil {
		t.Fatal(err)
	}
	if !locked {
		t.Fatal("the library lock was not released")
	}
	other.Unlock()
}

func TestLibraryCacheProgPartialHit(t *testing.T) {
	storeDir := t.TempDir()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", home)
	t.Setenv("LocalAppData", home)
	t.Setenv("GOCACHEPROG", quoteCacheProgArgs(os.Args[0], "cacheprog", storeDir))

	sourceDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(sourceDir, "lib.c"), []byte("int libfn(void) { return 1; }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sourceDir, "crt1.c"), []byte("int _start(void) { return 0; }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	lib := &Library{
		name:           "probe",
		cflags:         func(string, string) []string { return nil },
		sourceDir:      func() string { return sourceDir },
		librarySources: func(string, bool) ([]string, error) { return []string{"lib.c"}, nil },
		crt1Source:     "crt1.c",
	}
	config := &compileopts.Config{
		Options: &compileopts.Options{Opt: "z"},
		Target:  &compileopts.TargetSpec{Triple: "x86_64-unknown-linux-gnu", GOOS: "linux", GOARCH: "amd64"},
	}
	input, err := lib.cacheInput(config)
	if err != nil {
		t.Fatal(err)
	}
	config.LibraryKeys = map[string]string{lib.name: input.key()}

	// Full build populates both lib-crt1 and lib in GOCACHEPROG.
	cache, err := newBuildCache(goenv.Get("GOCACHE"))
	if err != nil {
		t.Fatal(err)
	}
	jobs, abort, err := lib.load(cache, config, t.TempDir(), input)
	if err != nil {
		t.Fatal(err)
	}
	if err := runJobs(&compileJob{dependencies: jobs}, make(chan struct{}, 1)); err != nil {
		abort()
		t.Fatal(err)
	}
	abort()
	if len(jobs) != 2 {
		t.Fatalf("library jobs = %d, want 2", len(jobs))
	}
	crt1Path, archivePath := jobs[0].result, jobs[1].result
	if err := cache.Close(); err != nil {
		t.Fatal(err)
	}

	// Evict only the archive from GOCACHEPROG and verify partial hit rebuilds only lib.a.
	if err := os.Remove(archivePath); err != nil {
		t.Fatal(err)
	}
	cache2, err := newBuildCache(goenv.Get("GOCACHE"))
	if err != nil {
		t.Fatal(err)
	}
	defer cache2.Close()
	jobs2, abort2, err := lib.load(cache2, config, t.TempDir(), input)
	if err != nil {
		t.Fatal(err)
	}
	defer abort2()
	if len(jobs2) != 2 {
		t.Fatalf("partial hit jobs = %d, want 2", len(jobs2))
	}
	if jobs2[0].result != crt1Path {
		t.Fatalf("crt1 was not reused from cache: got %q, want %q", jobs2[0].result, crt1Path)
	}
	if err := runJobs(&compileJob{dependencies: jobs2}, make(chan struct{}, 1)); err != nil {
		t.Fatal(err)
	}
	if jobs2[1].result == "" {
		t.Fatal("rebuilt archive job produced empty result")
	}

	// Evict only crt1 and verify partial hit rebuilds only crt1.o.
	if err := os.Remove(crt1Path); err != nil {
		t.Fatal(err)
	}
	jobs3, abort3, err := lib.load(cache2, config, t.TempDir(), input)
	if err != nil {
		t.Fatal(err)
	}
	defer abort3()
	if len(jobs3) != 2 {
		t.Fatalf("partial hit jobs = %d, want 2", len(jobs3))
	}
	if jobs3[1].result != jobs2[1].result {
		t.Fatalf("archive was not reused from cache: got %q, want %q", jobs3[1].result, jobs2[1].result)
	}
	if err := runJobs(&compileJob{dependencies: jobs3}, make(chan struct{}, 1)); err != nil {
		t.Fatal(err)
	}
	if jobs3[0].result == "" {
		t.Fatal("rebuilt crt1 job produced empty result")
	}
}
