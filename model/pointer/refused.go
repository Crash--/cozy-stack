package pointer

import (
	"time"

	"github.com/cozy/cozy-stack/model/driveevents"
	"github.com/cozy/cozy-stack/model/instance"
	"github.com/cozy/cozy-stack/model/vfs"
)

// Refusal is the event of a command the Stack refused because a person placed
// the pointer after the service read it: the service may read again and send
// it with a new asOf, if it still wants it.
type Refusal struct {
	App     string         `json:"app"`
	Mime    string         `json:"mime"`
	Command RefusedCommand `json:"command"`
	Reason  string         `json:"reason"`
	At      time.Time      `json:"at"`
}

// RefusedCommand is the refused item, with the pointer it found.
type RefusedCommand struct {
	ID         string    `json:"id,omitempty"`
	Op         string    `json:"op"`
	Instance   string    `json:"instance"`
	ExternalID string    `json:"external_id"`
	FileID     string    `json:"file_id,omitempty"`
	Scope      string    `json:"scope,omitempty"`
	AsOf       time.Time `json:"as_of"`
}

// ReasonStale is the reason of a command read before a person placed the
// pointer.
const ReasonStale = "stale"

var emitRefused = driveevents.Publish

// tellRefused publishes the refusal of a command on the instance it names. A
// failure fails the item: its batch is delivered again, and refused again.
func tellRefused(inst *instance.Instance, b *Batch, it *Item, file *vfs.FileDoc) error {
	cmd := RefusedCommand{ID: it.ID, Op: it.Op, Instance: it.Instance, ExternalID: it.ExternalID, Scope: it.Scope, AsOf: it.AsOf}
	if file != nil {
		cmd.FileID = file.ID()
	}
	return emitRefused(inst, driveevents.PointerRefused, Refusal{App: b.App, Mime: b.Mime, Command: cmd, Reason: ReasonStale, At: time.Now().UTC()})
}
