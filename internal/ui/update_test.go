package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/llcoolkm/dirt/internal/config"
	"github.com/llcoolkm/dirt/internal/lv"
)

// updateFixture spins up a Model that's enough for Update() and
// View() to run without touching the network or libvirt.
func updateFixture() Model {
	return Model{
		snap: &lv.Snapshot{Domains: []lv.Domain{
			{Name: "alpha", UUID: "ua", State: lv.StateRunning},
		}},
		marks:         make(map[string]bool),
		activeColumns: vmColumns,
		sortColumn:    sortByName,
		width:         200,
		height:        40,
		history:       map[string]*domHistory{},
		guestUptime:   map[string]lv.GuestUptime{},
	}
}

func TestUpdateRoutesQuit(t *testing.T) {
	m := updateFixture()
	model, cmd := m.Update(keyMsg("q"))
	if model == nil {
		t.Fatal("Update returned nil model")
	}
	if cmd == nil {
		t.Error("'q' should return a Quit command")
	}
}

func TestUpdateRoutesHelpToggle(t *testing.T) {
	m := updateFixture()
	model, _ := m.Update(keyMsg("?"))
	m = model.(Model)
	if m.mode != viewHelp {
		t.Errorf("? should open help, mode=%v", m.mode)
	}
	model, _ = m.Update(keyMsg("?"))
	m = model.(Model)
	if m.mode == viewHelp {
		t.Error("? should toggle out of help on second press")
	}
}

func TestHelpFitsTerminalAndScrolls(t *testing.T) {
	m := updateFixture()
	m.mode = viewHosts
	send := func(msg tea.Msg) {
		model, _ := m.Update(msg)
		m = model.(Model)
	}
	send(keyMsg("?"))
	for _, size := range []tea.WindowSizeMsg{{Width: 160, Height: 32}, {Width: 80, Height: 24}, {Width: 30, Height: 8}} {
		send(size)
		view := m.View()
		if lipgloss.Height(view) > size.Height || lipgloss.Width(view) > size.Width {
			t.Fatalf("help exceeds %dx%d terminal", size.Width, size.Height)
		}
		if !strings.HasPrefix(view, "dirt — help") || !strings.Contains(view, "Navigation") {
			t.Fatal("opening help must show title and first section")
		}
	}
	send(tea.KeyMsg{Type: tea.KeyPgDown})
	if m.helpScroll != m.height-1 {
		t.Fatalf("page down scrolled %d lines", m.helpScroll)
	}
	send(tea.MouseMsg{Button: tea.MouseButtonWheelUp})
	if m.helpScroll != m.height-2 {
		t.Fatalf("wheel up left offset %d", m.helpScroll)
	}
	send(keyMsg("G"))
	if !strings.Contains(m.View(), "quit dirt") {
		t.Fatal("last binding should be reachable")
	}
	send(keyMsg("esc"))
	if m.mode != viewHosts {
		t.Fatal("help should dismiss to the originating view")
	}
	send(keyMsg("?"))
	if !strings.Contains(m.View(), "Navigation") {
		t.Fatal("reopening help should reset the scroll position")
	}
}

func TestUpdateRoutesColonToCommanding(t *testing.T) {
	m := updateFixture()
	model, _ := m.Update(keyMsg(":"))
	m = model.(Model)
	if !m.commanding {
		t.Error(": should enter command palette mode")
	}
}

func TestUpdateRoutesSlashToFiltering(t *testing.T) {
	m := updateFixture()
	model, _ := m.Update(keyMsg("/"))
	m = model.(Model)
	if !m.filtering {
		t.Error("/ should enter filter mode")
	}
}

func TestUpdateConfirmingShortcircuitsNormalKeys(t *testing.T) {
	m := updateFixture()
	m.confirming = true
	m.confirmAction = "shutdown"
	m.confirmName = "alpha"
	// Sending 'q' while confirming should NOT quit — the confirm
	// handler treats any non-y key as cancel and consumes it.
	model, _ := m.Update(keyMsg("q"))
	m = model.(Model)
	if m.confirming {
		t.Error("q during confirm should cancel, not pass through")
	}
}

func TestUpdateFilterAccumulatesAndClearsOnEsc(t *testing.T) {
	m := updateFixture()
	m.filtering = true
	for _, ch := range "alp" {
		model, _ := m.Update(keyMsg(string(ch)))
		m = model.(Model)
	}
	if m.filter != "alp" {
		t.Errorf("filter=%q, want 'alp'", m.filter)
	}
	model, _ := m.Update(keyMsg("esc"))
	m = model.(Model)
	if m.filtering {
		t.Error("esc should leave filter mode")
	}
}

func TestUpdateCommandingTabCompletes(t *testing.T) {
	m := updateFixture()
	m.commanding = true
	m.command = "the"
	model, _ := m.Update(keyMsg("tab"))
	m = model.(Model)
	if m.command != "theme" {
		t.Errorf("Tab should complete 'the' → 'theme', got %q", m.command)
	}
}

func TestUpdateCommandingEnterRunsExec(t *testing.T) {
	m := updateFixture()
	m.commanding = true
	m.command = "mark all"
	model, _ := m.Update(keyMsg("enter"))
	m = model.(Model)
	if m.commanding {
		t.Error("enter should leave commanding mode")
	}
	if m.markCount() != 1 {
		t.Errorf(":mark all should mark 1 visible domain, got %d", m.markCount())
	}
}

// TestUpdateWindowSizeMsgIsAccepted is reserved for a future addition
// — tea.WindowSizeMsg drives layout and is worth covering, but the
// existing render tests already exercise the layout paths with
// explicit width / height fields, so we don't duplicate here.

func TestViewSurvivesWithNoSnap(t *testing.T) {
	m := Model{width: 80, height: 24}
	out := m.View()
	if out == "" {
		t.Error("View() with no snap should still render something (splash)")
	}
}

func TestViewWithErrorShowsError(t *testing.T) {
	m := Model{
		err:    errFake("connection refused"),
		width:  80,
		height: 24,
	}
	out := stripANSI(m.View())
	if !contains(out, "connection refused") {
		t.Errorf("error should appear in View output, got:\n%s", out)
	}
}

// contains is a tiny helper because strings.Contains lives in
// strings — we keep the imports here lean for one assertion.
func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

func TestFleetStartupUsesConfiguredHostsOnce(t *testing.T) {
	hosts := hostsLoadedMsg{list: []config.Host{
		{Name: "server01", URI: "test:///one"},
		{Name: "server02", URI: "test:///two"},
	}}
	for _, tc := range []struct {
		name      string
		auto      bool
		count     int
		wantFleet bool
	}{
		{"default multiple hosts", true, 2, true},
		{"default single host", true, 1, false},
		{"explicit URI", false, 2, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := New(nil)
			if tc.auto {
				m = m.WithAutoFleet()
			}
			loaded := hosts
			loaded.list = loaded.list[:tc.count]
			model, _ := m.Update(loaded)
			m = model.(Model)
			if m.fleetMain != tc.wantFleet || m.mode != viewMain || m.autoFleet {
				t.Fatalf("unexpected startup scope fleet=%t, mode=%v, auto=%t", m.fleetMain, m.mode, m.autoFleet)
			}
			if tc.wantFleet {
				if len(m.allOpening) != 2 {
					t.Fatalf("expected both connections, got %v", m.allOpening)
				}
				m.client = &fleetActionBackend{uri: loaded.list[0].URI}
				m, _ = m.connectToHost(loaded.list[0].URI, loaded.list[0].Name)
				model, _ = m.Update(loaded)
				if model.(Model).fleetMain {
					t.Fatal("reloading hosts overrode explicit single-host scope")
				}
			}
		})
	}
}

func TestAllAndFleetKeepSeparateHostSelections(t *testing.T) {
	m := New(nil)
	m.hosts = []config.Host{{Name: "one", URI: "test:///one"}, {Name: "two", URI: "test:///two"}}
	m.hostMarks["two"] = true
	for _, cmd := range []string{"fleet", "all", "vm", "fleet"} {
		m, _ = m.execCommand(cmd)
		want := 2
		if cmd == "fleet" {
			want = 1
		}
		if !m.fleetMain || len(m.fleetHosts()) != want || len(m.allOpening) != want || !m.hostMarks["two"] {
			t.Fatalf(":%s lost host selection: hosts=%v, pending=%v, marks=%v", cmd, m.fleetHosts(), m.allOpening, m.hostMarks)
		}
	}
}
