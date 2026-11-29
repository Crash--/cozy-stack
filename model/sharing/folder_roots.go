package sharing

import (
	"encoding/json"

	"github.com/cozy/cozy-stack/model/instance"
	"github.com/cozy/cozy-stack/pkg/consts"
	"github.com/cozy/cozy-stack/pkg/couchdb"
)

// FolderSharingRoots returns the paths of the folders at the root of an active
// sharing of the instance that is not a drive, whether the instance owns it or
// receives it: the files below them are replicated with the other members.
func FolderSharingRoots(inst *instance.Instance) ([]string, error) {
	req := &couchdb.ViewRequest{
		StartKey:    []string{consts.Sharings},
		EndKey:      []string{consts.Sharings, couchdb.MaxString},
		IncludeDocs: true,
	}
	var res couchdb.ViewResponse
	if err := couchdb.ExecView(inst, couchdb.FilesReferencedByView, req, &res); err != nil {
		return nil, err
	}
	pathsBySharing := map[string][]string{}
	var ids []string
	for _, row := range res.Rows {
		var doc sharedRootDoc
		if err := json.Unmarshal(row.Doc, &doc); err != nil {
			return nil, err
		}
		if doc.Type != consts.DirType {
			continue
		}
		for _, ref := range doc.ReferencedBy {
			if ref.Type != consts.Sharings {
				continue
			}
			if _, ok := pathsBySharing[ref.ID]; !ok {
				ids = append(ids, ref.ID)
			}
			pathsBySharing[ref.ID] = append(pathsBySharing[ref.ID], doc.Path)
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	sharings, err := FindSharings(inst, ids)
	if err != nil {
		return nil, err
	}
	var roots []string
	for _, s := range sharings {
		if s != nil && s.Active && !s.Drive {
			roots = append(roots, pathsBySharing[s.SID]...)
		}
	}
	return roots, nil
}
