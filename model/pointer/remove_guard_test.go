package pointer

import (
	"os"
	"testing"
	"time"

	"github.com/cozy/cozy-stack/model/instance"
	"github.com/cozy/cozy-stack/model/vfs"
	"github.com/cozy/cozy-stack/pkg/config/config"
	"github.com/cozy/cozy-stack/pkg/consts"
	"github.com/cozy/cozy-stack/tests/testutils"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A remove that names no file was read before the person last placed the
// pointer: it changes nothing. The service's own writes do not count, as the
// stack applies them after reading them.
func TestARemoveReadBeforeAPersonPlacedThePointer(t *testing.T) {
	if testing.Short() {
		t.Skip("an instance is required for this test: test skipped due to the use of --short flag")
	}
	config.UseTestFile(t)
	testutils.NeedCouchdb(t)
	inst := testutils.NewSetup(t, t.Name()).GetTestInstance()
	b := &Batch{App: "docs-side-service", Mime: "application/vnd.twake.docs", Folder: "Docs"}

	created := func(t *testing.T, externalID string, byApp string) *vfs.FileDoc {
		t.Helper()
		doc, err := vfs.NewFileDoc(externalID+".docs-note", consts.RootDirID, 0, nil, b.Mime, "", time.Now(), false, false, false, nil)
		require.NoError(t, err)
		doc.Metadata = vfs.Metadata{ExternalIDKey: externalID, ExternalAsOfKey: time.Now().Add(-time.Hour).UTC().Format(time.RFC3339Nano)}
		doc.CozyMetadata = vfs.NewCozyMetadata(inst.PageURL("/", nil))
		doc.CozyMetadata.CreatedByApp = byApp
		f, err := inst.VFS().CreateFile(doc, nil)
		require.NoError(t, err)
		require.NoError(t, f.Close())
		return doc
	}
	touched := func(t *testing.T, inst *instance.Instance, file *vfs.FileDoc) {
		t.Helper()
		newdoc := file.Clone().(*vfs.FileDoc)
		newdoc.CozyMetadata.UpdatedAt = time.Now()
		require.NoError(t, inst.VFS().UpdateFileDoc(file, newdoc))
	}
	remove := func(t *testing.T, externalID, fileID string, asOf time.Time) Outcome {
		t.Helper()
		outcome, err := Apply(b, &Item{Op: OpRemove, Instance: inst.Domain, ExternalID: externalID, FileID: fileID, AsOf: asOf})
		require.NoError(t, err)
		return outcome
	}
	exists := func(id string) bool {
		_, err := inst.VFS().FileByID(id)
		if err != nil && !os.IsNotExist(err) {
			require.NoError(t, err)
		}
		return err == nil
	}

	t.Run("APointerTheServiceCreatedAfterTheReadIsRemoved", func(t *testing.T) {
		read := time.Now().UTC()
		file := created(t, "made-by-service", b.App)
		assert.Equal(t, Done, remove(t, "made-by-service", "", read))
		assert.False(t, exists(file.ID()))
	})

	t.Run("APointerAPersonBroughtAfterTheReadStays", func(t *testing.T) {
		read := time.Now().UTC()
		file := created(t, "moved-in", "")
		assert.Equal(t, Stale, remove(t, "moved-in", "", read))
		assert.True(t, exists(file.ID()))
	})

	t.Run("APointerAPersonChangedAfterTheReadStays", func(t *testing.T) {
		file := created(t, "patched", b.App)
		read := time.Now().UTC()
		touched(t, inst, file)
		assert.Equal(t, Stale, remove(t, "patched", "", read))
		assert.True(t, exists(file.ID()))
	})

	t.Run("APointerAPersonChangedBeforeTheReadIsRemoved", func(t *testing.T) {
		file := created(t, "patched-before", b.App)
		touched(t, inst, file)
		read := time.Now().UTC()
		assert.Equal(t, Done, remove(t, "patched-before", "", read))
		assert.False(t, exists(file.ID()))
	})

	// A rename of a folder places no pointer: the folders are not looked at
	t.Run("APointerInAFolderAPersonRenamedAfterTheReadIsRemoved", func(t *testing.T) {
		dir, err := vfs.MkdirAll(inst.VFS(), "/Projects")
		require.NoError(t, err)
		doc, err := vfs.NewFileDoc("in-folder.docs-note", dir.ID(), 0, nil, b.Mime, "", time.Now(), false, false, false, nil)
		require.NoError(t, err)
		doc.Metadata = vfs.Metadata{ExternalIDKey: "in-folder", ExternalAsOfKey: time.Now().Add(-time.Hour).UTC().Format(time.RFC3339Nano)}
		doc.CozyMetadata = vfs.NewCozyMetadata(inst.PageURL("/", nil))
		doc.CozyMetadata.CreatedByApp = b.App
		f, err := inst.VFS().CreateFile(doc, nil)
		require.NoError(t, err)
		require.NoError(t, f.Close())
		read := time.Now().UTC()
		renamed := dir.Clone().(*vfs.DirDoc)
		renamed.CozyMetadata = vfs.NewCozyMetadata(inst.PageURL("/", nil))
		renamed.CozyMetadata.CreatedAt = dir.CreatedAt
		require.NoError(t, inst.VFS().UpdateDirDoc(dir, renamed))
		assert.Equal(t, Done, remove(t, "in-folder", "", read))
		assert.False(t, exists(doc.ID()))
	})

	// A pointer that arrived with no cozyMetadata, as a move between instances
	// makes it: the first write of the service is no change of a person
	t.Run("AServiceWriteAppliedAfterTheReadIsNoChangeOfAPerson", func(t *testing.T) {
		doc, err := vfs.NewFileDoc("bare.docs-note", consts.RootDirID, 0, nil, b.Mime, "", time.Now().Add(-time.Hour), false, false, false, nil)
		require.NoError(t, err)
		doc.Metadata = vfs.Metadata{ExternalIDKey: "bare"}
		f, err := inst.VFS().CreateFile(doc, nil)
		require.NoError(t, err)
		require.NoError(t, f.Close())
		readEnsure := time.Now().UTC().Add(-2 * time.Second)
		readRemove := readEnsure.Add(time.Second)
		_, err = Apply(b, &Item{Op: OpEnsure, Instance: inst.Domain, ExternalID: "bare", FileID: doc.ID(), Name: "bare.docs-note", Role: "reader", AsOf: readEnsure})
		require.NoError(t, err)
		assert.Equal(t, Done, remove(t, "bare", "", readRemove))
		assert.False(t, exists(doc.ID()))
	})

	// A person moved the pointer to this instance: it arrived with no
	// cozyMetadata, and the first write of the service does not make it one of
	// the service
	t.Run("APointerMovedHereAfterTheReadStaysThoughTheServiceWroteIt", func(t *testing.T) {
		readEnsure := time.Now().UTC().Add(-2 * time.Second)
		readRemove := readEnsure.Add(time.Second)
		doc, err := vfs.NewFileDoc("moved-here.docs-note", consts.RootDirID, 0, nil, b.Mime, "", time.Now(), false, false, false, nil)
		require.NoError(t, err)
		doc.Metadata = vfs.Metadata{ExternalIDKey: "moved-here"}
		f, err := inst.VFS().CreateFile(doc, nil)
		require.NoError(t, err)
		require.NoError(t, f.Close())
		_, err = Apply(b, &Item{Op: OpEnsure, Instance: inst.Domain, ExternalID: "moved-here", Name: "moved-here.docs-note", Role: "reader", AsOf: readEnsure})
		require.NoError(t, err)
		assert.Equal(t, Stale, remove(t, "moved-here", "", readRemove))
		assert.True(t, exists(doc.ID()))
	})

	// The put-back of a move the service refused names the file it removes
	t.Run("ARemoveThatNamesTheFileApplies", func(t *testing.T) {
		read := time.Now().UTC()
		file := created(t, "named", "")
		assert.Equal(t, Done, remove(t, "named", file.ID(), read))
		assert.False(t, exists(file.ID()))
	})
}
