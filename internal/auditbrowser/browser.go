// Package auditbrowser provides an interactive terminal UI to browse audit files.
package auditbrowser

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/list"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/soerenschneider/barnacle/internal/audit"
)

const (
	timeFormat = time.DateTime

	// Number of lines used by the header and footer of the detail view.
	detailChromeHeight = 2
	// Margin subtracted from the terminal width when wrapping the detail view, and the lower bound of the result.
	wrapMargin   = 2
	minWrapWidth = 10
	// Indentation of directories and of the files within them in the detail view.
	indentGroup = 2
	indentItem  = 4
	// Number of distinct directories required to trim their common prefix.
	minDirsToTrim = 2

	percent = 100
)

var (
	titleStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("230")).Background(lipgloss.Color("62")).
			Padding(0, 1)
	sectionStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("39")).MarginTop(1)
	errorStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("196"))
	arrowStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("242"))
	dirStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("214"))
	helpStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("241"))
)

type item struct {
	entry audit.Entry
}

func (i item) Title() string {
	when := i.entry.When()
	if when.IsZero() {
		return filepath.Base(i.entry.File)
	}
	return when.Local().Format(timeFormat) //nolint:gosmopolitan // the UI shows times in the user's time zone
}

func (i item) Description() string {
	if i.entry.Err != nil {
		return errorStyle.Render("unreadable: " + i.entry.Err.Error())
	}
	a := i.entry.Audit
	parts := []string{
		fmt.Sprintf("%d moved", len(a.FilesMoved)),
		fmt.Sprintf("%d dirs", len(a.DirectoriesCreated)),
		fmt.Sprintf("%d deleted", len(a.FilesDeleted)),
		fmt.Sprintf("%d trashed", len(a.FilesTrashed)),
	}
	desc := strings.Join(parts, " · ")
	if len(a.Errors) > 0 {
		desc += " · " + errorStyle.Render(fmt.Sprintf("%d errors", len(a.Errors)))
	}
	return desc
}

// FilterValue includes all paths so filtering finds the runs that touched a given file.
func (i item) FilterValue() string {
	a := i.entry.Audit
	moves := slices.Concat(a.FilesMoved, a.FilesTrashed)
	parts := make([]string, 0, 1+len(a.DirectoriesCreated)+2*len(moves)+len(a.FilesDeleted))
	parts = append(parts, i.Title())
	parts = append(parts, a.DirectoriesCreated...)
	for _, m := range moves {
		parts = append(parts, m.From, m.To)
	}
	parts = append(parts, a.FilesDeleted...)
	return strings.Join(parts, " ")
}

type viewState int

const (
	stateList viewState = iota
	stateDetail
)

type detailKeyMap struct {
	Back key.Binding
	Next key.Binding
	Prev key.Binding
	Quit key.Binding
}

var detailKeys = detailKeyMap{
	Back: key.NewBinding(key.WithKeys("esc", "q", "backspace", "left", "h"), key.WithHelp("esc/q", "back")),
	Next: key.NewBinding(key.WithKeys("n", "]"), key.WithHelp("n", "older")),
	Prev: key.NewBinding(key.WithKeys("p", "["), key.WithHelp("p", "newer")),
	Quit: key.NewBinding(key.WithKeys("ctrl+c"), key.WithHelp("ctrl+c", "quit")),
}

type model struct {
	list     list.Model
	viewport viewport.Model
	state    viewState
	width    int
	height   int
	aliases  aliases
}

func newModel(dir string, entries []audit.Entry, opts Options) model {
	items := make([]list.Item, len(entries))
	for i := range entries {
		items[i] = item{entry: entries[i]}
	}

	l := list.New(items, list.NewDefaultDelegate(), 0, 0)
	l.Title = "Audit history · " + dir
	l.SetStatusBarItemName("run", "runs")
	l.AdditionalShortHelpKeys = func() []key.Binding {
		return []key.Binding{key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "details"))}
	}

	return model{list: l, viewport: viewport.New(), aliases: newAliases(opts)}
}

func (m model) Init() tea.Cmd {
	return tea.RequestBackgroundColor
}

//nolint:ireturn // the signature is mandated by bubbletea's tea.Model interface
func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.BackgroundColorMsg:
		isDark := msg.IsDark()
		m.list.Styles = list.DefaultStyles(isDark)
		delegate := list.NewDefaultDelegate()
		delegate.Styles = list.NewDefaultItemStyles(isDark)
		m.list.SetDelegate(delegate)
		return m, nil

	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.list.SetSize(msg.Width, msg.Height)
		m.viewport.SetWidth(msg.Width)
		m.viewport.SetHeight(msg.Height - detailChromeHeight)
		if m.state == stateDetail {
			m = m.renderDetail()
		}
		return m, nil

	case tea.KeyPressMsg:
		if m.state == stateDetail {
			switch {
			case key.Matches(msg, detailKeys.Quit):
				return m, tea.Quit
			case key.Matches(msg, detailKeys.Back):
				m.state = stateList
				return m, nil
			case key.Matches(msg, detailKeys.Next):
				m.list.CursorDown()
				m = m.renderDetail()
				return m, nil
			case key.Matches(msg, detailKeys.Prev):
				m.list.CursorUp()
				m = m.renderDetail()
				return m, nil
			}
			var cmd tea.Cmd
			m.viewport, cmd = m.viewport.Update(msg)
			return m, cmd
		}

		if msg.String() == "enter" && m.list.FilterState() != list.Filtering && m.list.SelectedItem() != nil {
			m.state = stateDetail
			m = m.renderDetail()
			return m, nil
		}

	default:
		// all other messages are handled by the list below
	}

	var cmd tea.Cmd
	m.list, cmd = m.list.Update(msg)
	return m, cmd
}

func (m model) View() tea.View {
	v := tea.NewView(m.content())
	v.AltScreen = true
	return v
}

func (m model) content() string {
	if m.state == stateList {
		return m.list.View()
	}

	title := "Run"
	if selected, ok := m.list.SelectedItem().(item); ok {
		title = selected.Title()
	}
	header := titleStyle.Render(title)
	footer := helpStyle.Render(fmt.Sprintf("%3.f%% · ↑/↓ scroll · n/p older/newer · esc back · ctrl+c quit",
		m.viewport.ScrollPercent()*percent))
	return header + "\n" + m.viewport.View() + "\n" + footer
}

// renderDetail renders the selected entry into the viewport.
func (m model) renderDetail() model {
	selected, ok := m.list.SelectedItem().(item)
	if !ok {
		return m
	}
	m.viewport.SetContent(renderEntry(selected.entry, m.width, m.aliases))
	m.viewport.GotoTop()
	return m
}

// entryRenderer renders the details of an audit entry.
type entryRenderer struct {
	sb        strings.Builder
	wrapWidth int
	as        aliases
}

func renderEntry(e audit.Entry, width int, as aliases) string {
	r := &entryRenderer{wrapWidth: max(width-wrapMargin, minWrapWidth), as: as}

	r.write(r.indent(0, arrowStyle.Render(e.File)))
	if e.Err != nil {
		r.write(errorStyle.Render("could not read audit file: "+e.Err.Error()) + "\n")
		return r.sb.String()
	}

	a := e.Audit
	if a.Version != "" {
		r.write(arrowStyle.Render("version "+a.Version) + "\n")
	}

	r.moves("Files moved", a.FilesMoved)
	r.paths("Directories created", a.DirectoriesCreated)
	r.moves("Files trashed", a.FilesTrashed)
	r.paths("Files deleted", a.FilesDeleted)

	if len(a.Errors) > 0 {
		r.section("Errors", len(a.Errors))
		for _, msg := range a.Errors {
			r.write(r.indent(indentGroup, errorStyle.Render(msg)))
		}
	}

	if a.IsEmpty() && len(a.Errors) == 0 {
		r.write("\nNothing recorded in this run.\n")
	}

	return r.sb.String()
}

// write appends text, writing to a strings.Builder never fails.
func (r *entryRenderer) write(text string) {
	_, _ = r.sb.WriteString(text)
}

func (r *entryRenderer) indent(n int, text string) string {
	return lipgloss.NewStyle().Width(r.wrapWidth).PaddingLeft(n).Render(text) + "\n"
}

func (r *entryRenderer) section(title string, n int) {
	r.write(sectionStyle.Render(fmt.Sprintf("%s (%d)", title, n)) + "\n")
}

func (r *entryRenderer) prefixLine(label string, t trimmer) {
	if t.prefix != "" {
		r.write(r.indent(indentGroup, arrowStyle.Render(label+" "+t.as.shorten(t.prefix))))
	}
}

func (r *entryRenderer) moves(title string, ms []audit.FileMove) {
	if len(ms) == 0 {
		return
	}
	r.section(title, len(ms))
	groups := groupMoves(ms)
	fromDirs := make([]string, 0, len(groups))
	toDirs := make([]string, 0, len(groups))
	for _, g := range groups {
		fromDirs = append(fromDirs, g.fromDir)
		toDirs = append(toDirs, g.toDir)
	}
	fromTrim, toTrim := newTrimmer(fromDirs, r.as), newTrimmer(toDirs, r.as)
	r.prefixLine("from:", fromTrim)
	r.prefixLine("to:  ", toTrim)

	for _, g := range groups {
		r.write(r.indent(indentGroup, dirStyle.Render(fromTrim.rel(g.fromDir))))
		if g.toDir != g.fromDir {
			r.write(r.indent(indentGroup, arrowStyle.Render("→ ")+dirStyle.Render(toTrim.rel(g.toDir))))
		}
		for _, mv := range g.moves {
			from, to := filepath.Base(mv.From), filepath.Base(mv.To)
			line := from
			if from != to {
				line += arrowStyle.Render(" → ") + to
			}
			r.write(r.indent(indentItem, line))
		}
	}
}

func (r *entryRenderer) paths(title string, ps []string) {
	if len(ps) == 0 {
		return
	}
	r.section(title, len(ps))
	groups := groupPaths(ps)
	dirs := make([]string, len(groups))
	for i, g := range groups {
		dirs[i] = g.dir
	}
	trim := newTrimmer(dirs, r.as)
	r.prefixLine("in:", trim)

	for _, g := range groups {
		r.write(r.indent(indentGroup, dirStyle.Render(trim.rel(g.dir))))
		for _, name := range g.names {
			r.write(r.indent(indentItem, name))
		}
	}
}

type moveGroup struct {
	fromDir string
	toDir   string
	moves   []audit.FileMove
}

// groupMoves groups moves sharing the same source and destination directory, keeping the order of first appearance.
func groupMoves(ms []audit.FileMove) []moveGroup {
	var groups []moveGroup
	index := map[[2]string]int{}
	for _, mv := range ms {
		k := [2]string{filepath.Dir(mv.From), filepath.Dir(mv.To)}
		i, ok := index[k]
		if !ok {
			i = len(groups)
			index[k] = i
			groups = append(groups, moveGroup{fromDir: k[0], toDir: k[1]})
		}
		groups[i].moves = append(groups[i].moves, mv)
	}
	return groups
}

type pathGroup struct {
	dir   string
	names []string
}

// groupPaths groups paths by their parent directory, keeping the order of first appearance.
func groupPaths(ps []string) []pathGroup {
	var groups []pathGroup
	index := map[string]int{}
	for _, p := range ps {
		dir := filepath.Dir(p)
		i, ok := index[dir]
		if !ok {
			i = len(groups)
			index[dir] = i
			groups = append(groups, pathGroup{dir: dir})
		}
		groups[i].names = append(groups[i].names, filepath.Base(p))
	}
	return groups
}

// Options configures how audit entries are displayed.
type Options struct {
	// Dirs maps a label to a well-known directory, e.g. "loot" to the loot dir. Paths within these directories are
	// shown as "[label]/rest" instead of their full path.
	Dirs map[string]string
}

// Run starts the interactive audit browser for the given directory.
func Run(dir string, opts Options) error {
	entries, err := audit.LoadHistory(dir)
	if err != nil {
		return err
	}
	if len(entries) == 0 {
		return fmt.Errorf("no audit files found in %s", dir)
	}

	_, err = tea.NewProgram(newModel(dir, entries, opts)).Run()
	return err
}

// trimmer shortens directories by a common prefix so it does not need to be repeated for every group.
type trimmer struct {
	prefix string
	as     aliases
}

// newTrimmer returns a trimmer for the common directory prefix of dirs. Trimming is only enabled if there are at
// least two distinct directories and the prefix is more than the filesystem root. Aliased directories are already
// short, so the prefix is only trimmed if it lies within an aliased directory or none of the dirs are aliased.
func newTrimmer(dirs []string, as aliases) trimmer {
	t := trimmer{as: as}
	if len(slices.Compact(slices.Sorted(slices.Values(dirs)))) < minDirsToTrim {
		return t
	}
	prefix := commonDir(dirs)
	if prefix == "" || prefix == "." || prefix == string(filepath.Separator) || as.isAlias(prefix) {
		return t
	}
	if !as.covers(prefix) && slices.ContainsFunc(dirs, as.covers) {
		return t
	}
	t.prefix = prefix
	return t
}

func (t trimmer) rel(dir string) string {
	if t.prefix == "" {
		return t.as.shorten(dir)
	}
	rest := strings.TrimPrefix(strings.TrimPrefix(dir, t.prefix), string(filepath.Separator))
	return "…" + string(filepath.Separator) + rest
}

// commonDir returns the longest common directory of dirs, compared by path components.
func commonDir(dirs []string) string {
	if len(dirs) == 0 {
		return ""
	}
	sep := string(filepath.Separator)
	common := strings.Split(filepath.Clean(dirs[0]), sep)
	for _, d := range dirs[1:] {
		parts := strings.Split(filepath.Clean(d), sep)
		n := 0
		for n < len(common) && n < len(parts) && common[n] == parts[n] {
			n++
		}
		common = common[:n]
	}
	if len(common) == 1 && common[0] == "" {
		return sep
	}
	return strings.Join(common, sep)
}

type alias struct {
	label string
	path  string
}

// aliases replace well-known directories, such as the loot dir, with a short label.
type aliases []alias

func newAliases(opts Options) aliases {
	var as aliases
	for label, dir := range opts.Dirs {
		if dir == "" {
			continue
		}
		dir = filepath.Clean(dir)
		label = "[" + label + "]"
		as = append(as, alias{label: label, path: dir})
		// the audit records the path as it was used by barnacle, which may be relative or absolute
		if abs, err := filepath.Abs(dir); err == nil && abs != dir {
			as = append(as, alias{label: label, path: abs})
		}
	}
	// prefer the most specific directory if directories are nested, e.g. a trash dir within the loot dir
	slices.SortFunc(as, func(a, b alias) int {
		if n := len(b.path) - len(a.path); n != 0 {
			return n
		}
		return strings.Compare(a.path, b.path)
	})
	return as
}

// covers returns true if dir is an aliased directory or lies within one.
func (as aliases) covers(dir string) bool {
	return as.shorten(dir) != dir
}

func (as aliases) isAlias(dir string) bool {
	dir = filepath.Clean(dir)
	return slices.ContainsFunc(as, func(a alias) bool { return a.path == dir })
}

func (as aliases) shorten(dir string) string {
	clean := filepath.Clean(dir)
	for _, a := range as {
		if clean == a.path {
			return a.label
		}
		if rest, ok := strings.CutPrefix(clean, a.path+string(filepath.Separator)); ok {
			return a.label + string(filepath.Separator) + rest
		}
	}
	return dir
}
