package pointer

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The entries of the fuzz of 30/11 that reached the check of an item

func checkedEnsure(folder string, asOf time.Time, fallback *Fallback) error {
	b := &Batch{App: "docs-side-service", Mime: "application/vnd.twake.docs", Folder: folder}
	it := &Item{Op: OpEnsure, Instance: "bob.example.net", ExternalID: "0b85f827", Name: "Plan.docs-note", AsOf: asOf, Fallback: fallback}
	if fallback != nil {
		it.DirID, it.Member = "b6108553", "alice.example.net"
	}
	return it.check(b)
}

// 16: the folder of a batch, and the one of a fallback, is one name under the root
func TestTheFolderOfABatchIsOneNameUnderTheRoot(t *testing.T) {
	asOf := time.Now().UTC().Add(-time.Minute)
	for _, folder := range []string{"Docs/Sub", ".", "..", "Docs/..", ".cozy_trash", "/.cozy_trash", ".cozy_apps", "Docs\x00"} {
		assert.Error(t, checkedEnsure(folder, asOf, nil), "folder %q", folder)
	}
	for _, fb := range []string{"", ".", "Docs/..", "/.cozy_trash"} {
		assert.Error(t, checkedEnsure("Docs", asOf, &Fallback{Instance: "alice.example.net", Folder: fb}), "fallback folder %q", fb)
	}
	assert.NoError(t, checkedEnsure("Docs", asOf, nil))
	assert.NoError(t, checkedEnsure("/Docs/", asOf, nil), "a slash around one name is no other folder")
	assert.NoError(t, checkedEnsure("Docs", asOf, &Fallback{Instance: "alice.example.net", Folder: "Docs"}))
}

// 15 and 08: an asOf is a read time of the service: never far ahead of the
// clock, and always one the stack can write and read back
func TestAnAsOfIsARecentReadTime(t *testing.T) {
	now := time.Now().UTC()
	far, err := time.Parse(time.RFC3339, "9999-12-31T23:59:59Z")
	require.NoError(t, err)
	beyond, err := time.Parse(time.RFC3339, "9999-12-31T23:59:59-01:00")
	require.NoError(t, err)
	before, err := time.Parse(time.RFC3339Nano, "0000-01-01T00:59:59.999999999+01:00")
	require.NoError(t, err)
	for name, asOf := range map[string]time.Time{"year 9999": far, "year 10000 in UTC": beyond, "before year 0": before, "an hour ahead": now.Add(time.Hour)} {
		assert.Error(t, checkedEnsure("Docs", asOf, nil), name)
	}
	assert.NoError(t, checkedEnsure("Docs", now.Add(time.Minute), nil), "a skew of a minute between the clocks")
}

// 14: a sync wants each document once, its first entry kept
func TestASyncWantsEachDocumentOnce(t *testing.T) {
	for _, ids := range [][2]string{{"X", "X"}, {" X", "X"}} {
		body := []byte(`{"app":"docs-side-service","mime":"application/vnd.twake.docs","folder":"Docs",
			"items":[{"op":"sync","instance":"bob.example.net","scope":"personal","asOf":"` + time.Now().UTC().Format(time.RFC3339) + `",
			"wanted":[{"externalId":"` + ids[0] + `","name":"First.docs-note"},{"externalId":"` + ids[1] + `","name":"Second.docs-note"}]}]}`)
		b, err := ParseBatch(body)
		require.NoError(t, err)
		require.NoError(t, b.Items[0].check(b), "%q twice", strings.Join(ids[:], ","))
		require.Len(t, b.Items[0].Wanted, 1)
		assert.Equal(t, "First.docs-note", b.Items[0].Wanted[0].Name)
	}
}

// The batch is shared by the instances applied in parallel: check never writes it
func TestCheckLeavesTheBatchAlone(t *testing.T) {
	b := &Batch{App: "docs-side-service", Mime: "application/vnd.twake.docs", Folder: "/Docs/"}
	it := &Item{Op: OpEnsure, Instance: "bob.example.net", ExternalID: "0b85f827", Name: "Plan.docs-note", AsOf: time.Now().UTC()}
	require.NoError(t, it.check(b))
	assert.Equal(t, "/Docs/", b.Folder)
}
