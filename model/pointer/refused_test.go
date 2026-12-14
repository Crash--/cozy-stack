package pointer

import (
	"errors"
	"testing"
	"time"

	"github.com/cozy/cozy-stack/model/driveevents"
	"github.com/cozy/cozy-stack/model/vfs"
	"github.com/cozy/cozy-stack/pkg/config/config"
	"github.com/cozy/cozy-stack/pkg/consts"
	"github.com/cozy/cozy-stack/pkg/prefixer"
	"github.com/cozy/cozy-stack/tests/testutils"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A command the Stack refuses because a person placed the pointer after the
// read is told to the service, which may send it again from a new read.
func TestARefusedCommandIsTold(t *testing.T) {
	if testing.Short() {
		t.Skip("an instance is required for this test: test skipped due to the use of --short flag")
	}
	config.UseTestFile(t)
	testutils.NeedCouchdb(t)
	inst := testutils.NewSetup(t, t.Name()).GetTestInstance()
	b := &Batch{App: "docs-side-service", Mime: "application/vnd.twake.docs", Folder: "Docs"}

	type told struct {
		domain, eventType string
		data              Refusal
	}
	var events []told
	var publishErr error
	prev := emitRefused
	emitRefused = func(db prefixer.Prefixer, eventType string, data any) error {
		if publishErr != nil {
			return publishErr
		}
		events = append(events, told{db.DomainName(), eventType, data.(Refusal)})
		return nil
	}
	t.Cleanup(func() { emitRefused = prev })

	placedByAPerson := func(t *testing.T, externalID string) *vfs.FileDoc {
		t.Helper()
		doc, err := vfs.NewFileDoc(externalID+".docs-note", consts.RootDirID, 0, nil, b.Mime, "", time.Now(), false, false, false, nil)
		require.NoError(t, err)
		doc.Metadata = vfs.Metadata{ExternalIDKey: externalID}
		f, err := inst.VFS().CreateFile(doc, nil)
		require.NoError(t, err)
		require.NoError(t, f.Close())
		return doc
	}

	t.Run("ARemoveReadBeforeAPersonPlacedThePointer", func(t *testing.T) {
		events = nil
		read := time.Now().UTC().Add(-time.Second)
		file := placedByAPerson(t, "refused")
		outcome, err := Apply(b, &Item{ID: "cmd-1", Op: OpRemove, Instance: inst.Domain, ExternalID: "refused", AsOf: read})
		require.NoError(t, err)
		assert.Equal(t, Stale, outcome)
		require.Len(t, events, 1)
		e := events[0]
		assert.Equal(t, inst.Domain, e.domain)
		assert.Equal(t, driveevents.PointerRefused, e.eventType)
		assert.Equal(t, "docs-side-service", e.data.App)
		assert.Equal(t, "application/vnd.twake.docs", e.data.Mime)
		assert.Equal(t, "stale", e.data.Reason)
		assert.Equal(t, "cmd-1", e.data.Command.ID)
		assert.Equal(t, OpRemove, e.data.Command.Op)
		assert.Equal(t, inst.Domain, e.data.Command.Instance)
		assert.Equal(t, "refused", e.data.Command.ExternalID)
		assert.Equal(t, file.ID(), e.data.Command.FileID)
		assert.True(t, e.data.Command.AsOf.Equal(read))
		assert.False(t, e.data.At.Before(read))
	})

	// The refusal is lost if it cannot be published: the item fails, and its
	// batch is delivered again
	t.Run("ARefusalThatCannotBePublishedFailsTheItem", func(t *testing.T) {
		events, publishErr = nil, errors.New("no job system")
		t.Cleanup(func() { publishErr = nil })
		read := time.Now().UTC().Add(-time.Second)
		file := placedByAPerson(t, "unpublished")
		_, err := Apply(b, &Item{Op: OpRemove, Instance: inst.Domain, ExternalID: "unpublished", AsOf: read})
		require.ErrorIs(t, err, publishErr)
		_, err = inst.VFS().FileByID(file.ID())
		assert.NoError(t, err, "the pointer stays")
	})

	t.Run("NoEventForTheOtherOutcomes", func(t *testing.T) {
		events = nil
		_, err := Apply(b, &Item{Op: OpRemove, Instance: inst.Domain, ExternalID: "nothing-there", AsOf: time.Now().UTC()})
		require.NoError(t, err)
		placedByAPerson(t, "done")
		_, err = Apply(b, &Item{Op: OpRemove, Instance: inst.Domain, ExternalID: "done", AsOf: time.Now().UTC().Add(time.Second)})
		require.NoError(t, err)
		// Older than a command of the service already applied: no person is in it
		_, err = Ensure(inst, b, &Item{ExternalID: "older", Name: "older.docs-note", AsOf: time.Now().UTC()}, nil)
		require.NoError(t, err)
		outcome, err := Apply(b, &Item{Op: OpRemove, Instance: inst.Domain, ExternalID: "older", AsOf: time.Now().UTC().Add(-time.Hour)})
		require.NoError(t, err)
		assert.Equal(t, Stale, outcome)
		assert.Empty(t, events)
	})
}
