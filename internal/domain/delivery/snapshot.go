package delivery

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
)

type Target struct {
	App         string
	Environment string
	Resource    string
}

func (t Target) Valid() bool {
	return ValidID(t.App) && len(t.App) <= 64 && ValidID(t.Environment) && ValidID(t.Resource)
}

// Rules are resolved by the platform for the exact target, not supplied by
// the caller. The configuration is an immutable version, not its secrets.
type Rules struct {
	Target           Target
	Config           string
	Capability       string
	Implementation   string
	ApprovalPolicy   string
	PermissionPolicy string
	Inputs           []Input
}

func (r Rules) Valid(t Target) bool {
	return t.Valid() && r.Target == t && ValidID(r.Config) && ValidID(r.Capability) && ValidID(r.Implementation) && ValidID(r.ApprovalPolicy) && ValidID(r.PermissionPolicy) && ValidateInputs(r.Inputs) == nil
}

type Snapshot struct {
	Rules Rules
	Pins  []Pin
}

// Fingerprints bind approval to a specific operation and its exact inputs.
func (s Snapshot) Fingerprint(orderID string) string {
	data, err := json.Marshal(struct {
		OrderID  string
		Snapshot Snapshot
	}{orderID, s})
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
