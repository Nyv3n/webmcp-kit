package allowlist

import (
	"context"
	"database/sql"
	"errors"
)

// Kit hook kinds; their counts appear as top-level fields of the impact and of "ended".
const (
	KindSessions       = "sessions"
	KindAgents         = "agents"
	KindDeviceRequests = "device_requests"
)

// RevokeHook ends one kind of access a person holds. Revoke runs inside the removal transaction; an
// error rolls back the removal and every other hook. Count previews the same set without changing it.
type RevokeHook interface {
	Kind() string
	Label() string
	Count(ctx context.Context, accountID int64) (int, []Item, error)
	Revoke(ctx context.Context, tx *sql.Tx, accountID int64) (int, error)
}

// Item names one credential in the impact preview (never the credential itself).
type Item struct {
	Name string `json:"name"`
	Hint string `json:"hint"`
}

// Impact is what removing a person would end.
type Impact struct {
	Sessions       int         `json:"sessions"`
	Agents         int         `json:"agents"`
	DeviceRequests int         `json:"device_requests"`
	App            []AppImpact `json:"app"`
	LastAdmin      bool        `json:"last_admin"`
}

// AppImpact is the preview of one app hook.
type AppImpact struct {
	Kind  string `json:"kind"`
	Label string `json:"label"`
	Count int    `json:"count"`
	Items []Item `json:"items"`
}

func emptyCounts() map[string]int {
	return map[string]int{KindSessions: 0, KindAgents: 0, KindDeviceRequests: 0}
}

func countsDetail(m map[string]int) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// cascade runs every hook in order inside tx.
func (s *Service) cascade(ctx context.Context, tx *sql.Tx, accountID int64) (map[string]int, error) {
	ended := emptyCounts()
	for _, h := range s.hooks {
		n, err := h.Revoke(ctx, tx, accountID)
		if err != nil {
			return nil, err
		}
		ended[h.Kind()] += n
	}
	return ended, nil
}

// Impact previews what Remove(email) would end; ErrNotFound if email is not on the list.
func (s *Service) Impact(ctx context.Context, email string) (Impact, error) {
	e, err := NormalizeEmail(email)
	if err != nil {
		return Impact{}, ErrNotFound
	}
	imp := Impact{App: []AppImpact{}}
	var acc Account
	err = s.s.InTx(ctx, func(tx *sql.Tx) error {
		if _, err := s.s.Get(ctx, tx, e); err != nil {
			return err
		}
		a, err := s.s.AccountByEmail(ctx, tx, e)
		if errors.Is(err, ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		acc = a
		imp.LastAdmin, err = s.lastAdmin(ctx, tx, a)
		return err
	})
	if err != nil || acc.ID == 0 {
		return imp, err
	}
	for _, h := range s.hooks {
		n, items, err := h.Count(ctx, acc.ID)
		if err != nil {
			return Impact{}, err
		}
		switch h.Kind() {
		case KindSessions:
			imp.Sessions += n
		case KindAgents:
			imp.Agents += n
		case KindDeviceRequests:
			imp.DeviceRequests += n
		default:
			if items == nil {
				items = []Item{}
			}
			imp.App = append(imp.App, AppImpact{Kind: h.Kind(), Label: h.Label(), Count: n, Items: items})
		}
	}
	return imp, nil
}
