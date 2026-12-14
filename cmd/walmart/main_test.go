package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	walmart "github.com/eshaffer321/walmart-client-go/v2"
)

const (
	cookieStoreFilename = "cookies.json"
	goosWindows         = "windows"
)

func newTestExportClient(t *testing.T) (*walmart.WalmartClient, string) {
	t.Helper()

	dir := t.TempDir()
	storePath := filepath.Join(dir, cookieStoreFilename)
	curlPath := filepath.Join(dir, "curl.txt")
	curlData := "curl 'https://www.walmart.com/orders' -H 'cookie: CID=cid-val; SPID=spid-val; auth=auth-val'\n"
	require.NoError(t, os.WriteFile(curlPath, []byte(curlData), 0600))

	client, err := walmart.NewWalmartClient(walmart.ClientConfig{
		CookieDir: dir,
	})
	require.NoError(t, err)
	require.NoError(t, client.InitializeFromCurl(curlPath))

	return client, storePath
}

func TestExportCookiesCreatesOwnerOnlyFile(t *testing.T) {
	client, storePath := newTestExportClient(t)
	exportPath := filepath.Join(t.TempDir(), "exported-cookies.json")

	require.NoError(t, exportCookies(client, exportPath, storePath))

	if runtime.GOOS != goosWindows {
		info, err := os.Stat(exportPath)
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0600), info.Mode().Perm())
	}

	raw, err := os.ReadFile(exportPath)
	require.NoError(t, err)
	var exported map[string]string
	require.NoError(t, json.Unmarshal(raw, &exported))
	assert.Equal(t, "cid-val", exported["CID"])
	assert.Equal(t, "spid-val", exported["SPID"])
	assert.Equal(t, "auth-val", exported["auth"])
}

func TestExportCookiesTightensExistingFilePermissions(t *testing.T) {
	if runtime.GOOS == goosWindows {
		t.Skip("POSIX file mode bits are not enforced on Windows")
	}

	client, storePath := newTestExportClient(t)
	exportPath := filepath.Join(t.TempDir(), "existing-export.json")

	// Pre-create a world-readable file to verify export does not retain 0644 permissions.
	require.NoError(t, os.WriteFile(exportPath, []byte("placeholder"), 0644))
	require.NoError(t, os.Chmod(exportPath, 0644))

	require.NoError(t, exportCookies(client, exportPath, storePath))

	info, err := os.Stat(exportPath)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0600), info.Mode().Perm(), "existing export target must be tightened to 0600")
}

func TestExportCookiesRejectsCookieStorePath(t *testing.T) {
	client, storePath := newTestExportClient(t)

	originalStore, err := os.ReadFile(storePath)
	require.NoError(t, err)

	// Exact store path.
	err = exportCookies(client, storePath, storePath)
	require.Error(t, err)

	// Equivalent non-normalized path to the same store file.
	uncleanPath := filepath.Join(filepath.Dir(storePath), ".", cookieStoreFilename)
	err = exportCookies(client, uncleanPath, storePath)
	require.Error(t, err)

	afterStore, readErr := os.ReadFile(storePath)
	require.NoError(t, readErr)
	assert.Equal(t, originalStore, afterStore, "cookie store must not be overwritten by export")
}

func TestExportCookiesDoesNotFollowSymlinkTarget(t *testing.T) {
	if runtime.GOOS == goosWindows {
		t.Skip("symlink creation requires elevated privileges on Windows")
	}

	client, storePath := newTestExportClient(t)
	dir := t.TempDir()
	target := filepath.Join(dir, "victim.txt")
	require.NoError(t, os.WriteFile(target, []byte("keep-me"), 0644))

	linkPath := filepath.Join(dir, "exported-cookies.json")
	require.NoError(t, os.Symlink(target, linkPath))

	require.NoError(t, exportCookies(client, linkPath, storePath))

	// Original symlink target must remain untouched.
	targetData, err := os.ReadFile(target)
	require.NoError(t, err)
	assert.Equal(t, "keep-me", string(targetData))

	// Export path is now a regular owner-only file.
	info, err := os.Lstat(linkPath)
	require.NoError(t, err)
	assert.True(t, info.Mode().IsRegular())
	assert.Equal(t, os.FileMode(0600), info.Mode().Perm())
}

func TestExportCookiesRejectsSymlinkTraversalWhenStoreInitiallyAbsent(t *testing.T) {
	if runtime.GOOS == goosWindows {
		t.Skip("symlink creation requires elevated privileges on Windows")
	}

	client, storePath := newTestExportClient(t)
	storeDir := filepath.Dir(storePath)
	storeChild := filepath.Join(storeDir, "child")
	require.NoError(t, os.MkdirAll(storeChild, 0750))

	// Create else/link -> store/child and remove storePath so the store is
	// initially absent when the pre-save path check runs.
	otherDir := t.TempDir()
	linkPath := filepath.Join(otherDir, "link")
	require.NoError(t, os.Symlink(storeChild, linkPath))
	require.NoError(t, os.Remove(storePath))

	// Construct an uncleaned raw path so filepath.Abs collapses the traversal lexically before symlink resolution.
	rawTarget := linkPath + string(os.PathSeparator) + ".." + string(os.PathSeparator) + cookieStoreFilename

	err := exportCookies(client, rawTarget, storePath)
	require.Error(t, err)

	// Verify SaveCookies wrote the structured store and export did not overwrite it with a flat map.
	rawStore, readErr := os.ReadFile(storePath)
	require.NoError(t, readErr)
	var structured map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(rawStore, &structured))
	assert.Contains(t, structured, "cookies")
}
