package sqlrepo

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	d "gos/internal/domain/delivery"
)

type DeliveryStore struct {
	db     *sql.DB
	driver string
}

func NewDeliveryStore(db *sql.DB, driver string) *DeliveryStore {
	return &DeliveryStore{db: db, driver: driver}
}

var _ d.Store = (*DeliveryStore)(nil)

// Detached order JSON contains the immutable request, build association and
// approved snapshot. Separate immutable consumption rows are keyed by input.
func (r *DeliveryStore) InitSchema(ctx context.Context) error {
	suffix := ""
	switch r.driver {
	case "mysql":
		suffix = " ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin"
	case "sqlite":
	default:
		return d.ErrInvalid
	}
	for _, ddl := range []string{
		`CREATE TABLE IF NOT EXISTS delivery_order (
 id VARCHAR(64) PRIMARY KEY,
 application_id VARCHAR(64) NOT NULL,
 owner_id VARCHAR(64) NOT NULL,
 request_key VARCHAR(128) NOT NULL,
 request_hash CHAR(64) NOT NULL,
 version BIGINT NOT NULL,
 state VARCHAR(32) NOT NULL,
 record_json MEDIUMTEXT NOT NULL,
 UNIQUE(application_id,owner_id,request_key),
 UNIQUE(application_id,id)
 )`,
		`CREATE TABLE IF NOT EXISTS delivery_build_output (
 application_id VARCHAR(64) NOT NULL,
 attempt_id VARCHAR(128) NOT NULL,
 revision VARCHAR(128) NOT NULL,
 output_name VARCHAR(128) NOT NULL,
 order_id VARCHAR(64) NOT NULL,
 PRIMARY KEY(application_id,attempt_id,output_name),
 FOREIGN KEY(application_id,order_id) REFERENCES delivery_order(application_id,id)
 )`,
		`CREATE TABLE IF NOT EXISTS delivery_input (
 application_id VARCHAR(64) NOT NULL,
 order_id VARCHAR(64) NOT NULL,
 deployment_id VARCHAR(64) NOT NULL,
 input_name VARCHAR(128) NOT NULL,
 origin_id VARCHAR(64) NOT NULL,
 artifact_id VARCHAR(64) NOT NULL,
 location_id VARCHAR(64) NOT NULL,
 sha256 CHAR(64) NOT NULL,
 PRIMARY KEY(deployment_id,input_name),
 UNIQUE(order_id,input_name),
 FOREIGN KEY(application_id,order_id) REFERENCES delivery_order(application_id,id),
 FOREIGN KEY(application_id,origin_id) REFERENCES artifact_origin(application_id,id),
 FOREIGN KEY(application_id,artifact_id,location_id) REFERENCES artifact_location(application_id,artifact_id,id)
 )`,
		`CREATE TABLE IF NOT EXISTS delivery_notice (
 application_id VARCHAR(64) NOT NULL,
 order_id VARCHAR(64) NOT NULL,
 event_id VARCHAR(128) NOT NULL,
 channel_id VARCHAR(128) NOT NULL,
 result VARCHAR(32) NOT NULL,
 updated_at BIGINT NOT NULL,
 PRIMARY KEY(application_id,event_id,channel_id),
 FOREIGN KEY(application_id,order_id) REFERENCES delivery_order(application_id,id)
 )`,
		`CREATE TABLE IF NOT EXISTS delivery_target (
 application_id VARCHAR(64) NOT NULL,
 environment_id VARCHAR(128) NOT NULL,
 resource_id VARCHAR(128) NOT NULL,
 generation BIGINT NOT NULL,
 PRIMARY KEY(application_id,environment_id,resource_id)
 )`,
		`CREATE TABLE IF NOT EXISTS delivery_history (
 application_id VARCHAR(64) NOT NULL,
 environment_id VARCHAR(128) NOT NULL,
 resource_id VARCHAR(128) NOT NULL,
 generation BIGINT NOT NULL,
 order_id VARCHAR(64) NOT NULL UNIQUE,
 deployment_id VARCHAR(64) NOT NULL UNIQUE,
 PRIMARY KEY(application_id,environment_id,resource_id,generation),
 FOREIGN KEY(application_id,order_id) REFERENCES delivery_order(application_id,id)
 )`,
	} {
		if _, err := r.db.ExecContext(ctx, ddl+suffix); err != nil {
			return fmt.Errorf("initialize delivery: %w", err)
		}
	}
	return nil
}

func (r *DeliveryStore) Create(ctx context.Context, o d.Order) (d.Order, error) {
	if o.State != d.Created || o.Version != 1 {
		return d.Order{}, d.ErrInvalid
	}
	req, err := json.Marshal(o.Request)
	if err != nil {
		return d.Order{}, err
	}
	data, err := json.Marshal(o)
	if err != nil {
		return d.Order{}, err
	}
	app, key, hash := o.Request.Target.App, o.Request.Key, fingerprint(req)
	_, err = r.db.ExecContext(ctx, `INSERT INTO delivery_order(id,application_id,owner_id,request_key,request_hash,version,state,record_json)
 VALUES (?,?,?,?,?,?,?,?)`, o.ID, app, o.Owner, key, hash, o.Version, o.State, string(data))
	if err == nil {
		return o, nil
	}
	if !isDuplicateKeyError(r.driver, err) {
		return d.Order{}, err
	}
	var id, prior string
	err = r.db.QueryRowContext(ctx, `SELECT id,request_hash FROM delivery_order WHERE application_id=? AND owner_id=? AND request_key=?`, app, o.Owner, key).Scan(&id, &prior)
	if err != nil {
		return d.Order{}, err
	}
	if prior != hash {
		return d.Order{}, d.ErrConflict
	}
	return r.Get(ctx, app, id)
}

func (r *DeliveryStore) Get(ctx context.Context, app, id string) (d.Order, error) {
	var data []byte
	err := r.db.QueryRowContext(ctx, `SELECT record_json FROM delivery_order WHERE application_id=? AND id=?`, app, id).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return d.Order{}, d.ErrNotFound
	}
	if err != nil {
		return d.Order{}, err
	}
	var o d.Order
	if err = json.Unmarshal(data, &o); err != nil {
		return d.Order{}, err
	}
	return o, nil
}
