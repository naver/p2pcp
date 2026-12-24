// p2pcp
// Copyright (c) 2023-present NAVER Corp.
// Apache-2.0

package storage

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"syscall"

	"github.com/naver/p2pcp/types"
	"github.com/naver/p2pcp/utils"
)

type LocalStorage struct {
	BaseDir string

	writeBufferPool sync.Pool
}

func newLocalStorage(path string, writeBufferSize int) (*LocalStorage, error) {
	if path == "" {
		return nil, fmt.Errorf("path cannot be empty")
	}
	if writeBufferSize <= 0 {
		return nil, fmt.Errorf("write buffer size must be positive: %d", writeBufferSize)
	}

	storage := LocalStorage{
		BaseDir: path,
		writeBufferPool: sync.Pool{
			New: func() any {
				buf := make([]byte, writeBufferSize)
				return &buf
			},
		},
	}

	return &storage, nil
}

func (storage *LocalStorage) GetBaseDirectory() string {
	return storage.BaseDir
}

func (storage *LocalStorage) Walk(path string, fn func(types.Entry) error) error {
	return scanLocalDirectory(filepath.Join(storage.BaseDir, path), "", fn)
}

func (storage *LocalStorage) Prepare() error {
	info, err := os.Stat(storage.BaseDir)
	if err == nil {
		// Path exists - use as-is if it's a writable directory
		if !info.IsDir() {
			return fmt.Errorf("destination path is not a directory: %s", storage.BaseDir)
		}
		if info.Mode().Perm()&0700 != 0700 {
			return fmt.Errorf("destination path requires read, write and execute permissions: %s", storage.BaseDir)
		}
		return nil
	}
	if !os.IsNotExist(err) {
		return err
	}
	// Path does not exist - create it
	return os.MkdirAll(storage.BaseDir, os.ModePerm)
}

// PrepareEntry creates entries owner-only: a download that stops early never reaches CommitEntry, which applies the source permissions.
func (storage *LocalStorage) PrepareEntry(entry types.Entry) error {
	fullPath := filepath.Join(storage.BaseDir, entry.GetName())

	switch e := entry.(type) {
	case *types.DirEntry:
		// Set directory permissions if the path already exists.
		os.Chmod(fullPath, 0700)

		err := os.MkdirAll(fullPath, 0700)
		if err != nil {
			utils.ErrorPrintf("Failed to create directory.: (%s) %s", e.Name, err.Error())
			return err
		}
		utils.DebugPrintf("Directory created.: %s", e.Name)

	case *types.SymlinkEntry:
		// Delete the symbolic link if it already exists.
		os.Remove(fullPath)

		err := os.Symlink(e.SymlinkTo, fullPath)
		if err != nil {
			utils.ErrorPrintf("Failed to create symbolic link.: (%s) %s", e.Name, err.Error())
			return err
		}
		utils.DebugPrintf("Symbolic link created.: %s -> %s", e.Name, e.SymlinkTo)

	case *types.EmptyFileEntry:
		err := func() error {
			// Set file permissions if the file already exists.
			os.Chmod(fullPath, 0600)

			// Files with a length of 0 do not require downloading; they only need to be created.
			localFile, err := os.OpenFile(fullPath, os.O_CREATE|os.O_TRUNC, 0600)
			if err != nil {
				return err
			}
			return localFile.Close()
		}()
		if err != nil {
			utils.ErrorPrintf("Failed to create empty file.: (%s) %s", e.Name, err.Error())
			return err
		}
		utils.DebugPrintf("Empty file created.: %s", e.Name)

	case *types.FileEntry:
		err := func() (err error) {
			// Set file permissions if the file already exists.
			os.Chmod(fullPath, 0600)

			var localFile *os.File
			localFile, err = os.OpenFile(fullPath, os.O_CREATE|os.O_RDWR, 0600)
			if err != nil {
				return err
			}
			defer func() {
				cerr := localFile.Close()
				if err == nil && cerr != nil {
					err = fmt.Errorf("close error: %w", cerr)
				}
			}()

			// Pre-create and resize the file to allocate space before transferring.
			return syscall.Ftruncate(int(localFile.Fd()), e.Size)
		}()
		if err != nil {
			utils.ErrorPrintf("Failed to create file.: (%s) %s", e.Name, err.Error())
			return err
		}

	default:
		return fmt.Errorf("unsupported entry type: %T", e)
	}

	return nil
}

func (storage *LocalStorage) CommitEntry(entry types.Entry) error {
	fullPath := filepath.Join(storage.BaseDir, entry.GetName())

	// Set permissions after transfer completion.
	// Directory permissions are applied at the end by iterating in reverse order.
	switch e := entry.(type) {
	case *types.DirEntry:
		err := os.Chmod(fullPath, e.Perm)
		if err != nil {
			return fmt.Errorf("failed to change directory permissions (%s): %s", e.Name, err.Error())
		}

	case *types.EmptyFileEntry:
		err := os.Chmod(fullPath, e.Perm)
		if err != nil {
			return fmt.Errorf("failed to change empty file permissions (%s): %s", e.Name, err.Error())
		}

	case *types.FileEntry:
		err := os.Chmod(fullPath, e.Perm)
		if err != nil {
			return fmt.Errorf("failed to change file permissions (%s): %s", e.Name, err.Error())
		}
	}

	return nil
}

func (storage *LocalStorage) Write(file *types.FileEntry, offset int64, size int64, reader io.Reader) (n int64, err error) {
	var f *os.File
	f, err = os.OpenFile(filepath.Join(storage.BaseDir, file.Name), os.O_WRONLY, os.ModePerm)
	if err != nil {
		return 0, err
	}

	defer func() {
		cerr := f.Close()
		if err == nil && cerr != nil {
			err = fmt.Errorf("close error: %w", cerr)
		}
	}()

	// ext4 and XFS hold the inode lock exclusively during each buffered write, so fewer, larger writes make jobs on one file wait less.
	// Jobs writing one file at the same time still contend on that lock, which can drive system CPU up sharply,
	// so they take turns on the file's own lock and only receive data in parallel.
	bufPtr := storage.writeBufferPool.Get().(*[]byte)
	defer storage.writeBufferPool.Put(bufPtr)
	buf := *bufPtr

	for n < size {
		m, rerr := io.ReadFull(reader, buf[:min(int64(len(buf)), size-n)])
		if m > 0 {
			file.LockWrite()
			w, werr := f.WriteAt(buf[:m], offset+n)
			file.UnlockWrite()
			n += int64(w)
			if werr != nil {
				return n, werr
			}
		}
		if rerr != nil {
			return n, rerr
		}
	}

	return n, nil
}

func (storage *LocalStorage) GetReader(name string, offset int64, size int64) (io.ReadCloser, error) {
	f, err := os.Open(filepath.Join(storage.BaseDir, name))
	if err != nil {
		return nil, err
	}

	_, err = f.Seek(offset, io.SeekStart)
	if err != nil {
		f.Close()
		return nil, err
	}

	type limitReadCloser struct {
		io.Reader
		io.Closer
	}

	return &limitReadCloser{
		Reader: io.LimitReader(f, size),
		Closer: f,
	}, nil
}

func scanLocalDirectory(dirSrc string, subDir string, fn func(types.Entry) error) error {
	target := filepath.Join(dirSrc, subDir)
	localFiles, err := os.ReadDir(target)
	if err != nil {
		return err
	}

	for _, localFile := range localFiles {
		name := filepath.Join(subDir, localFile.Name())
		info, err := localFile.Info()
		if err != nil {
			utils.ErrorPrintf("Failed to get file information.: (%s) %s", name, err.Error())
			return err
		}

		mode := info.Mode()
		if mode.IsDir() {
			err := scanLocalDirectory(dirSrc, name, fn)
			if err != nil {
				return err
			}
			err = fn(&types.DirEntry{Name: name, Perm: mode.Perm()})
			if err != nil {
				return err
			}
		} else if mode&os.ModeSymlink != 0 {
			symlinkTo, err := os.Readlink(filepath.Join(dirSrc, name))
			if err != nil {
				utils.ErrorPrintf("Failed to get symbolic link information.: (%s) %s", name, err.Error())
				return err
			}
			err = fn(&types.SymlinkEntry{Name: name, SymlinkTo: symlinkTo})
			if err != nil {
				return err
			}
		} else if mode.IsRegular() {
			size := info.Size()
			if size == 0 {
				err = fn(&types.EmptyFileEntry{Name: name, Perm: mode.Perm()})
				if err != nil {
					return err
				}
			} else {
				err = fn(&types.FileEntry{Name: name, Size: size, Perm: mode.Perm()})
				if err != nil {
					return err
				}
			}
		} else {
			utils.Printf("Unsupported file mode. Ignoring.: (%s) %d", name, mode)
			continue
		}
	}

	return nil
}
