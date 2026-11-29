package ui

import (
	"fmt"
	"sort"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/llcoolkm/dirt/internal/backend"
	"github.com/llcoolkm/dirt/internal/lv"
)

// Keep the VM identity and its connection fixed while a confirmation is open.
type fleetActionTarget struct {
	host, name, uuid string
	client           backend.Backend
}

func (t fleetActionTarget) label() string { return t.name + "@" + t.host }

func fleetActionEligible(action string, state lv.State, bulk bool) bool {
	switch action {
	case "start", "undefine":
		if bulk {
			return state == lv.StateShutoff || state == lv.StateCrashed
		}
		return state != lv.StateRunning
	case "shutdown", "reboot", "destroy", "pause":
		return state == lv.StateRunning
	case "resume":
		return state == lv.StatePaused
	}
	return false
}

func (m Model) beginFleetAction(action string) (Model, tea.Cmd) {
	bulk := m.markCount() > 0
	var targets []fleetActionTarget
	hidden := 0
	if bulk {
		visible := make(map[string]bool)
		for _, row := range m.allRows() {
			visible[row.markKey()] = true
		}
		// Include marks hidden by filtering or folding, but only in the
		// current host scope and only when eligible for this operation.
		for host, snap := range m.allSnapshots {
			if snap == nil {
				continue
			}
			for _, d := range snap.Domains {
				key := (allRow{host: host, dom: d}).markKey()
				if !m.isMarked(key) || !fleetActionEligible(action, d.State, true) {
					continue
				}
				if !visible[key] {
					hidden++
				}
				targets = append(targets, fleetActionTarget{host, d.Name, d.UUID, m.allBackends[host]})
			}
		}
		sort.Slice(targets, func(i, j int) bool {
			if targets[i].host != targets[j].host {
				return targets[i].host < targets[j].host
			}
			return targets[i].name < targets[j].name
		})
	} else if row, client, ok := m.currentAllTarget(); ok {
		if action == "pause" && row.dom.State == lv.StatePaused {
			action = "resume"
		}
		if fleetActionEligible(action, row.dom.State, false) {
			targets = append(targets, fleetActionTarget{row.host, row.dom.Name, row.dom.UUID, client})
		}
	}
	if len(targets) == 0 {
		if bulk {
			m.flashf("no marked VMs eligible for %s", action)
		} else {
			m.flashf("no eligible VM selected for %s", action)
		}
		return m, nil
	}
	if action == "start" || action == "resume" {
		return m, m.fleetActionCmd(action, targets, false, bulk)
	}
	m.fleetConfirm = targets
	m.confirmName = targets[0].label()
	if bulk {
		m.confirmName = fmt.Sprintf("%d VMs", len(targets))
		if hidden > 0 {
			m.confirmName += fmt.Sprintf(" (%d hidden)", hidden)
		}
	}
	if action == "undefine" && len(targets) > bulkUndefineCeiling {
		m.confirmTyping = true
		m.confirmTypingExpect = fmt.Sprintf("undefine %d", len(targets))
		m.confirmTypingAction = action
		m.confirmTypingInput = ""
	} else {
		m.confirming = true
		m.confirmAction = action
		m.confirmBulk = bulk
	}
	return m, nil
}

func (m Model) fleetActionCmd(action string, targets []fleetActionTarget, deleteStorage, bulk bool) tea.Cmd {
	result := bulkActionResultMsg{action: action, count: len(targets), fleetHosts: make(map[string]string)}
	if deleteStorage {
		result.action = "undefine+delete"
	}
	if !bulk {
		result.singleTarget = targets[0].label()
	}
	var ready []fleetActionTarget
	for _, t := range targets {
		// Snapshots can change while the user reads a prompt. Never redirect
		// a captured action to a replacement connection or a reused VM name.
		if t.client == nil || m.allBackends[t.host] != t.client {
			result.failed = append(result.failed, t.label()+" (connection changed)")
			continue
		}
		result.fleetHosts[t.host] = t.client.URI()
		if snap := m.allSnapshots[t.host]; snap != nil {
			valid := false
			for _, d := range snap.Domains {
				if d.UUID == t.uuid && d.Name == t.name && fleetActionEligible(action, d.State, bulk) {
					valid = true
					break
				}
			}
			if valid {
				ready = append(ready, t)
				continue
			}
		}
		result.failed = append(result.failed, t.label()+" (VM or state changed)")
	}
	return func() tea.Msg {
		for _, t := range ready {
			if err := t.run(action, deleteStorage); err != nil {
				result.failed = append(result.failed, fmt.Sprintf("%s (%v)", t.label(), err))
			}
		}
		return result
	}
}

func (t fleetActionTarget) run(action string, deleteStorage bool) error {
	switch action {
	case "start":
		return t.client.Start(t.name)
	case "shutdown":
		return t.client.Shutdown(t.name)
	case "reboot":
		return t.client.Reboot(t.name)
	case "pause":
		return t.client.Suspend(t.name)
	case "resume":
		return t.client.Resume(t.name)
	case "destroy":
		return t.client.Destroy(t.name)
	case "undefine":
		if !deleteStorage {
			return t.client.Undefine(t.name)
		}
		warnings, err := t.client.UndefineAndDelete(t.name)
		if err == nil && len(warnings) > 0 {
			return fmt.Errorf("undefined with storage warnings: %s", strings.Join(warnings, ", "))
		}
		return err
	default:
		return fmt.Errorf("unknown fleet action %q", action)
	}
}
