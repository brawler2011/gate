//go:build integration
// +build integration

package integration

import (
	"bytes"
	"context"
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestS3ClientOperations(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s3Client, bucket := newSeaweedBackedS3Storage(t)

	testContent := []byte("Hello, S3!")
	testKey := "test-file.txt"
	err := s3Client.UploadFile(ctx, bucket, testKey, bytes.NewReader(testContent), "text/plain")
	require.NoError(t, err)

	body, _, err := s3Client.DownloadFile(ctx, bucket, testKey, nil)
	require.NoError(t, err)
	defer body.Close()

	downloadedContent, err := io.ReadAll(body)
	require.NoError(t, err)
	assert.Equal(t, testContent, downloadedContent)

	keys, err := s3Client.ListFiles(ctx, bucket, "")
	require.NoError(t, err)
	assert.Contains(t, keys, testKey)

	err = s3Client.DeleteFile(ctx, bucket, testKey)
	require.NoError(t, err)

	keys, err = s3Client.ListFiles(ctx, bucket, "")
	require.NoError(t, err)
	assert.NotContains(t, keys, testKey)
}
