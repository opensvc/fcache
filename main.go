// Package fcache provides named cache for functions results
//
// supported functions are:
//   - Output for OutPutters: Output() ([]byte, error)
//
// cache backend is filesystem directory, and functions are protected by a Lock/Unlock lock := func(name string) Locker
package fcache

import (
	"io/ioutil"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type (
	Locker interface {
		Lock(time.Duration, string) (err error)
		UnLock() (err error)
	}

	Outputter interface {
		Output() ([]byte, error)
	}
)

var (
	mkdirAll           = os.MkdirAll
	mkdirAllMaxRetries = 3
)

// Purge cache backend directory 'cacheDir'
func Purge(cacheDir string) (err error) {
	return os.RemoveAll(cacheDir)
}

// Output function returns previous o.Output() results named 'sig' from 'cacheDir', if not found in cache a new value
// is computed, and cache is updated.
//
// A lock object associated with 'sig' (created by function 'lockP') is used,
//
// When lock error:
//
//	Returns o.Output() (no update cache).
//
// When locked:
//
//	returns found cache entry associated with 'sig' from 'cacheDir'.
//	If entry is not present, it runs 'o.Output()'.
//	  In case of error during o.Output(), the error is returned and cache is not updated,
//	  else cache associated with 'sig' is updated and new cached value is returned.
//
// dir is created if absent, lockDuration is the maximum duration to wait for lock step.
func Output(o Outputter, sig string, dir string, lockDuration time.Duration, lockP func(name string) Locker) (out []byte, err error) {
	if err = mkdirAllRetry(dir); err != nil {
		return nil, err
	}
	sig = normalize(sig)
	lock := lockP(sig)
	if err = lock.Lock(lockDuration, "cache"); err != nil {
		return o.Output()
	}
	defer func(lock Locker) {
		_ = lock.UnLock()
	}(lock)
	outfile := cacheFile(dir, sig)
	if fileExist(outfile) {
		return ioutil.ReadFile(outfile)
	}
	out, err = o.Output()
	if err != nil {
		return nil, err
	}
	err = writeFileAtomic(outfile, out, 0600)
	return out, err
}

// writeFileAtomic writes data to the file name, through a temporary file of
// its directory renamed to name: a reader finds the whole data or no file,
// never a part of it, and a write failing or interrupted, as by a process
// killed or a filesystem full, leaves no part of it at name to be taken for
// a cached output. A temporary file left by a process killed is not a cache
// file, and goes with the cache directory.
//
// The data is not synced: a cache is not kept across a host crash.
func writeFileAtomic(name string, data []byte, perm os.FileMode) (err error) {
	f, err := os.CreateTemp(filepath.Dir(name), "."+filepath.Base(name)+".tmp-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer func() {
		if err != nil {
			_ = os.Remove(tmp)
		}
	}()
	if _, err = f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	if err = f.Chmod(perm); err != nil {
		_ = f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, name)
}

// Age returns the duration between the cache file modification time and now.
func Age(sig string, dir string, lockDuration time.Duration, lockP func(name string) Locker) (time.Duration, error) {
	sig = normalize(sig)
	lock := lockP(sig)
	if err := lock.Lock(lockDuration, "cache"); err != nil {
		return 0, err
	}
	defer func(lock Locker) {
		_ = lock.UnLock()
	}(lock)
	outfile := cacheFile(dir, sig)
	info, err := os.Stat(outfile)
	if err != nil {
		return 0, err
	}
	return time.Since(info.ModTime()), nil
}

func Clear(sig string, dir string, lockDuration time.Duration, lockP func(name string) Locker) error {
	sig = normalize(sig)
	lock := lockP(sig)
	if err := lock.Lock(lockDuration, "cache"); err != nil {
		return err
	}
	defer func(lock Locker) {
		_ = lock.UnLock()
	}(lock)
	outfile := cacheFile(dir, sig)
	if !fileExist(outfile) {
		return nil
	}
	return os.Remove(outfile)
}

func mkdirAllRetry(path string) (err error) {
	for i := 0; i < mkdirAllMaxRetries; i++ {
		if err = mkdirAll(path, 0700); err == nil {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	return
}

func cacheFile(cacheDir, name string) string {
	return filepath.Join(cacheDir, name) + ".out"
}

func fileExist(path string) bool {
	info, err := os.Stat(path)
	if os.IsNotExist(err) {
		return false
	}
	return !info.IsDir()
}

func normalize(name string) string {
	return strings.ReplaceAll(name, "/", "(slash)")
}
