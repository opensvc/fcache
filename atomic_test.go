package fcache

import (
	"bytes"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A reader of a file rewritten meanwhile finds a whole version of it, never
// a part.
func TestWriteFileAtomicReadersSeeWholeFiles(t *testing.T) {
	name := filepath.Join(t.TempDir(), "vgs.out")
	a := bytes.Repeat([]byte("a"), 1<<20)
	b := bytes.Repeat([]byte("b"), 1<<19)
	require.NoError(t, writeFileAtomic(name, a, 0600))

	var wg sync.WaitGroup
	done := make(chan struct{})
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 200; i++ {
			data := a
			if i%2 == 0 {
				data = b
			}
			if err := writeFileAtomic(name, data, 0600); err != nil {
				t.Error(err)
				break
			}
		}
		close(done)
	}()
	for reading := true; reading; {
		select {
		case <-done:
			reading = false
		default:
		}
		got, err := os.ReadFile(name)
		require.NoError(t, err)
		if !bytes.Equal(got, a) && !bytes.Equal(got, b) {
			t.Fatalf("read a part of a file: %d bytes", len(got))
		}
	}
	wg.Wait()
	fi, err := os.Stat(name)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0600), fi.Mode().Perm())
}

// A write failing leaves the file as it was, and no temporary file.
func TestWriteFileAtomicFailing(t *testing.T) {
	dir := t.TempDir()
	// A directory not empty at the name: the rename fails.
	name := filepath.Join(dir, "vgs.out")
	require.NoError(t, os.MkdirAll(filepath.Join(name, "x"), 0700))
	assert.Error(t, writeFileAtomic(name, []byte("data"), 0600))
	l, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Len(t, l, 1, "no temporary file left")
	assert.Equal(t, "vgs.out", l[0].Name())

	// A directory missing: nothing written.
	assert.Error(t, writeFileAtomic(filepath.Join(dir, "missing", "vgs.out"), []byte("data"), 0600))
}

// A cache file written by Output is read back whole, with no temporary file
// left beside it.
func TestOutputWritesAtomically(t *testing.T) {
	dir := t.TempDir()
	want := []byte("out\n")
	out, err := Output(outputterFunc(func() ([]byte, error) { return want, nil }), "vgs", dir, 0, newMockLock())
	require.NoError(t, err)
	assert.Equal(t, want, out)
	l, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Len(t, l, 1)
	assert.Equal(t, "vgs.out", l[0].Name())
	got, err := os.ReadFile(filepath.Join(dir, "vgs.out"))
	require.NoError(t, err)
	assert.Equal(t, want, got)
}

type outputterFunc func() ([]byte, error)

func (f outputterFunc) Output() ([]byte, error) { return f() }
