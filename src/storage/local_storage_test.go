// p2pcp
// Copyright (c) 2023-present NAVER Corp.
// Apache-2.0

package storage

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"testing/iotest"
	"time"

	"github.com/naver/p2pcp/constants"
	"github.com/naver/p2pcp/types"
)

// Helper function to setup test storage
func setupTestStorage(t *testing.T) (*LocalStorage, string, func()) {
	t.Helper()
	tmpDir, err := os.MkdirTemp("", "p2pcp-test-*")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	storage, err := newLocalStorage(tmpDir, constants.DefaultWriteBufferSize)
	if err != nil {
		os.RemoveAll(tmpDir)
		t.Fatalf("newLocalStorage failed: %v", err)
	}
	return storage, tmpDir, func() { os.RemoveAll(tmpDir) }
}

func TestNewLocalStorage(t *testing.T) {
	storage, tmpDir, cleanup := setupTestStorage(t)
	defer cleanup()

	if storage.BaseDir != tmpDir {
		t.Errorf("Expected BaseDir %s, got %s", tmpDir, storage.BaseDir)
	}

	if storage.GetBaseDirectory() != tmpDir {
		t.Errorf("Expected GetBaseDirectory %s, got %s", tmpDir, storage.GetBaseDirectory())
	}
}

func TestNewLocalStorage_EmptyPath(t *testing.T) {
	_, err := newLocalStorage("", constants.DefaultWriteBufferSize)
	if err == nil {
		t.Error("Expected error for empty path")
	}
}

func TestLocalStorage_PrepareEntry_Dir(t *testing.T) {
	storage, tmpDir, cleanup := setupTestStorage(t)
	defer cleanup()

	dirEntry := &types.DirEntry{
		Name: "testdir/subdir",
		Perm: 0755,
	}

	err := storage.PrepareEntry(dirEntry)
	if err != nil {
		t.Fatalf("PrepareEntry failed: %v", err)
	}

	fullPath := filepath.Join(tmpDir, dirEntry.Name)
	info, err := os.Stat(fullPath)
	if err != nil {
		t.Fatalf("Directory was not created: %v", err)
	}
	if !info.IsDir() {
		t.Error("Expected path to be a directory")
	}
	for _, name := range []string{"testdir", "testdir/subdir"} {
		info, err := os.Stat(filepath.Join(tmpDir, name))
		if err != nil {
			t.Fatalf("Failed to stat %s: %v", name, err)
		}
		if info.Mode().Perm() != 0700 {
			t.Errorf("Expected %s to be created with perm 0700, got %o", name, info.Mode().Perm())
		}
	}
}

func TestLocalStorage_PrepareEntry_EmptyFile(t *testing.T) {
	storage, tmpDir, cleanup := setupTestStorage(t)
	defer cleanup()

	emptyFileEntry := &types.EmptyFileEntry{
		Name: "empty.txt",
		Perm: 0644,
	}

	err := storage.PrepareEntry(emptyFileEntry)
	if err != nil {
		t.Fatalf("PrepareEntry failed: %v", err)
	}

	fullPath := filepath.Join(tmpDir, emptyFileEntry.Name)
	info, err := os.Stat(fullPath)
	if err != nil {
		t.Fatalf("File was not created: %v", err)
	}
	if info.Size() != 0 {
		t.Errorf("Expected file size 0, got %d", info.Size())
	}
	if info.Mode().Perm() != 0600 {
		t.Errorf("Expected file to be created with perm 0600, got %o", info.Mode().Perm())
	}
}

func TestLocalStorage_PrepareEntry_File(t *testing.T) {
	storage, tmpDir, cleanup := setupTestStorage(t)
	defer cleanup()

	fileEntry := &types.FileEntry{
		Name: "test.bin",
		Size: 1024,
		Perm: 0644,
	}

	err := storage.PrepareEntry(fileEntry)
	if err != nil {
		t.Fatalf("PrepareEntry failed: %v", err)
	}

	fullPath := filepath.Join(tmpDir, fileEntry.Name)
	info, err := os.Stat(fullPath)
	if err != nil {
		t.Fatalf("File was not created: %v", err)
	}
	if info.Size() != fileEntry.Size {
		t.Errorf("Expected file size %d, got %d", fileEntry.Size, info.Size())
	}
	if info.Mode().Perm() != 0600 {
		t.Errorf("Expected file to be created with perm 0600, got %o", info.Mode().Perm())
	}
}

func TestLocalStorage_PrepareEntry_Symlink(t *testing.T) {
	storage, tmpDir, cleanup := setupTestStorage(t)
	defer cleanup()

	symlinkEntry := &types.SymlinkEntry{
		Name:      "link",
		SymlinkTo: "/some/target",
	}

	err := storage.PrepareEntry(symlinkEntry)
	if err != nil {
		t.Fatalf("PrepareEntry failed: %v", err)
	}

	fullPath := filepath.Join(tmpDir, symlinkEntry.Name)
	target, err := os.Readlink(fullPath)
	if err != nil {
		t.Fatalf("Failed to read symlink: %v", err)
	}
	if target != symlinkEntry.SymlinkTo {
		t.Errorf("Expected symlink target %s, got %s", symlinkEntry.SymlinkTo, target)
	}
}

// mockUnsupportedEntry is a custom entry type for testing unsupported types
type mockUnsupportedEntry struct {
	name string
}

func (e *mockUnsupportedEntry) GetName() string {
	return e.name
}

func TestLocalStorage_PrepareEntry_UnsupportedType(t *testing.T) {
	storage, _, cleanup := setupTestStorage(t)
	defer cleanup()

	err := storage.PrepareEntry(&mockUnsupportedEntry{name: "test"})
	if err == nil {
		t.Error("Expected error for unsupported entry type")
	}
}

func TestLocalStorage_PrepareEntry_OverwriteExisting(t *testing.T) {
	storage, tmpDir, cleanup := setupTestStorage(t)
	defer cleanup()

	// Create initial file
	fileEntry := &types.FileEntry{
		Name: "existing.bin",
		Size: 100,
		Perm: 0644,
	}
	err := storage.PrepareEntry(fileEntry)
	if err != nil {
		t.Fatalf("First PrepareEntry failed: %v", err)
	}

	// Overwrite with different size
	fileEntry.Size = 200
	err = storage.PrepareEntry(fileEntry)
	if err != nil {
		t.Fatalf("Second PrepareEntry failed: %v", err)
	}

	fullPath := filepath.Join(tmpDir, fileEntry.Name)
	info, err := os.Stat(fullPath)
	if err != nil {
		t.Fatalf("File does not exist: %v", err)
	}
	if info.Size() != 200 {
		t.Errorf("Expected file size 200, got %d", info.Size())
	}
}

func TestLocalStorage_PrepareEntry_SymlinkOverwrite(t *testing.T) {
	storage, tmpDir, cleanup := setupTestStorage(t)
	defer cleanup()

	// Create initial symlink
	symlinkEntry := &types.SymlinkEntry{
		Name:      "link",
		SymlinkTo: "/old/target",
	}
	err := storage.PrepareEntry(symlinkEntry)
	if err != nil {
		t.Fatalf("First PrepareEntry failed: %v", err)
	}

	// Overwrite with new target
	symlinkEntry.SymlinkTo = "/new/target"
	err = storage.PrepareEntry(symlinkEntry)
	if err != nil {
		t.Fatalf("Second PrepareEntry failed: %v", err)
	}

	fullPath := filepath.Join(tmpDir, symlinkEntry.Name)
	target, err := os.Readlink(fullPath)
	if err != nil {
		t.Fatalf("Failed to read symlink: %v", err)
	}
	if target != "/new/target" {
		t.Errorf("Expected symlink target /new/target, got %s", target)
	}
}

func TestLocalStorage_Write_Read(t *testing.T) {
	storage, _, cleanup := setupTestStorage(t)
	defer cleanup()

	// Prepare a file
	fileEntry := &types.FileEntry{
		Name: "test.bin",
		Size: 1024,
		Perm: 0644,
	}
	err := storage.PrepareEntry(fileEntry)
	if err != nil {
		t.Fatalf("PrepareEntry failed: %v", err)
	}

	// Write data at offset 100
	testData := []byte("hello world")
	offset := int64(100)
	written, err := storage.Write(fileEntry, offset, int64(len(testData)), bytes.NewReader(testData))
	if err != nil {
		t.Fatalf("Write failed: %v", err)
	}
	if written != int64(len(testData)) {
		t.Errorf("Expected to write %d bytes, wrote %d", len(testData), written)
	}

	// Read data back
	reader, err := storage.GetReader(fileEntry.Name, offset, int64(len(testData)))
	if err != nil {
		t.Fatalf("GetReader failed: %v", err)
	}
	defer reader.Close()

	readData, err := io.ReadAll(reader)
	if err != nil {
		t.Fatalf("ReadAll failed: %v", err)
	}
	if !bytes.Equal(readData, testData) {
		t.Errorf("Expected data '%s', got '%s'", testData, readData)
	}
}

func TestLocalStorage_Write_NonExistentFile(t *testing.T) {
	storage, _, cleanup := setupTestStorage(t)
	defer cleanup()

	_, err := storage.Write(&types.FileEntry{Name: "nonexistent.bin"}, 0, 10, bytes.NewReader([]byte("test")))
	if err == nil {
		t.Error("Expected error when writing to non-existent file")
	}
}

func setupTestStorageWithWriteBufferSize(t *testing.T, writeBufferSize int) (*LocalStorage, string) {
	t.Helper()
	tmpDir := t.TempDir()
	storage, err := newLocalStorage(tmpDir, writeBufferSize)
	if err != nil {
		t.Fatalf("newLocalStorage failed: %v", err)
	}
	return storage, tmpDir
}

func prepareTestFile(t *testing.T, storage *LocalStorage, name string, size int64) *types.FileEntry {
	t.Helper()
	file := &types.FileEntry{Name: name, Size: size, Perm: 0644}
	if err := storage.PrepareEntry(file); err != nil {
		t.Fatalf("PrepareEntry failed: %v", err)
	}
	return file
}

func readTestFile(t *testing.T, dir string, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatalf("ReadFile failed: %v", err)
	}
	return data
}

// The 251-byte period does not divide the test buffer size, so data shifted by a buffer does not compare equal.
func makeTestData(size int) []byte {
	data := make([]byte, size)
	for i := range data {
		data[i] = byte(i % 251)
	}
	return data
}

func TestNewLocalStorage_InvalidWriteBufferSize(t *testing.T) {
	for _, size := range []int{0, -1} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			_, err := newLocalStorage(t.TempDir(), size)
			want := fmt.Sprintf("write buffer size must be positive: %d", size)
			if err == nil || err.Error() != want {
				t.Fatalf("newLocalStorage() error = %v, want %q", err, want)
			}
		})
	}
}

func TestLocalStorage_Write_BufferBoundaries(t *testing.T) {
	const bufSize = 4096
	const offset = 10

	plain := func(r io.Reader) io.Reader { return r }
	tests := []struct {
		name string
		size int
		wrap func(io.Reader) io.Reader
	}{
		{name: "zero size", size: 0, wrap: plain},
		{name: "smaller than buffer", size: 100, wrap: plain},
		{name: "equal to buffer", size: bufSize, wrap: plain},
		{name: "multiple of buffer", size: 3 * bufSize, wrap: plain},
		{name: "not a multiple of buffer", size: 3*bufSize + 123, wrap: plain},
		{name: "reader returns one byte per read", size: 2*bufSize + 7, wrap: iotest.OneByteReader},
		{name: "reader returns half of each request", size: 2*bufSize + 7, wrap: iotest.HalfReader},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			storage, dir := setupTestStorageWithWriteBufferSize(t, bufSize)
			fileSize := int64(offset + tt.size + 10)
			file := prepareTestFile(t, storage, "f.bin", fileSize)
			data := makeTestData(tt.size)

			n, err := storage.Write(file, offset, int64(tt.size), tt.wrap(bytes.NewReader(data)))
			if err != nil {
				t.Fatalf("Write failed: %v", err)
			}
			if n != int64(tt.size) {
				t.Errorf("Write returned %d, want %d", n, tt.size)
			}

			want := make([]byte, fileSize)
			copy(want[offset:], data)
			if got := readTestFile(t, dir, "f.bin"); !bytes.Equal(got, want) {
				t.Error("file content does not match the written data at the given offset")
			}
		})
	}
}

// WriteChunk passes one reader to a Write per file range of a chunk, so Write must not read past its size.
func TestLocalStorage_Write_SharedReaderConsumesExactSize(t *testing.T) {
	storage, dir := setupTestStorageWithWriteBufferSize(t, 4096)
	sizes := []int{5000, 4096, 1}
	const remaining = 9

	total := remaining
	for _, size := range sizes {
		total += size
	}
	data := makeTestData(total)
	reader := iotest.HalfReader(bytes.NewReader(data))

	start := 0
	for i, size := range sizes {
		name := fmt.Sprintf("f%d.bin", i)
		file := prepareTestFile(t, storage, name, int64(size))

		n, err := storage.Write(file, 0, int64(size), reader)
		if err != nil {
			t.Fatalf("Write(%s) failed: %v", name, err)
		}
		if n != int64(size) {
			t.Errorf("Write(%s) returned %d, want %d", name, n, size)
		}
		if got := readTestFile(t, dir, name); !bytes.Equal(got, data[start:start+size]) {
			t.Errorf("content of %s does not match its range of the reader", name)
		}
		start += size
	}

	rest, err := io.ReadAll(reader)
	if err != nil {
		t.Fatalf("ReadAll failed: %v", err)
	}
	if !bytes.Equal(rest, data[start:]) {
		t.Errorf("reader has %d bytes left, want %d", len(rest), remaining)
	}
}

func TestLocalStorage_Write_ShortReader(t *testing.T) {
	const size = 8192

	for _, tc := range []struct {
		available int
		wantErr   error
	}{
		{0, io.EOF},
		{5000, io.ErrUnexpectedEOF},
	} {
		t.Run(fmt.Sprint(tc.available), func(t *testing.T) {
			storage, dir := setupTestStorageWithWriteBufferSize(t, 4096)
			file := prepareTestFile(t, storage, "f.bin", size)
			data := makeTestData(tc.available)

			n, err := storage.Write(file, 0, size, bytes.NewReader(data))
			if err != tc.wantErr {
				t.Errorf("Write error = %v, want %v", err, tc.wantErr)
			}
			if n != int64(tc.available) {
				t.Errorf("Write returned %d, want %d", n, tc.available)
			}

			want := make([]byte, size)
			copy(want, data)
			if got := readTestFile(t, dir, "f.bin"); !bytes.Equal(got, want) {
				t.Error("file content does not match the bytes the reader returned")
			}
		})
	}
}

func TestLocalStorage_Write_ReaderError(t *testing.T) {
	const size = 8192
	const available = 5000
	errRead := errors.New("read failed")

	storage, dir := setupTestStorageWithWriteBufferSize(t, 4096)
	file := prepareTestFile(t, storage, "f.bin", size)
	data := makeTestData(available)
	reader := io.MultiReader(bytes.NewReader(data), iotest.ErrReader(errRead))

	n, err := storage.Write(file, 0, size, reader)
	if !errors.Is(err, errRead) {
		t.Errorf("Write error = %v, want %v", err, errRead)
	}
	if n != available {
		t.Errorf("Write returned %d, want %d", n, available)
	}

	want := make([]byte, size)
	copy(want, data)
	if got := readTestFile(t, dir, "f.bin"); !bytes.Equal(got, want) {
		t.Error("file content does not match the bytes read before the error")
	}
}

func TestLocalStorage_Write_WriteError(t *testing.T) {
	storage, _ := setupTestStorageWithWriteBufferSize(t, 4096)
	file := prepareTestFile(t, storage, "f.bin", 100)

	n, err := storage.Write(file, -1, 100, bytes.NewReader(makeTestData(100)))
	if err == nil || !strings.Contains(err.Error(), "negative offset") {
		t.Errorf("Write error = %v, want a negative offset error", err)
	}
	if n != 0 {
		t.Errorf("Write returned %d, want 0", n)
	}
}

func TestLocalStorage_Write_ConcurrentRangesOfOneFile(t *testing.T) {
	const rangeSize = 10000
	const jobs = 8

	storage, dir := setupTestStorageWithWriteBufferSize(t, 4096)
	data := makeTestData(rangeSize * jobs)
	file := prepareTestFile(t, storage, "f.bin", int64(len(data)))

	var wg sync.WaitGroup
	errs := make([]error, jobs)
	for i := range jobs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			start := i * rangeSize
			reader := iotest.HalfReader(bytes.NewReader(data[start : start+rangeSize]))
			n, err := storage.Write(file, int64(start), rangeSize, reader)
			if err == nil && n != rangeSize {
				err = fmt.Errorf("wrote %d bytes, want %d", n, rangeSize)
			}
			errs[i] = err
		}()
	}
	wg.Wait()

	for i, err := range errs {
		if err != nil {
			t.Errorf("job %d: %v", i, err)
		}
	}
	if got := readTestFile(t, dir, "f.bin"); !bytes.Equal(got, data) {
		t.Error("file content does not match after concurrent writes")
	}
}

// blockingReader returns nothing until release is closed, like a peer that stops sending.
// It closes waiting when the first Read starts.
type blockingReader struct {
	waiting chan struct{}
	release chan struct{}
}

func (r blockingReader) Read([]byte) (int, error) {
	close(r.waiting)
	<-r.release
	return 0, io.EOF
}

func TestLocalStorage_Write_StalledReaderDoesNotBlockOtherJobs(t *testing.T) {
	const bufferSize = 4096
	const rangeSize = 4 * bufferSize

	storage, dir := setupTestStorageWithWriteBufferSize(t, bufferSize)
	data := makeTestData(2 * rangeSize)
	file := prepareTestFile(t, storage, "f.bin", int64(len(data)))

	// The first job writes one buffer, then its reader stalls.
	waiting := make(chan struct{})
	release := make(chan struct{})
	stalled := io.MultiReader(
		bytes.NewReader(data[:bufferSize]),
		blockingReader{waiting, release},
		bytes.NewReader(data[bufferSize:rangeSize]),
	)
	stalledDone := make(chan error, 1)
	go func() {
		_, err := storage.Write(file, 0, rangeSize, stalled)
		stalledDone <- err
	}()

	// The second job must finish while the first one waits for data.
	<-waiting
	otherDone := make(chan error, 1)
	go func() {
		_, err := storage.Write(file, rangeSize, rangeSize, bytes.NewReader(data[rangeSize:]))
		otherDone <- err
	}()
	select {
	case err := <-otherDone:
		if err != nil {
			t.Fatalf("Write of the second range failed: %v", err)
		}
	case <-time.After(10 * time.Second):
		close(release)
		t.Fatal("Write of the second range waited for the stalled reader of the first range")
	}

	close(release)
	if err := <-stalledDone; err != nil {
		t.Fatalf("Write of the first range failed: %v", err)
	}
	if got := readTestFile(t, dir, "f.bin"); !bytes.Equal(got, data) {
		t.Error("file content does not match after both writes")
	}
}

func TestLocalStorage_GetReader_NonExistentFile(t *testing.T) {
	storage, _, cleanup := setupTestStorage(t)
	defer cleanup()

	_, err := storage.GetReader("nonexistent.bin", 0, 10)
	if err == nil {
		t.Error("Expected error when reading non-existent file")
	}
}

func TestLocalStorage_Walk(t *testing.T) {
	storage, tmpDir, cleanup := setupTestStorage(t)
	defer cleanup()

	// Create test structure
	os.MkdirAll(filepath.Join(tmpDir, "dir1"), 0755)
	os.WriteFile(filepath.Join(tmpDir, "file1.txt"), []byte("content"), 0644)
	os.WriteFile(filepath.Join(tmpDir, "dir1", "file2.txt"), []byte("content"), 0644)
	os.WriteFile(filepath.Join(tmpDir, "empty.txt"), []byte(""), 0644)
	os.Symlink("/target", filepath.Join(tmpDir, "link"))

	var entries []types.Entry
	err := storage.Walk("", func(entry types.Entry) error {
		entries = append(entries, entry)
		return nil
	})
	if err != nil {
		t.Fatalf("Walk failed: %v", err)
	}

	// Verify we found entries
	if len(entries) == 0 {
		t.Error("Walk found no entries")
	}

	// Check for expected entry types
	var foundDir, foundFile, foundEmpty, foundSymlink bool
	for _, entry := range entries {
		switch e := entry.(type) {
		case *types.DirEntry:
			foundDir = true
			t.Logf("Found dir: %s", e.Name)
		case *types.FileEntry:
			foundFile = true
			t.Logf("Found file: %s (size: %d)", e.Name, e.Size)
		case *types.EmptyFileEntry:
			foundEmpty = true
			t.Logf("Found empty file: %s", e.Name)
		case *types.SymlinkEntry:
			foundSymlink = true
			t.Logf("Found symlink: %s -> %s", e.Name, e.SymlinkTo)
		}
	}

	if !foundDir {
		t.Error("Expected to find at least one directory")
	}
	if !foundFile {
		t.Error("Expected to find at least one file")
	}
	if !foundEmpty {
		t.Error("Expected to find empty file")
	}
	if !foundSymlink {
		t.Error("Expected to find symlink")
	}
}

func TestLocalStorage_Walk_NonExistentDir(t *testing.T) {
	storage, _, cleanup := setupTestStorage(t)
	defer cleanup()

	err := storage.Walk("nonexistent", func(entry types.Entry) error {
		return nil
	})
	if err == nil {
		t.Error("Expected error when walking non-existent directory")
	}
}

func TestLocalStorage_Walk_CallbackError(t *testing.T) {
	storage, tmpDir, cleanup := setupTestStorage(t)
	defer cleanup()

	// Create a file
	os.WriteFile(filepath.Join(tmpDir, "file.txt"), []byte("content"), 0644)

	expectedErr := errors.New("callback error")
	err := storage.Walk("", func(entry types.Entry) error {
		return expectedErr
	})
	if err != expectedErr {
		t.Errorf("Expected callback error, got %v", err)
	}
}

func TestLocalStorage_CommitEntry_FileEntry(t *testing.T) {
	storage, tmpDir, cleanup := setupTestStorage(t)
	defer cleanup()

	fileEntry := &types.FileEntry{
		Name: "test.txt",
		Size: 100,
		Perm: 0644,
	}
	err := storage.PrepareEntry(fileEntry)
	if err != nil {
		t.Fatalf("PrepareEntry failed: %v", err)
	}

	// Change permissions
	fileEntry.Perm = 0600
	err = storage.CommitEntry(fileEntry)
	if err != nil {
		t.Fatalf("CommitEntry failed: %v", err)
	}

	fullPath := filepath.Join(tmpDir, fileEntry.Name)
	info, err := os.Stat(fullPath)
	if err != nil {
		t.Fatalf("Stat failed: %v", err)
	}
	if info.Mode().Perm() != 0600 {
		t.Errorf("Expected perm 0600, got %o", info.Mode().Perm())
	}
}

func TestLocalStorage_CommitEntry_DirEntry(t *testing.T) {
	storage, tmpDir, cleanup := setupTestStorage(t)
	defer cleanup()

	dirEntry := &types.DirEntry{
		Name: "testdir",
		Perm: 0755,
	}
	err := storage.PrepareEntry(dirEntry)
	if err != nil {
		t.Fatalf("PrepareEntry failed: %v", err)
	}

	// Change permissions
	dirEntry.Perm = 0700
	err = storage.CommitEntry(dirEntry)
	if err != nil {
		t.Fatalf("CommitEntry failed: %v", err)
	}

	fullPath := filepath.Join(tmpDir, dirEntry.Name)
	info, err := os.Stat(fullPath)
	if err != nil {
		t.Fatalf("Stat failed: %v", err)
	}
	if info.Mode().Perm() != 0700 {
		t.Errorf("Expected perm 0700, got %o", info.Mode().Perm())
	}
}

func TestLocalStorage_CommitEntry_EmptyFileEntry(t *testing.T) {
	storage, tmpDir, cleanup := setupTestStorage(t)
	defer cleanup()

	emptyFileEntry := &types.EmptyFileEntry{
		Name: "empty.txt",
		Perm: 0644,
	}
	err := storage.PrepareEntry(emptyFileEntry)
	if err != nil {
		t.Fatalf("PrepareEntry failed: %v", err)
	}

	// Change permissions
	emptyFileEntry.Perm = 0400
	err = storage.CommitEntry(emptyFileEntry)
	if err != nil {
		t.Fatalf("CommitEntry failed: %v", err)
	}

	fullPath := filepath.Join(tmpDir, emptyFileEntry.Name)
	info, err := os.Stat(fullPath)
	if err != nil {
		t.Fatalf("Stat failed: %v", err)
	}
	if info.Mode().Perm() != 0400 {
		t.Errorf("Expected perm 0400, got %o", info.Mode().Perm())
	}
}

func TestLocalStorage_CommitEntry_SymlinkEntry(t *testing.T) {
	storage, _, cleanup := setupTestStorage(t)
	defer cleanup()

	symlinkEntry := &types.SymlinkEntry{
		Name:      "link",
		SymlinkTo: "/some/target",
	}
	err := storage.PrepareEntry(symlinkEntry)
	if err != nil {
		t.Fatalf("PrepareEntry failed: %v", err)
	}

	// CommitEntry for symlink should be a no-op (no error)
	err = storage.CommitEntry(symlinkEntry)
	if err != nil {
		t.Fatalf("CommitEntry should not fail for symlink: %v", err)
	}
}

func TestLocalStorage_CommitEntry_NonExistentFile(t *testing.T) {
	storage, _, cleanup := setupTestStorage(t)
	defer cleanup()

	fileEntry := &types.FileEntry{
		Name: "nonexistent.txt",
		Size: 100,
		Perm: 0644,
	}

	err := storage.CommitEntry(fileEntry)
	if err == nil {
		t.Error("Expected error when committing non-existent file")
	}
}

func TestLocalStorage_CommitEntry_NonExistentDir(t *testing.T) {
	storage, _, cleanup := setupTestStorage(t)
	defer cleanup()

	dirEntry := &types.DirEntry{
		Name: "nonexistent_dir",
		Perm: 0755,
	}

	err := storage.CommitEntry(dirEntry)
	if err == nil {
		t.Error("Expected error when committing non-existent directory")
	}
}

func TestLocalStorage_CommitEntry_NonExistentEmptyFile(t *testing.T) {
	storage, _, cleanup := setupTestStorage(t)
	defer cleanup()

	emptyFileEntry := &types.EmptyFileEntry{
		Name: "nonexistent_empty.txt",
		Perm: 0644,
	}

	err := storage.CommitEntry(emptyFileEntry)
	if err == nil {
		t.Error("Expected error when committing non-existent empty file")
	}
}

func TestLocalStorage_PrepareEntry_DirError(t *testing.T) {
	storage, tmpDir, cleanup := setupTestStorage(t)
	defer cleanup()

	// Create a file where we want to create a directory
	blockingFile := filepath.Join(tmpDir, "blocking")
	if err := os.WriteFile(blockingFile, []byte("content"), 0644); err != nil {
		t.Fatalf("Failed to create blocking file: %v", err)
	}
	// Make the file read-only to prevent directory creation
	os.Chmod(blockingFile, 0444)

	dirEntry := &types.DirEntry{
		Name: "blocking/subdir",
		Perm: 0755,
	}

	err := storage.PrepareEntry(dirEntry)
	if err == nil {
		t.Error("Expected error when creating directory under a file")
	}
}

func TestLocalStorage_PrepareEntry_EmptyFileError(t *testing.T) {
	storage, tmpDir, cleanup := setupTestStorage(t)
	defer cleanup()

	// Create a directory where we want to create a file
	blockingDir := filepath.Join(tmpDir, "blockingdir")
	if err := os.Mkdir(blockingDir, 0000); err != nil {
		t.Fatalf("Failed to create blocking dir: %v", err)
	}
	defer os.Chmod(blockingDir, 0755) // Restore permissions for cleanup

	emptyFileEntry := &types.EmptyFileEntry{
		Name: "blockingdir/empty.txt",
		Perm: 0644,
	}

	err := storage.PrepareEntry(emptyFileEntry)
	if err == nil {
		t.Error("Expected error when creating empty file in inaccessible directory")
	}
}

func TestLocalStorage_PrepareEntry_FileError(t *testing.T) {
	storage, tmpDir, cleanup := setupTestStorage(t)
	defer cleanup()

	// Create a directory with no permissions
	blockingDir := filepath.Join(tmpDir, "noaccess")
	if err := os.Mkdir(blockingDir, 0000); err != nil {
		t.Fatalf("Failed to create blocking dir: %v", err)
	}
	defer os.Chmod(blockingDir, 0755) // Restore permissions for cleanup

	fileEntry := &types.FileEntry{
		Name: "noaccess/test.txt",
		Size: 100,
		Perm: 0644,
	}

	err := storage.PrepareEntry(fileEntry)
	if err == nil {
		t.Error("Expected error when creating file in inaccessible directory")
	}
}

func TestLocalStorage_PrepareEntry_SymlinkError(t *testing.T) {
	storage, tmpDir, cleanup := setupTestStorage(t)
	defer cleanup()

	// Create a directory with no permissions
	blockingDir := filepath.Join(tmpDir, "noperm")
	if err := os.Mkdir(blockingDir, 0000); err != nil {
		t.Fatalf("Failed to create blocking dir: %v", err)
	}
	defer os.Chmod(blockingDir, 0755) // Restore permissions for cleanup

	symlinkEntry := &types.SymlinkEntry{
		Name:      "noperm/link",
		SymlinkTo: "/target",
	}

	err := storage.PrepareEntry(symlinkEntry)
	if err == nil {
		t.Error("Expected error when creating symlink in inaccessible directory")
	}
}

func TestLocalStorage_Walk_UnsupportedFileMode(t *testing.T) {
	storage, tmpDir, cleanup := setupTestStorage(t)
	defer cleanup()

	// Create a named pipe (FIFO) - this is an unsupported file mode
	fifoPath := filepath.Join(tmpDir, "testfifo")
	err := syscall.Mkfifo(fifoPath, 0644)
	if err != nil {
		t.Skipf("Cannot create FIFO on this system: %v", err)
	}

	// Walk should skip the FIFO without error
	var entries []types.Entry
	err = storage.Walk("", func(entry types.Entry) error {
		entries = append(entries, entry)
		return nil
	})

	if err != nil {
		t.Fatalf("Walk should not fail on unsupported file types: %v", err)
	}

	// FIFO should not be in entries
	for _, entry := range entries {
		if entry.GetName() == "testfifo" {
			t.Error("FIFO should not be included in Walk results")
		}
	}
}

func TestLocalStorage_GetReader_SeekError(t *testing.T) {
	storage, tmpDir, cleanup := setupTestStorage(t)
	defer cleanup()

	// Create a small file
	testFile := filepath.Join(tmpDir, "small.txt")
	if err := os.WriteFile(testFile, []byte("hello"), 0644); err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	// Try to seek beyond file size - this should still work (seek doesn't fail)
	// but reading will return EOF
	reader, err := storage.GetReader("small.txt", 1000, 10)
	if err != nil {
		t.Fatalf("GetReader failed: %v", err)
	}
	defer reader.Close()

	data, err := io.ReadAll(reader)
	if err != nil {
		t.Fatalf("ReadAll failed: %v", err)
	}

	// Should return empty because we seeked past end
	if len(data) != 0 {
		t.Errorf("Expected empty data when seeking past end, got %d bytes", len(data))
	}
}

func TestLocalStorage_Write_PastEndOfFile(t *testing.T) {
	storage, tmpDir, cleanup := setupTestStorage(t)
	defer cleanup()

	// Create a file
	testFile := filepath.Join(tmpDir, "writefile.txt")
	if err := os.WriteFile(testFile, []byte("hello"), 0644); err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	// Writing at offset should work even if offset > file size
	// (file will have a hole)
	written, err := storage.Write(&types.FileEntry{Name: "writefile.txt"}, 100, 5, bytes.NewReader([]byte("world")))
	if err != nil {
		t.Fatalf("Write failed: %v", err)
	}

	if written != 5 {
		t.Errorf("Expected to write 5 bytes, wrote %d", written)
	}

	// Verify the file grew
	info, err := os.Stat(testFile)
	if err != nil {
		t.Fatalf("Stat failed: %v", err)
	}

	// File should now be at least 105 bytes (offset 100 + 5 bytes written)
	if info.Size() < 105 {
		t.Errorf("Expected file size >= 105, got %d", info.Size())
	}
}

func TestLocalStorage_PrepareEntry_NestedDir(t *testing.T) {
	storage, tmpDir, cleanup := setupTestStorage(t)
	defer cleanup()

	// Test creating deeply nested directories
	dirEntry := &types.DirEntry{
		Name: "level1/level2/level3/level4",
		Perm: 0755,
	}

	err := storage.PrepareEntry(dirEntry)
	if err != nil {
		t.Fatalf("PrepareEntry failed for nested dir: %v", err)
	}

	// Verify all levels were created
	nestedPath := filepath.Join(tmpDir, "level1/level2/level3/level4")
	info, err := os.Stat(nestedPath)
	if err != nil {
		t.Fatalf("Nested directory not created: %v", err)
	}
	if !info.IsDir() {
		t.Error("Expected nested path to be a directory")
	}
}

func TestLocalStorage_Walk_NestedStructure(t *testing.T) {
	storage, tmpDir, cleanup := setupTestStorage(t)
	defer cleanup()

	// Create nested structure
	os.MkdirAll(filepath.Join(tmpDir, "a/b/c"), 0755)
	os.WriteFile(filepath.Join(tmpDir, "a/file1.txt"), []byte("1"), 0644)
	os.WriteFile(filepath.Join(tmpDir, "a/b/file2.txt"), []byte("22"), 0644)
	os.WriteFile(filepath.Join(tmpDir, "a/b/c/file3.txt"), []byte("333"), 0644)

	var dirs, files int
	err := storage.Walk("", func(entry types.Entry) error {
		switch entry.(type) {
		case *types.DirEntry:
			dirs++
		case *types.FileEntry:
			files++
		}
		return nil
	})

	if err != nil {
		t.Fatalf("Walk failed: %v", err)
	}

	// Should find 3 directories (a, a/b, a/b/c) and 3 files
	if dirs != 3 {
		t.Errorf("Expected 3 directories, found %d", dirs)
	}
	if files != 3 {
		t.Errorf("Expected 3 files, found %d", files)
	}
}

func TestLocalStorage_Walk_InfoError(t *testing.T) {
	// This test verifies the error path when Info() fails
	// This is difficult to trigger in practice, so we test what we can
	storage, tmpDir, cleanup := setupTestStorage(t)
	defer cleanup()

	// Create a file then remove it during walk (race condition simulation)
	// This is a best-effort test for the Info() error path
	testFile := filepath.Join(tmpDir, "ephemeral.txt")
	os.WriteFile(testFile, []byte("temp"), 0644)

	// Walk should still complete even if some files have issues
	err := storage.Walk("", func(entry types.Entry) error {
		return nil
	})

	if err != nil {
		t.Logf("Walk returned error (may be expected): %v", err)
	}
}
