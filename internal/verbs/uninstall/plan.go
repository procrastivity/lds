package uninstall

import (
	"errors"
	"strings"

	"github.com/procrastivity/lds/internal/harness"
	"github.com/procrastivity/lds/internal/harness/registry"
	"github.com/procrastivity/lds/internal/ldserr"
)

func uninstallPlan(h registry.Harness, recoverOperation bool) (dir string, err error) {
	components, err := h.Plan(nil)
	if err != nil {
		return "", err
	}
	t, err := harness.NewTarget(h.Name, components)
	if err != nil {
		return "", err
	}
	s, err := t.Begin()
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, s.Close()) }()
	i, err := s.Inspect(true)
	if err != nil {
		return "", err
	}
	if i.Pending {
		if !recoverOperation {
			return "", ldserr.New("refusal.incomplete-operation", "pending install/uninstall at "+t.Dir+"; inspect with doctor and explicitly repeat the recorded verb with --recover")
		}
	} else {
		if i.State == harness.Missing {
			return "", ldserr.New("not-found.harness-not-installed", "no receipted installation at "+t.Dir)
		}
		if code := harness.RefusalCode(i.State); code != "" {
			var facts []string
			for _, f := range i.Findings {
				facts = append(facts, f.Message)
			}
			return "", ldserr.New(code, strings.Join(facts, "; ")+"; reconcile these paths manually; uninstall has no --force")
		}
	}
	if err := s.Apply("", true, recoverOperation); err != nil {
		return "", err
	}
	return t.Dir, nil
}
