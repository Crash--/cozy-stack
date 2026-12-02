package pointer

import (
	"errors"
	"testing"
	"time"

	"github.com/cozy/cozy-stack/model/vfs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// CouchDB ignores these characters when it compares a path: the folder checked
// would not be the folder found
func TestAFolderWithAnInvisibleCharacterIsRefused(t *testing.T) {
	asOf := time.Now().UTC().Add(-time.Minute)
	for _, folder := range []string{"​", "­", string(rune(0xFEFF)), ".​cozy_trash", "​..", "Docs​", string(rune(0x202E)) + "Docs", "Docs\tx", "Docs\x7f", "\xff"} {
		assert.Error(t, checkedEnsure(folder, asOf, nil), "folder %+q", folder)
		assert.Error(t, checkedEnsure("Docs", asOf, &Fallback{Instance: "alice.example.net", Folder: folder}), "fallback folder %+q", folder)
	}
	for _, folder := range []string{"Café", "Café", "Mes documents", "文書"} {
		assert.NoError(t, checkedEnsure(folder, asOf, nil), "folder %+q", folder)
	}
}

func TestAnIllegalMimeIsDefinitive(t *testing.T) {
	assert.ErrorIs(t, permanentOrNot(vfs.ErrIllegalMime), errDefinitive)
}

func TestABatchWithoutFolderWritesNothingAtTheRoot(t *testing.T) {
	inst, _, _ := ownedDrive(t)
	b := &Batch{App: "docs-side-service", Mime: "application/vnd.twake.docs"}
	_, err := Apply(b, &Item{Op: OpEnsure, Instance: inst.Domain, ExternalID: "gap", Name: "Gap.docs-note", AsOf: time.Now().UTC(), DirID: "gone"})
	assert.True(t, errors.Is(err, errDefinitive), "%v", err)
	f, err := FindByExternalID(inst, "gap")
	require.NoError(t, err)
	assert.Nil(t, f)
}

func TestAWantedNameIsTrimmedAsTheNameOfAnItem(t *testing.T) {
	inst, _, _ := ownedDrive(t)
	b := &Batch{App: "docs-side-service", Mime: "application/vnd.twake.docs", Folder: "Docs"}
	sync := func() string {
		_, err := Apply(b, &Item{Op: OpSync, Instance: inst.Domain, Scope: ScopePersonal, AsOf: time.Now().UTC(), Wanted: []Wanted{{ExternalID: "padded", Name: " Padded.docs-note "}}})
		require.NoError(t, err)
		f, err := FindByExternalID(inst, "padded")
		require.NoError(t, err)
		require.NotNil(t, f)
		assert.Equal(t, "Padded.docs-note", f.DocName)
		return f.Rev()
	}
	first := sync()
	assert.Equal(t, first, sync(), "the same sync writes nothing")
}
