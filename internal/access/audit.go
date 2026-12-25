package access

import (
	"context"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"flintsoftware.vn/flint-kho/internal/kernel"
	"flintsoftware.vn/flint-kho/internal/platform/config"
	"flintsoftware.vn/flint-kho/internal/platform/database"
)

// Entry is one line in the log (nhật ký): who did what to which thing, and who allowed it.
type Entry struct {
	ID         int64  `json:"id"`
	At         string `json:"at"`
	UserID     string `json:"user_id"`
	UserName   string `json:"user_name"`
	Action     string `json:"action"`
	Event      string `json:"event"`
	Target     string `json:"target"`
	Detail     string `json:"detail"`
	ApprovedBy string `json:"approved_by"`
}
type AuditView struct {
	Rows  []Entry  `json:"rows"`
	Count int      `json:"count"`
	Users []string `json:"users"`
}

func (s *Service) Log(ctx context.Context, p *config.Person, e Entry) error {
	_, err := s.DB.Exec(ctx, "INSERT INTO audit(at,user_id,user_name,action,event,target,detail,approved_by) VALUES (?,?,?,?,?,?,?,?)",
		kernel.Now(), p.ID, p.Name, e.Action, e.Event, e.Target, e.Detail, e.ApprovedBy)
	return err
}

func (s *Service) Audit(ctx context.Context, q url.Values) (*AuditView, error) {
	where, args := []string{"1=1"}, []any{}
	add := func(condition string, value string, times int) {
		if value == "" {
			return
		}
		where = append(where, condition)
		for range times {
			args = append(args, value)
		}
	}
	add("user_name=?", q.Get("user"), 1)
	add("at>=?", q.Get("from"), 1)
	add("at<?", q.Get("to"), 1)
	add("approved_by<>''", q.Get("approved"), 0)
	condition := strings.Join(where, " AND ")
	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit <= 0 {
		limit = 100
	}
	out := &AuditView{}
	var err error
	const columns = "SELECT id,at,user_id,user_name,action,event,target,detail,approved_by FROM audit WHERE "
	limit = min(1000, limit)
	if query := strings.TrimSpace(q.Get("q")); query != "" { // SQLite knows neither accents nor their capitals
		if out.Rows, err = database.All[Entry](ctx, s.DB, columns+condition+" ORDER BY id DESC", args...); err != nil {
			return nil, err
		}
		out.Rows = slices.DeleteFunc(out.Rows, func(e Entry) bool { return !kernel.Matches(query, e.Target, e.Action, e.Detail) })
		out.Count = len(out.Rows)
		out.Rows = out.Rows[:min(limit, len(out.Rows))]
	} else {
		if out.Rows, err = database.All[Entry](ctx, s.DB, columns+condition+" ORDER BY id DESC LIMIT "+strconv.Itoa(limit), args...); err != nil {
			return nil, err
		}
		n, err := database.One[int](ctx, s.DB, "SELECT count(*) FROM audit WHERE "+condition, args...)
		if err != nil {
			return nil, err
		}
		out.Count = *n
	}
	out.Users, err = database.All[string](ctx, s.DB, "SELECT DISTINCT user_name FROM audit ORDER BY user_name")
	return out, err
}
