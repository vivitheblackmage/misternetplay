package main

import (
	"context"
	"errors"
	"net/http"
	"time"
)

// The admin page's Updates section (update.go; SPEC.md 7, Updates).

func (a *admin) updatesOff() error {
	if !a.feat.Updates || a.upd == nil {
		return errors.New("Updates are off on this server (Features).")
	}
	return nil
}

// postUpdateCheck: Check now.
func (a *admin) postUpdateCheck(q *http.Request) (string, error) {
	if err := a.updatesOff(); err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(q.Context(), 30*time.Second)
	defer cancel()
	a.audit(q, "checked for a new release")
	if err := a.upd.check(ctx); err != nil {
		return "", errors.New("Could not check: " + err.Error())
	}
	s := a.upd.state()
	if s.Newer {
		return s.Latest + " is out: Install is under Updates.", nil
	}
	return "This server is the latest release (" + s.Latest + ").", nil
}

// postUpdateInstall: Install (the caller restarts the server after the answer).
func (a *admin) postUpdateInstall(q *http.Request) (string, error) {
	if err := a.updatesOff(); err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(q.Context(), 10*time.Minute)
	defer cancel()
	msg, err := a.upd.install(ctx)
	if err != nil {
		a.audit(q, "an update was not installed: "+err.Error())
		return "", err
	}
	a.audit(q, "installed "+a.upd.state().Latest+" in place of "+serverVersion+" and restarted")
	return msg, nil
}
