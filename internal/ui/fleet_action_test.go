package ui

import (
	"fmt"
	tea "github.com/charmbracelet/bubbletea"
	"strings"
	"testing"

	"github.com/llcoolkm/dirt/internal/backend"
	"github.com/llcoolkm/dirt/internal/config"
	"github.com/llcoolkm/dirt/internal/lv"
)

type fleetActionBackend struct {
	backend.Backend
	uri      string
	shutdown string
	calls    []string
}

func (b *fleetActionBackend) URI() string { return b.uri }
func (b *fleetActionBackend) Close()      {}
func (b *fleetActionBackend) Shutdown(name string) error {
	b.shutdown = name
	b.calls = append(b.calls, "shutdown "+name)
	return nil
}

func (b *fleetActionBackend) record(action, name string) error {
	b.calls = append(b.calls, action+" "+name)
	return nil
}
func (b *fleetActionBackend) Start(name string) error    { return b.record("start", name) }
func (b *fleetActionBackend) Reboot(name string) error   { return b.record("reboot", name) }
func (b *fleetActionBackend) Destroy(name string) error  { return b.record("destroy", name) }
func (b *fleetActionBackend) Suspend(name string) error  { return b.record("pause", name) }
func (b *fleetActionBackend) Resume(name string) error   { return b.record("resume", name) }
func (b *fleetActionBackend) Undefine(name string) error { return b.record("undefine", name) }
func (b *fleetActionBackend) UndefineAndDelete(name string) ([]string, error) {
	return nil, b.record("undefine+delete", name)
}

func fleetActionFixture() (Model, *fleetActionBackend, *fleetActionBackend) {
	a := &fleetActionBackend{uri: "test:///a"}
	b := &fleetActionBackend{uri: "test:///b"}
	m := fakeModel("duplicate")
	m.client = a
	m.fleetMain = true
	m.allBackends = map[string]backend.Backend{"a": a, "b": b}
	m.allSnapshots = map[string]*lv.Snapshot{"a": m.snap, "b": m.snap}
	m.hosts = []config.Host{{Name: "a", URI: a.uri}, {Name: "b", URI: b.uri}}
	m.allSel = 1
	return m, a, b
}

func TestFleetConfirmationKeepsOriginalHost(t *testing.T) {
	m, a, b := fleetActionFixture()
	next, cmd := m.Update(keyMsg("S"))
	m = next.(Model)
	if cmd != nil || !m.confirming || m.confirmName != "duplicate@b" {
		t.Fatalf("unexpected fleet shutdown prompt %q", m.confirmName)
	}
	m.allSel = 0 // another host snapshot can reorder the table while the prompt is open
	_, cmd = m.Update(keyMsg("y"))
	if cmd == nil {
		t.Fatal("confirmation did not dispatch")
	}
	cmd()
	if b.shutdown != "duplicate" || a.shutdown != "" {
		t.Fatalf("shutdown dispatch a=%q b=%q", a.shutdown, b.shutdown)
	}
}

func TestFleetSnapshotCommandUsesSelectedHost(t *testing.T) {
	m, _, b := fleetActionFixture()
	m.marks["uuid-duplicate"] = true
	m, _ = m.execCommand("snap")
	if m.client != b || m.fleetMain || m.mode != viewSnapshots || m.snapshotsFor != "duplicate" || m.markCount() != 0 {
		t.Fatal("snapshot command did not drill into the selected host and VM")
	}
	if _, ok := m.allBackends["b"]; ok {
		t.Fatal("fleet retained ownership of transferred backend")
	}
}

func TestFleetInfoReturnsToDashboard(t *testing.T) {
	m, _, b := fleetActionFixture()
	m.filter = "duplicate"
	next, _ := m.Update(keyMsg("enter"))
	m = next.(Model)
	if m.client != b || m.mode != viewInfo {
		t.Fatal("Enter should open info for the VM on host b")
	}
	next, _ = m.Update(keyMsg("esc"))
	m = next.(Model)
	if !m.fleetMain || m.mode != viewMain || m.allSel != 1 || m.filter != "duplicate" {
		t.Fatal("Escape should restore the fleet dashboard, cursor and filter")
	}
}

func TestVMCommandPreservesScope(t *testing.T) {
	m, _, _ := fleetActionFixture()
	m.filter = "duplicate"
	typeVM := func() {
		for _, key := range []string{":", "v", "m", "enter"} {
			updated, _ := m.Update(keyMsg(key))
			m = updated.(Model)
		}
	}
	typeVM()
	if !m.fleetMain || m.allSel != 1 {
		t.Fatal(":vm left the fleet or moved its cursor")
	}
	updated, _ := m.Update(keyMsg("enter"))
	m = updated.(Model)
	typeVM()
	if m.mode != viewMain || !m.fleetMain || m.filter != "duplicate" {
		t.Fatal(":vm did not restore the originating fleet from VM info")
	}
	m.fleetMain = false
	m.mode = viewHosts
	typeVM()
	if m.mode != viewMain || m.fleetMain {
		t.Fatal(":vm changed single-host scope")
	}
}

func TestHostPickerOpensVMs(t *testing.T) {
	m, a, b := fleetActionFixture()
	m.mode = viewHosts
	m.filter = "b"
	updated, _ := m.Update(keyMsg("enter"))
	m = updated.(Model)
	if m.fleetMain || m.mode != viewMain || m.client != a || m.filter != "" {
		t.Fatal("selecting current host should open its VM list")
	}
	m.mode = viewHosts
	m.hostsSel = 1
	updated, cmd := m.Update(keyMsg("enter"))
	if cmd == nil {
		t.Fatal("selecting another host should request a connection")
	}
	updated, _ = updated.(Model).Update(connectedMsg{uri: b.uri, nick: "b", client: b})
	m = updated.(Model)
	if m.fleetMain || m.mode != viewMain || m.client != b {
		t.Fatal("selecting another host should open that host's VM list")
	}
}

func TestHostMarksApplyWhenLeavingPicker(t *testing.T) {
	for _, key := range []string{"esc", "q", "tab", "shift+tab", ":vm"} {
		t.Run(key, func(t *testing.T) {
			m, _, _ := fleetActionFixture()
			m.fleetMain = false
			m.mode = viewHosts
			send := func(k string) {
				updated, _ := m.Update(keyMsg(k))
				m = updated.(Model)
			}
			send(" ")
			send("down")
			send(" ")
			if key == ":vm" {
				for _, k := range []string{":", "v", "m", "enter"} {
					send(k)
				}
			} else {
				send(key)
			}
			if m.mode != viewMain || !m.fleetMain || m.hostMarksChanged || len(m.allRows()) != 2 {
				t.Fatal("returning from picker did not display both marked hosts")
			}
			// Editing the picker also replaces an explicit all-host scope.
			m, _ = m.execCommand("all")
			m, _ = m.execCommand("host")
			send(" ")
			send("esc")
			rows := m.allRows()
			if m.allConfigured || len(rows) != 1 || rows[0].host != "b" {
				t.Fatal("unmarked host remained visible")
			}
			m, _ = m.execCommand("host")
			send("down")
			send(" ")
			send("esc")
			if len(m.fleetHosts()) != 2 || m.allOpening["a"] == "" {
				t.Fatal("clearing the final mark should reconnect all hosts")
			}
		})
	}
}

func TestHostEnterOverridesEditedMarks(t *testing.T) {
	m, a, _ := fleetActionFixture()
	m.mode = viewHosts
	for _, key := range []string{" ", "enter"} {
		updated, _ := m.Update(keyMsg(key))
		m = updated.(Model)
	}
	if m.mode != viewMain || m.fleetMain || m.hostMarksChanged || m.client != a || !m.hostMarks["a"] {
		t.Fatal("Enter should open just the selected host and retain marks for :fleet")
	}
}

func TestMarkedFleetLifecycle(t *testing.T) {
	for _, tc := range []struct {
		key, action, confirm string
		state                lv.State
	}{
		{"s", "start", "", lv.StateShutoff},
		{"S", "shutdown", "Y", lv.StateRunning},
		{"R", "reboot", "y", lv.StateRunning},
		{"D", "destroy", "y", lv.StateRunning},
		{"p", "pause", "y", lv.StateRunning},
		{"resume", "resume", "", lv.StatePaused},
		{"U", "undefine", "y", lv.StateCrashed},
		{"U", "undefine+delete", "d", lv.StateShutoff},
	} {
		t.Run(tc.action, func(t *testing.T) {
			m, a, b := fleetActionFixture()
			for _, host := range []string{"a", "b"} {
				m.allSnapshots[host] = &lv.Snapshot{Domains: []lv.Domain{
					{Name: "dup", UUID: "same", State: tc.state},
					{Name: "skip", UUID: "skip", State: lv.StateNoState},
				}}
			}
			m.markAllVisible()
			m.filter = "no-such-vm"
			var cmd func() tea.Msg
			if tc.key == "resume" {
				m, cmd = m.execCommand("resume")
			} else {
				next, action := m.Update(keyMsg(tc.key))
				m, cmd = next.(Model), action
			}
			if tc.confirm != "" {
				if cmd != nil || !m.confirming || !m.confirmBulk || !strings.Contains(m.statusView(), "2 hidden") {
					t.Fatalf("expected confirmation for both hidden VMs: %q", m.statusView())
				}
				m.clearMarks() // confirmation retains the original eligible targets
				_, cmd = m.Update(keyMsg(tc.confirm))
			}
			if cmd == nil {
				t.Fatal("missing lifecycle dispatch")
			}
			result := cmd().(bulkActionResultMsg)
			if result.count != 2 || len(result.failed) != 0 || len(result.fleetHosts) != 2 {
				t.Fatalf("bad result: %+v", result)
			}
			for _, backend := range []*fleetActionBackend{a, b} {
				if len(backend.calls) != 1 || backend.calls[0] != tc.action+" dup" {
					t.Fatalf("%s received %v", backend.uri, backend.calls)
				}
			}
		})
	}
}

func TestFleetTypedUndefineAndCancel(t *testing.T) {
	for _, phrase := range []string{"undefine 20", "undefine 21 delete"} {
		m, a, b := fleetActionFixture()
		m.allSnapshots = map[string]*lv.Snapshot{"a": {}, "b": {}}
		for i := 0; i <= bulkUndefineCeiling; i++ {
			host := []string{"a", "b"}[i%2]
			name := fmt.Sprintf("vm%d", i)
			snap := m.allSnapshots[host]
			snap.Domains = append(snap.Domains, lv.Domain{Name: name, UUID: name, State: lv.StateShutoff})
		}
		m.markAllVisible()
		m.filter = "no-such-vm"
		next, cmd := m.Update(keyMsg("U"))
		m = next.(Model)
		if cmd != nil || !m.confirmTyping || !strings.Contains(m.statusView(), "21 hidden") {
			t.Fatalf("expected typed confirmation: %q", m.statusView())
		}
		for _, r := range phrase {
			next, _ = m.Update(keyMsg(string(r)))
			m = next.(Model)
		}
		next, cmd = m.Update(keyMsg("enter"))
		if next.(Model).fleetConfirm != nil {
			t.Fatal("target list survived confirmation")
		}
		if phrase == "undefine 20" {
			if cmd != nil {
				t.Fatal("wrong phrase dispatched")
			}
			continue
		}
		result := cmd().(bulkActionResultMsg)
		if len(result.failed) != 0 || len(a.calls)+len(b.calls) != 21 || result.action != "undefine+delete" {
			t.Fatalf("typed delete did not target exactly the captured VMs: %+v", result)
		}
	}
}

func TestFleetConfirmSkipsReusedVMName(t *testing.T) {
	m, a, b := fleetActionFixture()
	m.markAllVisible()
	next, _ := m.Update(keyMsg("D"))
	m = next.(Model)
	m.allSnapshots["b"] = &lv.Snapshot{Domains: []lv.Domain{{Name: "duplicate", UUID: "replacement", State: lv.StateRunning}}}
	_, cmd := m.Update(keyMsg("y"))
	result := cmd().(bulkActionResultMsg)
	if len(result.failed) != 1 || len(a.calls) != 1 || len(b.calls) != 0 {
		t.Fatalf("replacement VM received captured action: %+v a=%v b=%v", result, a.calls, b.calls)
	}
}
