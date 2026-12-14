package sqlrepo

import (
	"context"
	d "gos/internal/domain/delivery"
	"time"
)

func (r *DeliveryStore) ClaimNotice(ctx context.Context, n d.Notice) (d.Result, bool, error) {
	_, err := r.db.ExecContext(ctx, `INSERT INTO delivery_notice(application_id,order_id,event_id,channel_id,result,updated_at) VALUES (?,?,?,?,?,?)`, n.App, n.Order, n.Event, n.Channel, d.Sending, time.Now().UTC().UnixNano())
	if err == nil {
		return d.Sending, true, nil
	}
	if !isDuplicateKeyError(r.driver, err) {
		return "", false, err
	}
	var state d.Result
	var order string
	err = r.db.QueryRowContext(ctx, `SELECT order_id,result FROM delivery_notice WHERE application_id=? AND event_id=? AND channel_id=?`, n.App, n.Event, n.Channel).Scan(&order, &state)
	if err == nil && order != n.Order {
		return "", false, d.ErrConflict
	}
	return state, false, err
}
func (r *DeliveryStore) FinishNotice(ctx context.Context, n d.Notice, result d.Result) error {
	if result != d.Sent && result != d.Unconfirmed && result != d.Undelivered {
		return d.ErrInvalid
	}
	res, err := r.db.ExecContext(ctx, `UPDATE delivery_notice SET result=?,updated_at=? WHERE application_id=? AND order_id=? AND event_id=? AND channel_id=? AND result=?`, result, time.Now().UTC().UnixNano(), n.App, n.Order, n.Event, n.Channel, d.Sending)
	if err != nil {
		return err
	}
	count, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if count != 1 {
		return d.ErrConflict
	}
	return nil
}
