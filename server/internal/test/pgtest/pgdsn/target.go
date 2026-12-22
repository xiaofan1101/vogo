// Package pgdsn guards disposable PostgreSQL test targets, including raw SQL tests
// that deliberately do not initialize GoFrame.
package pgdsn

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	_ "github.com/lib/pq"
)

var (
	ErrInvalidTarget = errors.New("expected a disposable vogo_deleted_test_<name> database and an explicit PostgreSQL test login")
	database         = regexp.MustCompile(`^vogo_deleted_test_[a-zA-Z0-9_]+$`)
	options          = regexp.MustCompile(`^sslmode=(disable|require|verify-ca|verify-full)$`)
)

func disposable(name string) bool {
	return len(name) <= 63 && name != "vogo_deleted_test_sqlperf" && database.MatchString(name)
}

// Parse also protects callers that pass the decoded values into GoFrame's
// PostgreSQL driver, where user and host are unquoted, password is single quoted.
func Parse(raw string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "postgres" && u.Scheme != "postgresql" || u.Opaque != "" || u.Fragment != "" ||
		u.User == nil || u.User.Username() == "" || u.Hostname() == "" || strings.HasSuffix(u.Host, ":") ||
		(u.RawQuery != "" && !options.MatchString(u.RawQuery)) {
		return nil, ErrInvalidTarget
	}
	name := strings.TrimPrefix(u.Path, "/")
	pass, _ := u.User.Password()
	if !disposable(name) ||
		strings.ContainsAny(u.User.Username()+u.Hostname(), " \t\r\n\v\f'\\\x00") || strings.ContainsAny(pass, "'\\\x00") {
		return nil, ErrInvalidTarget
	}
	if p := u.Port(); p != "" {
		n, err := strconv.Atoi(p)
		if err != nil || n < 1 || n > 65535 {
			return nil, ErrInvalidTarget
		}
	}
	return u, nil
}

// Check must run on the pool used for the operation. Role changes also affect
// other databases, so initialization and role probes require their own instance.
func Check(ctx context.Context, db *sql.DB, name, user string, changeRoles bool) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var actual, login, session string
	var isolated bool
	err := db.QueryRowContext(ctx, `SELECT pg_catalog.current_database(), current_user, session_user,
        NOT EXISTS (SELECT 1 FROM pg_catalog.pg_database
                     WHERE datname NOT IN ('template0','template1','postgres',pg_catalog.current_database()))`).Scan(&actual, &login, &session, &isolated)
	if err != nil || actual != name || login != user || session != user || !disposable(actual) {
		return ErrInvalidTarget
	}
	if changeRoles && !isolated {
		return errors.New("role changes require a dedicated PostgreSQL test instance")
	}
	return nil
}

func Open(ctx context.Context, raw string, changeRoles bool) (*sql.DB, error) {
	u, err := Parse(raw)
	if err != nil {
		return nil, err
	}
	db, err := sql.Open("postgres", u.String())
	if err != nil {
		return nil, ErrInvalidTarget
	}
	if err = Check(ctx, db, strings.TrimPrefix(u.Path, "/"), u.User.Username(), changeRoles); err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}
