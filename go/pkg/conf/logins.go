package conf

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Logins is a list of GitHub accounts, compared without case as GitHub does.
type Logins []string

// Has reports whether the list holds login.
func (l Logins) Has(login string) bool {
	return slices.ContainsFunc(l, func(o string) bool { return strings.EqualFold(o, login) })
}

// with is the list, then each login of more it lacks.
func (l Logins) with(more Logins) Logins {
	out := slices.Clone(l)
	for _, login := range more {
		if !out.Has(login) {
			out = append(out, login)
		}
	}
	return out
}

// UnmarshalJSON reads a list, refusing any other value, a blank entry and a
// login listed twice.
func (l *Logins) UnmarshalJSON(raw []byte) error {
	var listed []string
	if json.Unmarshal(raw, &listed) != nil {
		return errors.New(`agentAccounts must be a list of GitHub logins, such as ["your-agent"]`)
	}
	var out Logins
	for _, login := range listed {
		login = strings.TrimSpace(login)
		if err := out.refuses(login); err != nil {
			return err
		}
		out = append(out, login)
	}
	*l = out
	return nil
}

// refuses is the error for adding login to the list, or nil.
func (l Logins) refuses(login string) error {
	switch {
	case login == "":
		return errors.New("agentAccounts holds a blank entry; remove it")
	case l.Has(login):
		return fmt.Errorf("agentAccounts lists %s twice; GitHub logins ignore case, so keep one", login)
	}
	return nil
}
