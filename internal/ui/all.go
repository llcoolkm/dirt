package ui

import (
	"fmt"
	"sort"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/llcoolkm/dirt/internal/backend"
	"github.com/llcoolkm/dirt/internal/config"
	"github.com/llcoolkm/dirt/internal/lv"
)

// Fleet rows include their libvirt host ahead of the configured VM columns.
var fleetHostColumn = column{id: "host", label: "HOST", width: 14, sort: sortByHost, leftAlign: true, required: true}

// allRow is a VM bundled with the nick of the host it lives on.
// The nick is the display key; backends are indexed by it.
type allRow struct {
	host string
	dom  lv.Domain
}

// ────────────────────────── Messages ──────────────────────────

// allBackendOpenedMsg arrives once per host as the connection
// completes (or fails). On success the client is stored in
// m.allBackends; on failure the err is stored in m.allErrs.
type allBackendOpenedMsg struct {
	nick   string
	uri    string
	client backend.Backend
	err    error
}

// allSnapshotMsg is one host's snapshot result, identified by nick.
type allSnapshotMsg struct {
	nick string
	uri  string
	snap *lv.Snapshot
	err  error
}

// allActionResultMsg is an action (start, shutdown, reboot, suspend,
// resume) completing on a domain inside the aggregated view. The nick
// lets us refresh just the affected host instead of every backend.
type allActionResultMsg struct {
	nick   string
	action string
	name   string
	err    error
}

// ────────────────────────── Commands ──────────────────────────

// allOpenBackendsCmd fans out connection attempts for every host in
// the list that we don't already have a backend for. Each host's
// result arrives independently as an allBackendOpenedMsg so the UI
// fills in progressively.
func allOpenBackendsCmd(hosts []config.Host, have map[string]backend.Backend, opening map[string]string) tea.Cmd {
	cmds := make([]tea.Cmd, 0, len(hosts))
	for _, h := range hosts {
		if _, ok := have[h.Name]; ok || opening[h.Name] == h.URI {
			continue
		}
		opening[h.Name] = h.URI
		h := h
		cmds = append(cmds, func() tea.Msg {
			c, err := lv.New(h.URI)
			return allBackendOpenedMsg{nick: h.Name, uri: h.URI, client: c, err: err}
		})
	}
	if len(cmds) == 0 {
		return nil
	}
	return tea.Batch(cmds...)
}

// allRefreshOneCmd fires a Snapshot() against the named backend so a
// single host can be re-sampled after an action without disturbing
// the others.
func allRefreshOneCmd(nick string, c backend.Backend) tea.Cmd {
	if c == nil {
		return nil
	}
	return func() tea.Msg {
		snap, err := c.Snapshot()
		return allSnapshotMsg{nick: nick, uri: c.URI(), snap: snap, err: err}
	}
}

// allActionCmd dispatches an action against the named domain on the
// given backend. Returns an allActionResultMsg tagged with the host
// nick so the post-action refresh can target the right host.
func allActionCmd(nick, action, name string, c backend.Backend, fn func(string) error) tea.Cmd {
	if c == nil {
		return nil
	}
	return func() tea.Msg {
		return allActionResultMsg{nick: nick, action: action, name: name, err: fn(name)}
	}
}

// allRefreshCmd fans out a Snapshot() against every open backend in
// parallel. Each per-host result arrives as an allSnapshotMsg.
func allRefreshCmd(backends map[string]backend.Backend) tea.Cmd {
	cmds := make([]tea.Cmd, 0, len(backends))
	for nick, c := range backends {
		nick := nick
		c := c
		cmds = append(cmds, func() tea.Msg {
			snap, err := c.Snapshot()
			return allSnapshotMsg{nick: nick, uri: c.URI(), snap: snap, err: err}
		})
	}
	if len(cmds) == 0 {
		return nil
	}
	return tea.Batch(cmds...)
}

// ────────────────────────── Aggregation ──────────────────────────

// allRows assembles the aggregated rows, applies the active filter,
// then sorts by the active column with the active direction.
func (m Model) allRows() []allRow {
	rows := make([]allRow, 0, 64)
	for nick, snap := range m.allSnapshots {
		if snap == nil {
			continue
		}
		for _, d := range snap.Domains {
			if !matchesAllFilter(d, nick, m.filter) {
				continue
			}
			rows = append(rows, allRow{host: nick, dom: d})
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if m.sortColumn == sortByHost {
			if a.host != b.host {
				if m.sortDesc {
					return a.host > b.host
				}
				return a.host < b.host
			}
			return a.dom.Name < b.dom.Name
		}
		ha, hb := m.allHistory[a.host][a.dom.UUID], m.allHistory[b.host][b.dom.UUID]
		if m.lessDomainMetrics(a.dom, b.dom, ha, hb, lv.GuestUptime{}, lv.GuestUptime{}) {
			return true
		}
		// Identical names are common across hosts. Break ties consistently
		// regardless of the order snapshots arrived or maps iterate.
		return a.dom.Name == b.dom.Name && a.host < b.host &&
			!m.lessDomainMetrics(b.dom, a.dom, hb, ha, lv.GuestUptime{}, lv.GuestUptime{})
	})
	return rows
}

func (m Model) fleetColumns() []column {
	cols := m.activeColumns
	if len(cols) == 0 {
		cols = vmColumns
	}
	cols = append([]column{fleetHostColumn}, cols...)
	// On narrow screens keep the host and VM name visible together.
	inner := max(1, m.contentWidth()-borderWidth-2)
	if columnsWidth(cols[:2]) > inner {
		cols[0].width = max(4, min(cols[0].width, inner/3))
		cols[1].width = max(4, inner-cols[0].width-3)
	}
	n := len(cols)
	for n > 2 && columnsWidth(cols[:n]) > inner {
		n--
	}
	return cols[:n]
}

func (m Model) allHeaderClick(x int) Model {
	cols := m.fleetColumns()
	widths := make([]int, len(cols))
	for i, c := range cols {
		widths[i] = c.width
	}
	if i, ok := clickedHeaderColIdx(x, widths); ok {
		if col := cols[i].sort; m.sortColumn == col {
			m.sortDesc = !m.sortDesc
		} else {
			m.sortColumn, m.sortDesc = col, false
		}
	}
	return m
}

func matchesAllFilter(d lv.Domain, host, filter string) bool {
	f := strings.TrimSpace(filter)
	if f == "" {
		return true
	}
	hay := strings.ToLower(d.Name + " " + d.IP + " " + d.OS + " " + host)
	return strings.Contains(hay, strings.ToLower(f))
}

// ────────────────────────── Render ──────────────────────────

// The fleet dashboard reserves room for the VM list and its prompts even on
// a short terminal. Mouse hit testing uses the same dimensions.
func (m Model) allHeaderHeight() int {
	h := m.headerPaneHeight()
	if m.height > 0 {
		h = min(h, max(0, m.height-6))
	}
	return h
}

func (m Model) allViewport(total int) (start, end int) {
	height := m.height
	if height <= 0 {
		height = 24
	}
	body := max(1, height-m.allHeaderHeight()-4) // table borders, column headers, prompt
	if len(m.allErrs) > 0 {
		body = max(1, body-1)
	}
	start = max(0, min(m.allSel-body+1, total-body))
	return start, min(total, start+body)
}

func (m Model) allView() string {
	width := m.contentWidth()
	all := m.allRows()
	cols := m.fleetColumns()
	rows := []string{renderHeaderRow(cols, m.sortColumn, m.sortDesc, len(cols))}
	start, end := m.allViewport(len(all))
	for i := start; i < end; i++ {
		r := all[i]
		rows = append(rows, renderVMTableRow(cols, r.dom, m.allHistory[r.host][r.dom.UUID], lv.GuestUptime{}, i == m.allSel, false, r.host))
	}
	if len(all) == 0 {
		hint := "no VMs" + filterSuffix(m.filter)
		if len(m.allSnapshots) == 0 && len(m.allErrs) == 0 {
			hint = "connecting…"
		}
		rows = append(rows, headerLabel.Render(" "+hint))
	}
	for i, line := range rows {
		rows[i] = ansi.Truncate(line, max(1, width-4), "")
	}
	table := listBox.Width(max(1, width-borderWidth)).Render(strings.Join(rows, "\n"))
	var parts []string
	if h := m.allHeaderHeight(); h > 0 {
		header := strings.Split(m.fleetDashboardHeader(all), "\n")
		for len(header) < h {
			header = append(header, "")
		}
		parts = append(parts, strings.Join(header[:h], "\n"))
	}
	parts = append(parts, table)
	var errors []string
	for host, err := range m.allErrs {
		if err != nil {
			errors = append(errors, host+": "+shortErr(err))
		}
	}
	if len(errors) > 0 {
		sort.Strings(errors)
		parts = append(parts, errorStyle.Render(ansi.Truncate(strings.Join(errors, " · "), width, "…")))
	}
	parts = append(parts, strings.SplitN(m.statusView(), "\n", 2)[0])
	return m.clipToScreen(strings.Join(parts, "\n"))
}

func (m Model) fleetDashboardHeader(rows []allRow) string {
	width := m.contentWidth()
	vmWidth, hostWidth := width, width
	wide := width >= sideBySideMinWidth
	if wide {
		vmWidth = width / 2
		hostWidth = width - vmWidth
	}
	vm := m.emptyVMBox(vmWidth)
	healthy := 0
	for nick := range m.allSnapshots {
		if m.allErrs[nick] == nil {
			healthy++
		}
	}
	hostLines := []string{headerTitle.Render("all hosts") + headerLabel.Render(fmt.Sprintf("   %d up · %d down", healthy, len(m.allErrs)))}
	if m.allSel >= 0 && m.allSel < len(rows) {
		r := rows[m.allSel]
		// Never apply guest-agent data from the single-host connection to a
		// same-named domain on another endpoint.
		sample := Model{fleetMain: true, history: m.allHistory[r.host]}
		if r.dom.State == lv.StateRunning {
			vm = sample.runningVMBox(r.dom, vmWidth)
		} else {
			vm = sample.idleVMBox(r.dom, vmWidth)
		}
		snap := m.allSnapshots[r.host]
		var running int
		var cpus uint
		var memory uint64
		for _, d := range snap.Domains {
			if d.State == lv.StateRunning {
				running++
				cpus += d.NrVCPU
				memory += d.MaxMemKB
			}
		}
		hostLines = append(hostLines, headerTitle.Render("host: "+r.host),
			fmt.Sprintf("VMs  %d running / %d total", running, len(snap.Domains)),
			fmt.Sprintf("Running VMs  %d vCPU · %s configured RAM", cpus, formatKB(memory)))
	}
	for i, line := range hostLines {
		hostLines[i] = ansi.Truncate(line, max(1, hostWidth-4), "…")
	}
	host := headerBox.Width(max(1, hostWidth-borderWidth)).Height(7).Render(strings.Join(hostLines, "\n"))
	if wide {
		return lipgloss.JoinHorizontal(lipgloss.Top, vm, host)
	}
	return lipgloss.JoinVertical(lipgloss.Left, host, vm)
}

// ────────────────────────── Mode entry / keys ──────────────────────────

// enterAllView switches to the aggregated view and kicks off any
// missing host connections plus an immediate refresh of those
// already open. The current scope determines which hosts participate.
func (m Model) enterAllView() (Model, tea.Cmd) {
	m.pendingHostURI = ""
	m.hostMarksChanged = false
	m.mode = viewMain
	if !m.fleetMain {
		m.allSel = 0
	}
	m.fleetMain = true
	m.autoFleet = false
	m.fleetReturnFilter = nil
	if m.allHistory == nil {
		m.allHistory = make(map[string]map[string]*domHistory)
	}
	if m.allOpening == nil {
		m.allOpening = make(map[string]string)
	}
	if m.allBackends == nil {
		m.allBackends = make(map[string]backend.Backend)
	}
	if m.allSnapshots == nil {
		m.allSnapshots = make(map[string]*lv.Snapshot)
	}
	if m.allErrs == nil {
		m.allErrs = make(map[string]error)
	}

	hosts := m.fleetHosts()
	if len(hosts) == 0 && m.client != nil {
		hosts = []config.Host{{Name: m.client.Hostname(), URI: m.client.URI()}}
	}
	m.pruneUnmarkedBackends(hosts)

	cmds := []tea.Cmd{
		allOpenBackendsCmd(hosts, m.allBackends, m.allOpening),
	}
	if len(m.allBackends) > 0 {
		cmds = append(cmds, allRefreshCmd(m.allBackends))
	}
	return m, tea.Batch(cmds...)
}

// fleetHosts returns the subset of m.hosts the master selected for
// the aggregated view. Marks empty (or all-false) means "every host"
// so first-time users see something when they enter :all.
func (m Model) fleetHosts() []config.Host {
	if m.allConfigured {
		return m.hosts
	}
	anyMark := false
	for _, on := range m.hostMarks {
		if on {
			anyMark = true
			break
		}
	}
	if !anyMark {
		return m.hosts
	}
	out := make([]config.Host, 0, len(m.hosts))
	for _, h := range m.hosts {
		if m.hostMarks[h.Name] {
			out = append(out, h)
		}
	}
	return out
}

// pruneUnmarkedBackends closes and drops any open backend whose host
// is no longer in keep (typically the current fleet set). Called when
// re-entering :fleet or refreshing so unmarking a host actually severs
// its connection instead of leaving it ticking in the background.
func (m *Model) pruneUnmarkedBackends(keep []config.Host) {
	wanted := make(map[string]string, len(keep))
	for _, h := range keep {
		wanted[h.Name] = h.URI
	}
	for nick, c := range m.allBackends {
		if c != nil && wanted[nick] == c.URI() {
			continue
		}
		if c != nil {
			c.Close()
		}
		delete(m.allBackends, nick)
	}
	for nick, snap := range m.allSnapshots {
		uri, keep := wanted[nick]
		if keep && (m.allBackends[nick] != nil || (snap != nil && snap.URI == uri)) {
			continue
		}
		delete(m.allSnapshots, nick)
		delete(m.allHistory, nick)
		delete(m.allErrs, nick)
	}
	for nick, uri := range m.allOpening {
		if wanted[nick] != uri {
			delete(m.allOpening, nick)
		}
	}
	for nick := range m.allErrs {
		if _, ok := wanted[nick]; !ok {
			delete(m.allErrs, nick)
		}
	}
}

// Close releases the current connection and every fleet connection.
func (m Model) Close() {
	if m.client != nil {
		m.client.Close()
	}
	for _, c := range m.allBackends {
		if c != nil {
			c.Close()
		}
	}
}

// handleAllKey handles keypresses while in the aggregated view.
func (m Model) handleAllKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.commanding {
		return m.handleCommandKey(msg)
	}
	if m.filtering {
		return m.handleFilterKey(msg)
	}
	if m.fleetConfirm != nil {
		cmd := m.fleetConfirm
		m.fleetConfirm = nil
		m.confirming = false
		m.confirmName, m.confirmAction = "", ""
		if msg.String() == "y" {
			return m, cmd
		}
		return m, nil
	}
	switch msg.String() {
	case "q", "ctrl+c":
		return m, tea.Quit
	case "?":
		m.prevMode = m.mode
		m.mode = viewHelp
		return m, nil
	case "esc":
		m.filter = ""
		return m, nil
	case "/":
		m.filtering = true
		m.filter = ""
		m.allSel = 0
		return m, nil
	case ":":
		m.commanding = true
		m.command = ""
		return m, nil
	case "r", "f5", "F5":
		return m.enterAllView()
	case "s", "S", "R", "p":
		row, client, ok := m.currentAllTarget()
		if !ok {
			return m, nil
		}
		var action string
		var fn func(string) error
		switch msg.String() {
		case "s":
			if row.dom.State != lv.StateRunning {
				return m, allActionCmd(row.host, "start", row.dom.Name, client, client.Start)
			}
		case "S":
			action, fn = "shutdown", client.Shutdown
		case "R":
			action, fn = "reboot", client.Reboot
		case "p":
			if row.dom.State == lv.StatePaused {
				return m, allActionCmd(row.host, "resume", row.dom.Name, client, client.Resume)
			}
			action, fn = "pause", client.Suspend
		}
		if fn != nil && row.dom.State == lv.StateRunning {
			m.confirming = true
			m.confirmAction = action
			m.confirmName = row.dom.Name + "@" + row.host
			m.fleetConfirm = allActionCmd(row.host, action, row.dom.Name, client, fn)
		}
		return m, nil
	case "enter", "x", "o", "c", "v", "e", "D", "U", "A", "X", "C", "M":
		focused, load, ok := m.focusFleetRow()
		if !ok {
			return focused, nil
		}
		next, action := focused.handleNormalKey(msg)
		drilled := next.(Model)
		if drilled.mode != viewMain {
			filter := m.filter
			drilled.fleetReturnFilter = &filter
		}
		return drilled, tea.Batch(load, action)
	case " ", "*", "z":
		m.flashf("select a host with :host for marking and grouping")
		return m, nil
	case "pgdown", "ctrl+d":
		m.allSel = max(0, min(len(m.allRows())-1, m.allSel+m.listBodyHeight()))
		return m, nil
	case "pgup", "ctrl+u":
		m.allSel = max(0, m.allSel-m.listBodyHeight())
		return m, nil
	}
	navSelect(msg.String(), &m.allSel, len(m.allRows()))
	return m, nil
}

// focusFleetRow transfers the selected host to the single-host controls.
// Resolve the row before changing context: names and UUIDs can repeat on
// different libvirt connections.
func (m Model) focusFleetRow() (Model, tea.Cmd, bool) {
	row, client, ok := m.currentAllTarget()
	if !ok {
		m.flashf("no VM selected")
		return m, nil, false
	}
	snap := m.allSnapshots[row.host]
	m.fleetMain = false
	m.mode = viewMain
	var load tea.Cmd
	if m.client == nil || client.URI() != m.client.URI() {
		delete(m.allBackends, row.host)
		m, load = m.applyConnected(connectedMsg{client: client, uri: client.URI(), nick: row.host})
	}
	m.snap = snap
	m.filter = ""
	m.clearMarks()
	delete(m.foldedGroups, groupKeyFor(row.dom, m.groupBy))
	for i, d := range m.visibleDomains() {
		if d.Name == row.dom.Name && d.UUID == row.dom.UUID {
			m.selected = i
			m.offset = 0
			return m, load, true
		}
	}
	m.flashf("VM disappeared: %s@%s", row.dom.Name, row.host)
	return m, load, false
}

// currentAllTarget returns the row at the cursor and its backend, or
// (_, _, false) when the cursor is out of range or the host's backend
// has not yet opened (e.g. the connection failed).
func (m Model) currentAllTarget() (allRow, backend.Backend, bool) {
	rows := m.allRows()
	if m.allSel < 0 || m.allSel >= len(rows) {
		return allRow{}, nil, false
	}
	r := rows[m.allSel]
	c, ok := m.allBackends[r.host]
	if !ok || c == nil {
		return r, nil, false
	}
	return r, c, true
}

func shortErr(err error) string {
	if err == nil {
		return ""
	}
	s := err.Error()
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	if len(s) > 80 {
		s = s[:77] + "…"
	}
	return s
}
