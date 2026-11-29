package ui

import (
	"strings"
	"testing"
)

// A host sort chosen in the fleet dashboard must not leave a single host's
// list, which has no HOST column, in an unlabelled order.
func TestHostSortOrdersSingleHostListByName(t *testing.T) {
	m := fakeModel("bravo", "alpha", "charlie")
	m.sortColumn, m.sortDesc = sortByHost, true

	var got []string
	for _, d := range m.visibleDomains() {
		got = append(got, d.Name)
	}
	if strings.Join(got, ",") != "charlie,bravo,alpha" {
		t.Fatalf("host sort in single-host list gave %v, want name descending", got)
	}

	m.width, m.height = 120, 30
	header := stripANSI(m.listView())
	if !strings.Contains(header, "NAME▼") {
		t.Errorf("NAME column lacks the active sort arrow:\n%s", header)
	}

	// The arrow is on NAME, so clicking NAME reverses that order.
	m = m.headerClickSort(3)
	if m.sortColumn != sortByName || m.sortDesc {
		t.Errorf("clicking NAME gave sort=%v desc=%v, want name ascending", m.sortColumn, m.sortDesc)
	}
}
