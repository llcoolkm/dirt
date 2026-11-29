package ui

import (
	"testing"

	"github.com/llcoolkm/dirt/internal/backend"
	"github.com/llcoolkm/dirt/internal/config"
	"github.com/llcoolkm/dirt/internal/lv"
)

type fleetActionBackend struct {
	backend.Backend
	uri      string
	shutdown string
}

func (b *fleetActionBackend) URI() string { return b.uri }
func (b *fleetActionBackend) Close()      {}
func (b *fleetActionBackend) Shutdown(name string) error {
	b.shutdown = name
	return nil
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
