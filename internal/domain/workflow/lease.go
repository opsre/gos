package workflow

import d "gos/internal/domain/delivery"

type Lease struct {
	Worker string
	Epoch  int64
	Until  int64
}

func (a *Attempt) OwnedBy(l Lease, now int64) bool {
	return a != nil && a.Lease == l && l.Epoch > 0 && now > 0 && now < l.Until
}

func (p Plan) Acquire(r *Run, id, worker string, now, ttl int64) (Lease, error) {
	if !p.matches(r) || !d.ValidID(worker) || now <= 0 || ttl < 1 || ttl > 3600 || now+ttl <= now {
		return Lease{}, ErrInvalid
	}
	n := r.Nodes[id]
	if n == nil {
		return Lease{}, ErrInvalid
	}
	var epoch int64
	if n.Phase == Ready {
		if r.Paused || r.CancelRequested {
			return Lease{}, ErrBlocked
		}
		if _, err := p.claimAt(r, id, now); err != nil {
			return Lease{}, err
		}
	} else {
		a := n.Current()
		if !n.Phase.InFlight() || a == nil || now < a.Lease.Until {
			return Lease{}, ErrBlocked
		}
		epoch = a.Lease.Epoch
		// This path only grants reconciliation. An absent reference is not
		// evidence that the process died before the external effect.
		if n.Phase == Submitting {
			n.Phase = Review
		}
	}
	l := Lease{worker, epoch + 1, now + ttl}
	n.Current().Lease = l
	return l, nil
}
