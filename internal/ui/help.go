package ui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// helpPage lays out the body at the current width before counting scrollable
// lines. Wrapped descriptions count as terminal rows, too.
func (m Model) helpPage() (lines []string, pageSize, offset int) {
	width := m.contentWidth()
	height := m.height
	if height <= 0 {
		height = 24
	}
	helpSections := []helpSection{
		{
			title: "Navigation",
			rows: []helpRow{
				{"j / ↓", "move down"},
				{"k / ↑", "move up"},
				{"g / Home", "jump to top"},
				{"G / End", "jump to bottom"},
				{"Ctrl-d / PgDn", "page down"},
				{"Ctrl-u / PgUp", "page up"},
				{"left click", "select a row"},
				{"scroll wheel", "move selection up/down"},
			},
		},
		{
			title: "Numeric prefix (vim-style counts)",
			rows: []helpRow{
				{"1–9", "begin a count (also after first digit)"},
				{"5j", "move 5 down"},
				{"20G", "jump to row 20 (1-indexed)"},
				{"5 space", "mark next 5 rows"},
				{"Esc", "clear pending count"},
			},
		},
		{
			title: "Filter & Sort",
			rows: []helpRow{
				{"/", "filter VM list by substring"},
				{":sort <col>", "sort by name/state/ip/os/vcpu/mem/mem_pct/cpu/uptime/tag"},
				{":sort <col> desc", "reverse direction"},
				{"click header", "sort by clicked column (toggle if active)"},
				{"Esc", "clear: pending count → marks → filter"},
			},
		},
		{
			title: "Marks & Bulk operations",
			rows: []helpRow{
				{"space", "toggle mark on cursor row, advance"},
				{"*", "invert marks on visible rows"},
				{"Esc", "clear marks (then filter)"},
				{":mark all", "mark every visible row"},
				{":mark invert", "flip marks on visible rows"},
				{":mark none", "clear all marks"},
				{":resume", "bulk-resume marked paused VMs"},
				{"s/S/D/R/p/U", "act on marks if set, else cursor row"},
				{"U above 20", "typed phrase confirmation"},
			},
		},
		{
			title: "Lifecycle (selected VM, or marks if set)",
			rows: []helpRow{
				{"s", "start (if stopped)"},
				{"S", "graceful shutdown"},
				{"D", "destroy — force off (asks y to confirm)"},
				{"R", "reboot (asks y to confirm)"},
				{"p", "pause running, resume paused (single-target toggle)"},
				{"o", "SSH (single-target only)"},
				{"M", "live migrate (single-target only)"},
				{"C", "clone a stopped VM (single-target only)"},
				{"A", "hot-plug device — d=disk, n=NIC"},
				{"X", "hot-remove device — d=disk by target, n=NIC by MAC"},
				{"c", "serial console — Linux"},
				{"v", "graphical console (virt-viewer) — any OS"},
				{"e", "edit XML in $EDITOR (virsh edit)"},
				{"Enter", "info pane (identity, hardware, disks, NICs…)"},
				{"x", "raw XML detail view"},
				{"U", "undefine — y keeps disks, d deletes storage too"},
			},
		},
		{
			title: "Grouping & Folding",
			rows: []helpRow{
				{":group os", "group by OS label"},
				{":group state", "group by state"},
				{":group arch", "group by architecture"},
				{":group tag", "group by first dirt tag"},
				{":group none", "ungroup"},
				{"z", "fold/unfold the group at the cursor"},
			},
		},
		{
			title: "Command palette & Views",
			rows: []helpRow{
				{":", "open command palette"},
				{"Tab", "cycle main → hosts → net → pool → snap"},
				{":snap", "snapshots of selected VM"},
				{":net", "libvirt networks"},
				{":pool", "storage pools"},
				{":host [name]", "open the picker or show VMs on a named host"},
				{":all", "show VMs on all configured hosts"},
				{":fleet", "show marked hosts (all if unmarked)"},
				{":perf", "performance graphs"},
				{":jobs", "background jobs (migrations, slow snapshots)"},
				{":vm", "VM list for the current host selection"},
				{":help", "this help screen"},
				{":q", "quit"},
			},
		},
		{
			title: "Hosts view",
			rows: []helpRow{
				{"j / k", "navigate hosts"},
				{"Enter", "show VMs on the selected host"},
				{"Space, then Esc", "mark hosts and show their VMs together"},
				{"a", "add host (two-step prompt)"},
				{"e", "edit hosts file in $EDITOR"},
				{"R / F5", "re-probe all hosts"},
				{"D / x", "remove selected (asks y)"},
				{"esc / q", "back to VM list"},
			},
		},
		{
			title: "Snapshots view",
			rows: []helpRow{
				{"j / k", "navigate snapshots"},
				{"c", "create snapshot (prompts for name)"},
				{"r", "revert to snapshot (asks y)"},
				{"D / x", "delete snapshot (asks y)"},
				{"R / F5", "refresh list"},
				{"esc / q", "back to VM list"},
			},
		},
		{
			title: "Networks view",
			rows: []helpRow{
				{"j / k", "navigate networks"},
				{"s / S", "start / stop network"},
				{"a", "toggle autostart"},
				{"Enter", "show DHCP leases"},
				{"R / F5", "refresh list"},
				{"esc / q", "back to VM list"},
			},
		},
		{
			title: "Leases view",
			rows: []helpRow{
				{"j / k", "navigate leases"},
				{"m", "make lease a static mapping (asks y)"},
				{"R / F5", "refresh list"},
				{"esc / q", "back to networks"},
			},
		},
		{
			title: "Pools view",
			rows: []helpRow{
				{"j / k", "navigate pools"},
				{"s / S", "start / stop pool"},
				{"Enter", "drill into pool's volumes"},
				{"R / F5", "refresh"},
				{"esc / q", "back"},
			},
		},
		{
			title: "Volumes view",
			rows: []helpRow{
				{"j / k", "navigate volumes"},
				{"c", "create new volume (name + size prompt)"},
				{"D", "delete volume (asks y)"},
				{"R / F5", "refresh"},
				{"esc / q", "back to pools"},
			},
		},
		{
			title: "Info view",
			rows: []helpRow{
				{"Enter", "open info pane"},
				{"j / k", "scroll one line"},
				{"PgUp / PgDn", "scroll half page"},
				{"g / G", "jump to top / bottom"},
				{"e", "edit XML in $EDITOR (virsh edit)"},
				{"p", "performance graphs for this VM"},
				{"x", "jump to raw XML for this VM"},
				{"esc / q", "close info view"},
			},
		},
		{
			title: "Performance graphs",
			rows: []helpRow{
				{":perf", "open via command palette"},
				{"p", "open from info view"},
				{"1 / 2 / 3 / 4", "CPU / MEM / DISK / NET tab"},
				{"h / l / ←/→", "prev / next tab"},
				{"esc / q", "back to VM list"},
			},
		},
		{
			title: "XML detail view",
			rows: []helpRow{
				{"x", "open raw XML view"},
				{"j/k / arrows", "scroll by line"},
				{"PgUp/PgDn / ←/→", "scroll by page"},
				{"g / Home", "top of XML"},
				{"G / End", "bottom of XML"},
				{"/", "incremental search"},
				{"n / N", "next / previous match"},
				{"Esc", "clear search; second Esc closes detail"},
				{"q", "close detail"},
			},
		},
		{
			title: "Application",
			rows: []helpRow{
				{"?", "toggle this help"},
				{"q / Ctrl-c", "quit dirt"},
			},
		},
	}

	if width >= 120 {
		split := (len(helpSections) + 1) / 2
		colWidth := (width - 2) / 2
		left := lipgloss.NewStyle().Width(colWidth).Render(ansi.Wrap(renderHelpColumn(helpSections[:split]), colWidth, ""))
		right := ansi.Wrap(renderHelpColumn(helpSections[split:]), colWidth, "")
		lines = strings.Split(lipgloss.JoinHorizontal(lipgloss.Top, left, "  ", right), "\n")
	} else {
		lines = strings.Split(ansi.Wrap(renderHelpColumn(helpSections), width, ""), "\n")
	}
	pageSize = min(height-1, len(lines))
	offset = min(m.helpScroll, len(lines)-pageSize)
	return
}

func (m Model) helpView() string {
	lines, pageSize, offset := m.helpPage()
	header := headerTitle.Render("dirt — help") + headerLabel.Render("   Esc close   ↑/↓ scroll   PgUp/PgDn page")
	header = ansi.Truncate(header, m.contentWidth(), "")
	return strings.Join(append([]string{header}, lines[offset:offset+pageSize]...), "\n")
}

func (m Model) handleHelpKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if key := msg.String(); key == "?" || key == "esc" || key == "q" {
		m.mode = m.prevMode
		m.prevMode = viewMain
		return m, nil
	}
	lines, pageSize, offset := m.helpPage()
	switch msg.String() {
	case "j", "down":
		offset++
	case "k", "up":
		offset--
	case "pgdown", "ctrl+d":
		offset += pageSize
	case "pgup", "ctrl+u":
		offset -= pageSize
	case "g", "home":
		offset = 0
	case "G", "end":
		offset = len(lines)
	}
	m.helpScroll = max(0, min(offset, len(lines)-pageSize))
	return m, nil
}

type helpSection struct {
	title string
	rows  []helpRow
}

type helpRow struct {
	key  string
	desc string
}

func renderHelpColumn(sections []helpSection) string {
	var b strings.Builder
	for i, sec := range sections {
		if i > 0 {
			b.WriteString("\n")
		}
		b.WriteString(headerTitle.Render(sec.title))
		b.WriteString("\n")
		for _, row := range sec.rows {
			b.WriteString("  ")
			b.WriteString(keyHint.Render(padRight(row.key, 18)))
			b.WriteString(" ")
			b.WriteString(headerValue.Render(row.desc))
			b.WriteString("\n")
		}
	}
	return strings.TrimSuffix(b.String(), "\n")
}
