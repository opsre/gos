package sqlrepo

import (
	"context"
	"encoding/json"

	d "gos/internal/domain/delivery"
)

func (r *DeliveryStore) Save(ctx context.Context, o d.Order) (d.Order, error) {
	app := o.Request.Target.App
	o.Version++
	data, err := json.Marshal(o)
	if err != nil {
		return d.Order{}, err
	}
	req, err := json.Marshal(o.Request)
	if err != nil {
		return d.Order{}, err
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return d.Order{}, err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `UPDATE delivery_order SET version=?,state=?,record_json=?
 WHERE application_id=? AND id=? AND owner_id=? AND version=? AND request_hash=?`, o.Version, o.State, string(data), app, o.ID, o.Owner, o.Version-1, fingerprint(req))
	if err != nil {
		return d.Order{}, err
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return d.Order{}, err
	}
	if changed != 1 {
		return d.Order{}, d.ErrConflict
	}
	if o.State == d.Pending {
		if len(o.Snapshot.Pins) == 0 || o.Deployment == "" || o.Fingerprint != o.Snapshot.Fingerprint(o.ID) {
			return d.Order{}, d.ErrInvalid
		}
		for _, p := range o.Snapshot.Pins {
			_, err = tx.ExecContext(ctx, `INSERT INTO delivery_input(application_id,order_id,deployment_id,input_name,origin_id,artifact_id,location_id,sha256)
 VALUES (?,?,?,?,?,?,?,?)`, app, o.ID, o.Deployment, p.Input, p.OriginID, p.ArtifactID, p.LocationID, p.SHA256)
			if err != nil {
				return d.Order{}, err
			}
		}
	}
	if o.State == d.Submitting {
		if err := r.recordIntent(ctx, tx, o); err != nil {
			return d.Order{}, err
		}
	}
	if err = tx.Commit(); err != nil {
		return d.Order{}, err
	}
	return o, nil
}
