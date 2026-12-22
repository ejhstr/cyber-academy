package labs

import "context"

// Extra engine entry points used by cmd/labtest, which checks that every lab still builds and
// starts after a change. The tester runs on its own containers (see Isolate).

// Isolate gives the manager its own containers, attacker box included, so the tester never touches
// the user's running lab or attacker box. Networks stay shared (two cannot share a subnet).
// buildArgs are passed on to every docker build (e.g. --no-cache --pull).
func (m *Manager) Isolate(buildArgs ...string) {
	m.prefix, m.buildArgs = testerPrefix, buildArgs
}

// Destroy removes a lab's containers and forgets its state. Used by the tester between labs.
func (m *Manager) Destroy(ctx context.Context, labID string) error {
	l, ok := m.Lab(labID)
	if !ok {
		return ErrUnknownLab
	}
	if err := m.destroy(ctx, l); err != nil {
		return err
	}
	return m.saveState(labID, State{Status: "stopped"})
}
