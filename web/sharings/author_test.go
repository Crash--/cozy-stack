package sharings_test

import (
	"sync"
	"testing"

	"github.com/cozy/cozy-stack/model/vfs"
	"github.com/cozy/cozy-stack/pkg/prefixer"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A member who writes in a shared drive reaches the instance of the owner by
// the proxy: the file events name the member besides the owner.
func TestAWriteOfAMemberInASharedDriveNamesTheMember(t *testing.T) {
	if testing.Short() {
		t.Skip("an instance is required for this test: test skipped due to the use of --short flag")
	}
	env := setupSharedDrivesEnv(t)
	eA, eB, _ := env.createClients(t)

	var mu sync.Mutex
	authors := map[string]*vfs.Author{}
	prev := vfs.FileChanged
	vfs.FileChanged = func(db prefixer.Prefixer, olddoc, newdoc *vfs.FileDoc) {
		if olddoc == nil && newdoc != nil {
			mu.Lock()
			authors[newdoc.DocName] = newdoc.Author()
			mu.Unlock()
		}
		prev(db, olddoc, newdoc)
	}
	t.Cleanup(func() { vfs.FileChanged = prev })

	eB.POST("/sharings/drives/"+env.firstSharingID+"/"+env.productDirID).
		WithQuery("Name", "by-betty.txt").WithQuery("Type", "file").
		WithHeader("Content-Type", "text/plain").
		WithHeader("Authorization", "Bearer "+env.bettyToken).
		WithBytes([]byte("foo")).Expect().Status(201)
	eA.POST("/files/"+env.productDirID).
		WithQuery("Name", "by-owner.txt").WithQuery("Type", "file").
		WithHeader("Content-Type", "text/plain").
		WithHeader("Authorization", "Bearer "+env.acmeToken).
		WithBytes([]byte("foo")).Expect().Status(201)

	mu.Lock()
	defer mu.Unlock()
	require.Contains(t, authors, "by-betty.txt")
	require.NotNil(t, authors["by-betty.txt"], "the write of the member names the member")
	assert.Equal(t, "betty@example.net", authors["by-betty.txt"].Email)
	assert.NotEmpty(t, authors["by-betty.txt"].Instance, "the instance of the member in the sharing")
	require.Contains(t, authors, "by-owner.txt")
	assert.Nil(t, authors["by-owner.txt"], "the write of the owner names no author")
}
