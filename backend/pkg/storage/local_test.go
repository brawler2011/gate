package storage

import (
	"bytes"
	"context"
	"errors"
	"github.com/stretchr/testify/assert"
	"io"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/require"
)

type failingReadSeeker struct {
	io.Reader
}

func (f failingReadSeeker) Seek(int64, int) (int64, error) { return 0, nil }

func TestLocalUploadFailurePreservesPreviousObject(t *testing.T) {
	ctx := context.Background()
	store := NewLocalStorage(t.TempDir())
	require.NoError(t, store.UploadFile(ctx, "bucket", "package.zip", strings.NewReader("complete object"), "application/zip"))
	original, _, err := store.DownloadFile(ctx, "bucket", "package.zip", nil)
	require.NoError(t, err)
	defer original.Close()
	failure := errors.New("interrupted reader")
	reader := failingReadSeeker{io.MultiReader(strings.NewReader("partial"), iotest.ErrReader(failure))}
	require.ErrorIs(t, store.UploadFile(ctx, "bucket", "package.zip", reader, "application/zip"), failure)
	fresh, _, err := store.DownloadFile(ctx, "bucket", "package.zip", nil)
	require.NoError(t, err)
	data, err := io.ReadAll(fresh)
	require.NoError(t, err)
	require.NoError(t, fresh.Close())
	require.Equal(t, "complete object", string(data))
	require.NoError(t, store.UploadFile(ctx, "bucket", "package.zip", strings.NewReader("replacement"), "application/zip"))
	data, err = io.ReadAll(original)
	require.NoError(t, err)
	require.Equal(t, "complete object", string(data), "an existing reader keeps its complete old object")
	objects, err := store.ListObjects(ctx, "bucket", "")
	require.NoError(t, err)
	require.Len(t, objects, 1)
	require.Equal(t, "package.zip", objects[0].Key)
}

func TestLocalStorageOperations(t *testing.T) {
	ctx := context.Background()

	baseDir := t.TempDir()

	localStorage := NewLocalStorage(baseDir)

	bucket := "test-bucket"

	err := localStorage.EnsureBucket(ctx, bucket)
	require.NoError(t, err)

	testContent := []byte("Hello, Local FS!")
	testKey := "test-file.txt"
	err = localStorage.UploadFile(ctx, bucket, testKey, bytes.NewReader(testContent), "text/plain")
	require.NoError(t, err)

	body, etag, err := localStorage.DownloadFile(ctx, bucket, testKey, nil)
	require.NoError(t, err)
	defer body.Close()

	downloadedContent, err := io.ReadAll(body)
	require.NoError(t, err)
	assert.Equal(t, testContent, downloadedContent)
	assert.NotEmpty(t, etag)

	_, _, err = localStorage.DownloadFile(ctx, bucket, testKey, &etag)
	require.ErrorIs(t, err, ErrNotModified)

	objects, err := localStorage.ListObjects(ctx, bucket, "")
	require.NoError(t, err)
	require.Len(t, objects, 1)
	assert.Equal(t, testKey, objects[0].Key)

	err = localStorage.DeleteFile(ctx, bucket, testKey)
	require.NoError(t, err)

	objects, err = localStorage.ListObjects(ctx, bucket, "")
	require.NoError(t, err)
	assert.Empty(t, objects)
}
