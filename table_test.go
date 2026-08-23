package table

import (
	"strings"
	"testing"
	"unicode/utf8"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// separatorPositions returns the display-column position of every column
// separator in a rendered line. A bent grid shows up as differing positions
// between rows; lipgloss.Width alone cannot see it.
func separatorPositions(line string) []int {
	var pos []int
	col := 0
	for _, r := range ansi.Strip(line) {
		if r == '│' || r == '┼' {
			pos = append(pos, col)
		}
		col += ansi.StringWidth(string(r))
	}
	return pos
}

func renderLines(t *testing.T, headers []string, rows [][]string, w, h int) []string {
	t.Helper()
	m := New()
	m.SetHeaders(headers)
	m.SetRows(rows)
	m.SetSize(w, h)
	return strings.Split(m.View(), "\n")
}

// isBorderLine reports whether a line is one of the horizontal rules between
// rows rather than a header/data row.
func isBorderLine(line string) bool {
	return strings.Trim(ansi.Strip(line), "─┼") == ""
}

// assertGridAligns checks that separators sit at identical columns on every
// row. Data rows and border rules use different glyphs, so they are compared
// as two groups.
func assertGridAligns(t *testing.T, lines []string) {
	t.Helper()
	var want []int
	haveWant := false
	for i, line := range lines {
		if isBorderLine(line) {
			continue
		}
		got := separatorPositions(line)
		if !haveWant {
			// A fully scrolled view can legitimately show no separators; the
			// check is that every row agrees with the first.
			want, haveWant = got, true
			continue
		}
		if len(got) != len(want) {
			t.Errorf("line %d: %d separators, want %d\n  %q", i, len(got), len(want), ansi.Strip(line))
			continue
		}
		for j := range want {
			if got[j] != want[j] {
				t.Errorf("line %d: separator %d at column %d, want %d\n  %q", i, j, got[j], want[j], ansi.Strip(line))
				break
			}
		}
	}
}

// assertFitsWidth checks no rendered line overflows the viewport.
func assertFitsWidth(t *testing.T, lines []string, width int) {
	t.Helper()
	for i, line := range lines {
		if got := lipgloss.Width(line); got > width {
			t.Errorf("line %d is %d columns, want at most %d\n  %q", i, got, width, ansi.Strip(line))
		}
	}
}

func assertValidUTF8(t *testing.T, lines []string) {
	t.Helper()
	for i, line := range lines {
		if !utf8.ValidString(line) {
			t.Errorf("line %d is not valid UTF-8: %q", i, line)
		}
	}
}

// Test cases drawn from the note: Latin-1 accents (1 col, 2 bytes), CJK
// (2 cols, 3 bytes), emoji (2 cols, 4 bytes), and box-drawing marks.
var wideHeaders = []string{"Mark", "Team", "Note"}

var wideRows = [][]string{
	{"✓", "Atlético Madrid", "won"},
	{"*", "Ipswich Town", "won"},
	{"…", "1. FC Köln", "drew"},
	{"✓", "Deportivo La Coruña", "lost"},
	{"*", "你好世界", "cjk"},
	{"👋", "Málaga", "emoji"},
}

func TestColumnsLineUpWithMultibyteContent(t *testing.T) {
	lines := renderLines(t, wideHeaders, wideRows, 60, 20)
	if n := len(separatorPositions(lines[0])); n != 2 {
		t.Fatalf("header has %d separators, want 2: %q", n, ansi.Strip(lines[0]))
	}
	assertGridAligns(t, lines)
	assertValidUTF8(t, lines)
	assertFitsWidth(t, lines, 60)
}

func TestColumnsLineUpWhenTruncating(t *testing.T) {
	// Narrow enough that the team column must be cut mid-name
	lines := renderLines(t, wideHeaders, wideRows, 26, 20)
	if n := len(separatorPositions(lines[0])); n == 0 {
		t.Fatalf("header has no separators: %q", ansi.Strip(lines[0]))
	}
	assertGridAligns(t, lines)
	assertValidUTF8(t, lines)
	assertFitsWidth(t, lines, 26)
}

func TestColumnsLineUpWhenScrolledHorizontally(t *testing.T) {
	m := New()
	m.SetHeaders(wideHeaders)
	m.SetRows(wideRows)
	m.SetSize(20, 20)
	m.SetSelectionMode(SelectionCell)

	for col := range wideHeaders {
		m.selectedCol = col
		m.ensureVisible()
		lines := strings.Split(m.View(), "\n")
		assertGridAligns(t, lines)
		assertValidUTF8(t, lines)
		assertFitsWidth(t, lines, 20)
	}
}

func TestColumnWidthsUseDisplayColumnsNotBytes(t *testing.T) {
	tests := []struct {
		cell string
		want int // display columns
	}{
		{"Atlético Madrid", 15}, // 16 bytes
		{"Köln", 4},             // 5 bytes
		{"你好", 4},               // 6 bytes, 2 runes
		{"👋", 2},                // 4 bytes, 1 rune
		{"✓", 1},                // 3 bytes
		{lipgloss.NewStyle().Foreground(lipgloss.Color("9")).Render("x"), 1},
	}

	for _, tc := range tests {
		m := New()
		m.SetHeaders([]string{"h"})
		m.SetRows([][]string{{tc.cell}})
		m.calculateColumnWidths()

		// +2 for the cell padding the table adds
		if got := m.columnWidths[0]; got != tc.want+2 {
			t.Errorf("width of %q = %d, want %d", ansi.Strip(tc.cell), got, tc.want+2)
		}
	}
}

// A styled cell measures as its full escape sequence under len(), blowing the
// column out to ~32 columns.
func TestStyledCellDoesNotInflateColumn(t *testing.T) {
	styled := lipgloss.NewStyle().Foreground(lipgloss.Color("9")).Render("won")
	rows := [][]string{{"✓", "Atlético Madrid", styled}}

	m := New()
	m.SetHeaders(wideHeaders)
	m.SetRows(rows)
	m.calculateColumnWidths()

	if got := m.columnWidths[2]; got != len("Note")+2 {
		t.Errorf("styled cell inflated column to %d, want %d", got, len("Note")+2)
	}
}

// Truncation must cut on a grapheme boundary, never mid-rune.
func TestTruncationNeverSplitsARune(t *testing.T) {
	for _, name := range []string{"Atlético Madrid", "1. FC Köln", "你好世界", "👋👋👋"} {
		for w := 4; w <= 20; w++ {
			m := New()
			m.SetHeaders([]string{"Team"})
			m.SetRows([][]string{{name}})
			m.SetSize(w, 10)

			out := m.View()
			if !utf8.ValidString(out) {
				t.Errorf("width %d, %q: invalid UTF-8 output %q", w, name, out)
			}
			for i, line := range strings.Split(out, "\n") {
				if got := lipgloss.Width(line); got > w {
					t.Errorf("width %d, %q: line %d is %d columns", w, name, i, got)
				}
			}
		}
	}
}
