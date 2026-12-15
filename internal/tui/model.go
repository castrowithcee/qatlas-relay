package tui

import (
	"errors"
	"slices"
	"strconv"

	tea "charm.land/bubbletea/v2"

	kit "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"

	"github.com/castrowithcee/qatlas-relay/internal/core/service"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
	"github.com/castrowithcee/qatlas-relay/internal/core/update"
)

// minWidth and minHeight are the smallest terminal the frame is drawn in.
const (
	minWidth  = 40
	minHeight = 12
)

// model is the state of the interface. Every change of state ends in refresh, which draws the frame once and
// keeps its click targets, so a click always meets the screen the person sees.
type model struct {
	dir    string
	prefs  uiprefs.Prefs
	schema uiprefs.Schema

	shown []page // the pages of the roles set up
	page  kit.TabID
	infos []service.RoleInfo
	autos map[state.Mode]update.Auto
	// readAuto reads the state of the automatic updates; nil knows none.
	readAuto func(state.Mode) (update.Auto, error)
	load     statusLoader // nil keeps infos as they are
	themes   *kit.ThemeSet
	keys     *kit.Keymap
	text     kit.Translator
	frame    *kit.Frame

	styles  kit.Styles
	profile kit.ColorProfile
	charset kit.CharsetMode
	// fg and bg are what the terminal reported; the terminal theme needs both.
	fg, bg kit.Color
	term   *kit.TerminalColors

	width, height int
	help          *kit.Help
	updates       updates
	shares        sharesPage
	setup         serverSetup
	members       membersPage
	join          joining
	rights        rightsPage
	own           userClient
	mode          modeSwitch
	message       *kit.Message
	mouse         *kit.MouseMap
	view          string
}

// newModel builds the interface with the pages of the roles in infos and the settings kept in dir.
func newModel(dir string, infos []service.RoleInfo, profile kit.ColorProfile, charset kit.CharsetMode) (*model, error) {
	themes, err := kit.NewThemeSet(nil)
	if err != nil {
		return nil, err
	}
	keys, err := kit.NewKeymap(keyTable(), charset)
	if err != nil {
		return nil, err
	}
	// The schema knows the pages of every role, so a setting stays valid when a role comes or goes.
	schema := uiprefs.Schema{Themes: themes.Names(), Areas: pageIDs(pages), DefaultArea: string(startPage)}
	prefs, warnings := uiprefs.LoadWarnings(uiprefs.Path(dir), schema)
	m := &model{dir: dir, prefs: prefs, schema: schema, themes: themes, keys: keys, profile: profile, charset: charset,
		shown: pagesOf(rolesOf(infos)), infos: infos, mouse: kit.NewMouseMap(nil, false)}
	if err := kit.CheckAreas(areasOf(m.shown)); err != nil {
		return nil, err
	}
	m.page = m.shown[0].id
	if slices.Contains(pageIDs(m.shown), prefs.Start) {
		m.page = kit.TabID(prefs.Start)
	}
	if err := m.rebuildText(); err != nil {
		return nil, err
	}
	if len(warnings) > 0 {
		m.message = &kit.Message{Kind: kit.MessageWarning, Text: warnings[0].Format(m.text)}
	}
	m.restyle()
	return m, nil
}

// rebuildText builds the translator and the frame again for the language in force.
func (m *model) rebuildText() error {
	text, err := kit.NewTranslator(uiprefs.Language(m.prefs.Language), catalog(), m.keys)
	if err != nil {
		return err
	}
	m.text, m.frame = text, kit.NewFrame(m.keys, text)
	return errors.Join(m.rebuildUpdates(), m.rebuildShares(), m.rebuildMembers(), m.rebuildRights())
}

// restyle resolves the theme in force; a theme the set does not know falls back to the terminal theme.
func (m *model) restyle() {
	var known bool
	m.styles, known = m.themes.Resolve(m.prefs.Theme, m.profile, m.charset, m.term)
	if !known {
		m.prefs.Theme = kit.ThemeTerminal
		m.styles, _ = m.themes.Resolve(m.prefs.Theme, m.profile, m.charset, m.term)
	}
}

func (m *model) Init() tea.Cmd {
	load := m.loadPage()
	if m.themes.AsksTerminalColors(m.prefs.Theme, m.profile) {
		return tea.Batch(tea.RequestForegroundColor, tea.RequestBackgroundColor, m.nextStatus(), load)
	}
	return tea.Batch(m.nextStatus(), load)
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := m.handle(msg)
	cmd = tea.Batch(cmd, m.loadPage())
	m.refresh()
	return m, cmd
}

// loadPage asks for what the open page shows and does not know yet.
func (m *model) loadPage() tea.Cmd {
	return tea.Batch(m.loadUpdates(), m.loadShares(), m.loadMembers(), m.loadRights())
}

func (m *model) handle(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case kit.InputBatch:
		var cmds []tea.Cmd
		for _, one := range msg {
			cmds = append(cmds, m.handle(one))
		}
		return tea.Batch(cmds...)
	case statusMsg:
		m.takeStatus(msg)
		return m.nextStatus()
	case freshMsg:
		m.takeStatus(statusMsg(msg))
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tea.ForegroundColorMsg:
		m.fg = kit.ColorOf(msg.Color)
		m.takeTerminalColors()
	case tea.BackgroundColorMsg:
		m.bg = kit.ColorOf(msg.Color)
		m.takeTerminalColors()
	case tea.KeyPressMsg:
		return m.key(msg)
	case tea.PasteMsg:
		m.paste(msg.Content)
	case tea.MouseMsg:
		if res := m.mouse.Handle(msg); res.Handled {
			return m.pointer(res)
		}
	default:
		return m.handleAnswer(msg)
	}
	return nil
}

// handleAnswer takes the answers to what the pages asked for.
func (m *model) handleAnswer(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case releasesMsg, targetMsg, installedMsg:
		return m.handleUpdates(msg)
	case sharesMsg, shareChangedMsg:
		m.handleShares(msg)
	case membersMsg, invitedMsg, withdrawnMsg:
		m.handleMembers(msg)
	case rightsMsg, givenMsg, rightChangedMsg:
		m.handleRights(msg)
	case planMsg, setupMsg:
		return m.handleSetup(msg)
	case joinedMsg, decidedMsg:
		return m.handleJoin(msg)
	case userClientMsg:
		return m.handleUserClient(msg)
	case switchedMsg:
		return m.handleSwitch(msg)
	}
	return nil
}

func (m *model) takeTerminalColors() {
	if m.fg != "" && m.bg != "" {
		m.term = &kit.TerminalColors{Foreground: m.fg, Background: m.bg}
		m.restyle()
	}
}

// modal returns the part that is open over the screen and takes all input, with the function its answers go to.
func (m *model) modal() (part kit.Modal, input kit.InputFocus, answer func(kit.ActionID, bool) tea.Cmd) {
	switch {
	case m.help != nil:
		return m.help, m.help.Input(), m.helpDone
	case m.setup.dialog() != nil:
		return m.setup.dialog(), m.setup.dialog().Input(), m.answerSetup
	case m.updates.ask != nil:
		return m.updates.ask, m.updates.ask.Input(), m.answerUpdate
	case m.shares.form != nil:
		return m.shares.form, m.shares.form.Input(), m.answerForm
	case m.shares.ask != nil:
		return m.shares.ask, m.shares.ask.Input(), m.answerRemoval
	case m.members.form != nil:
		return m.members.form, m.members.form.Input(), m.answerInvite
	case m.members.made != nil:
		return m.members.made, m.members.made.Input(), m.answerCommands
	case m.members.ask != nil:
		return m.members.ask, m.members.ask.Input(), m.answerQuestion
	case m.join.form != nil:
		return m.join.form, m.join.form.Input(), m.answerJoin
	case m.join.ask != nil:
		return m.join.ask, m.join.ask.Input(), m.answerMachine
	case m.own.ask != nil:
		return m.own.ask, m.own.ask.Input(), m.answerUserClient
	case m.mode.ask != nil:
		return m.mode.ask, m.mode.ask.Input(), m.answerSwitch
	}
	return m.rights.modal(m)
}

func (m *model) paste(text string) {
	part, _, _ := m.modal()
	if p, ok := part.(interface{ Paste(string) bool }); ok {
		p.Paste(text)
	}
}

// rows returns the list of the open page, with the function that opens an entry, or nil while the page has none.
func (m *model) rows() (list *kit.List, open func(kit.ItemID) tea.Cmd) {
	switch {
	case m.listActive():
		return m.updates.list, m.chooseRelease
	case m.sharesActive():
		return m.shares.list, func(id kit.ItemID) tea.Cmd {
			if s, ok := m.shareAt(id); ok {
				m.openShareForm(s)
			}
			return nil
		}
	case m.membersActive():
		return m.membersList(), func(kit.ItemID) tea.Cmd { m.members.showRights = true; return nil }
	case m.rightsActive():
		return m.rights.list, func(kit.ItemID) tea.Cmd { m.rightsAction(actEnter); return nil }
	}
	return nil, nil
}

func (m *model) key(msg tea.KeyPressMsg) tea.Cmd {
	if part, _, answer := m.modal(); part != nil {
		if msg.String() == "ctrl+c" {
			return m.quitNow()
		}
		return answer(part.Update(msg))
	}
	action, ok := m.keys.Match(msg, kit.InputNavigation)
	// Left and right change the page, since no list has groups.
	if list, open := m.rows(); list != nil && action != actLeft && action != actRight {
		if id, handled := list.Update(msg); handled {
			return open(id)
		}
	}
	if ok {
		return m.run(action, kit.KeyName(msg))
	}
	return nil
}

func (m *model) pointer(res kit.MouseResult) tea.Cmd {
	part, _, answer := m.modal()
	list, open := m.rows()
	switch {
	case part != nil && res.WheelSteps != 0:
		part.Wheel(res.WheelSteps)
	case part != nil:
		return answer(part.Click(res))
	case list != nil && res.WheelSteps != 0:
		list.Wheel(res.WheelSteps)
	case list != nil && res.Item != "":
		id, _ := list.Click(res)
		return open(id)
	case res.Action != "":
		return m.run(res.Action, "")
	case res.Tab != "":
		m.open(res.Tab)
	case res.Area != "":
		// A role opens on its first page.
		for _, a := range areasOf(m.shown) {
			if a.ID == res.Area {
				m.open(a.Tabs[0].ID)
			}
		}
	}
	return nil
}

// run does one action; key is the key that triggered it, empty for a click.
func (m *model) run(action kit.ActionID, key string) tea.Cmd {
	m.message = nil
	switch action {
	case actQuit, actForceQuit:
		return m.quitNow()
	case actReload, actEnter, actNew, actDelete:
		return m.listAction(action)
	case actPage:
		m.openNumber(key)
	case actLeft:
		m.step(-1)
	case actRight:
		m.step(1)
	case actTheme:
		m.prefs.Theme = m.themes.Step(m.prefs.Theme, 1)
		m.restyle()
		m.save()
	case actLanguage:
		m.switchLanguage()
	case actHelp, actHelpF9:
		m.openHelp()
	case actClient:
		return m.switchUserClient()
	default:
		m.begin(action)
	}
	return nil
}

// begin opens a question of a page.
func (m *model) begin(action kit.ActionID) {
	switch action {
	case actServer:
		m.startSetup()
	case actAuto:
		m.switchAuto()
	case actJoin:
		m.openJoinForm()
	case actCheck:
		m.askMachine()
	case actSwitch:
		m.askSwitch()
	case actCopy:
		m.showContact("")
	case actBack:
		m.members.showRights = false
	}
}

// listAction runs an action for the list of the open page.
func (m *model) listAction(action kit.ActionID) tea.Cmd {
	switch {
	case m.page == pageShares:
		m.sharesAction(action)
	case showsMembers(m.page):
		m.membersAction(action)
	case m.page == pageRights:
		m.rightsAction(action)
	default:
		return m.updatesAction(action)
	}
	return nil
}

// openNumber opens the page with the number on a key, where 0 is the tenth.
func (m *model) openNumber(key string) {
	if n, err := strconv.Atoi(key); err == nil && (n+9)%10 < len(m.shown) {
		m.open(m.shown[(n+9)%10].id)
	}
}

func (m *model) open(id kit.TabID) {
	if id != m.page {
		m.shares.read, m.members.read, m.rights.read = false, false, false
		m.members.showRights = false
	}
	m.page = id
}

// step opens the page that many places on, across the roles and with wrap-around.
func (m *model) step(by int) {
	n := len(m.shown)
	m.open(m.shown[(m.index()+by+n)%n].id)
}

// index is the place of the open page among the pages shown.
func (m *model) index() int {
	return max(0, slices.IndexFunc(m.shown, func(p page) bool { return p.id == m.page }))
}

func (m *model) switchLanguage() {
	if uiprefs.Language(m.prefs.Language) == uiprefs.Language(uiprefs.LanguageGerman) {
		m.prefs.Language = uiprefs.LanguageEnglish
	} else {
		m.prefs.Language = uiprefs.LanguageGerman
	}
	if err := m.rebuildText(); err != nil {
		m.fail(err)
		return
	}
	m.save()
}

// save keeps the settings of the device; a failure shows as a message and leaves the change in force.
func (m *model) save() {
	if err := uiprefs.Save(uiprefs.Path(m.dir), m.prefs, m.schema); err != nil {
		m.fail(err)
	}
}

func (m *model) fail(err error) {
	m.message = &kit.Message{Kind: kit.MessageError, Text: err.Error()}
}

func (m *model) frameSpec() kit.FrameSpec {
	// A mark is a click target of the switch it names.
	mark := func(id kit.TextID, value string, action kit.ActionID) kit.StatusMark {
		return kit.StatusMark{Text: m.text.Lookup(id, value), Short: []string{value}, Action: action}
	}
	area, _ := areaOf(m.shown[m.index()])
	footer := append(slices.Concat(m.joinHints(), m.userClientHints(), m.switchHints(), m.setupHints(), m.updatesHints(), m.sharesHints(), m.membersHints(), m.rightsHints()),
		kit.Hint{Action: actTheme, Label: textKeyTheme, Priority: 2},
		kit.Hint{Action: actLanguage, Label: textKeyLanguage, Priority: 1},
		kit.Hint{Action: actHelp, Label: kit.TextKeyHelp, Kind: kit.HintAlways},
		kit.Hint{Action: actQuit, Label: kit.TextKeyQuit, Kind: kit.HintAlways})
	focus := kit.ZoneTabs
	if len(m.shown) > 1 {
		focus = kit.ZoneSubtabs
		footer = append(footer, kit.Hint{Action: actLeft, Label: textHintStep, Kind: kit.HintNavigation},
			kit.Hint{Action: actRight, Label: textHintStep, Kind: kit.HintNavigation})
	}
	if list, _ := m.rows(); list != nil {
		focus = kit.ZoneRows
	}
	message := m.message
	if message == nil {
		message = m.neededMessage()
	}
	return kit.FrameSpec{
		Width: m.width, Height: m.height, FooterRows: m.prefs.FooterRows,
		Product: m.text.Lookup(textProduct), ProductShort: "qrelay",
		Status: []kit.StatusMark{
			mark(textStatusTheme, m.prefs.Theme, actTheme),
			mark(textStatusLanguage, m.text.Lookup(textLanguageName), actLanguage),
		},
		Areas: areasOf(m.shown), ActiveArea: area, ActiveTab: m.page,
		Focus: focus, Input: kit.InputNavigation, Message: message, Footer: footer,
	}
}

// refresh draws the screen once and keeps its click targets.
func (m *model) refresh() {
	if m.width < minWidth || m.height < minHeight {
		m.view = m.text.Lookup(textTooSmall)
		m.mouse = kit.NewMouseMap(nil, false)
		return
	}
	spec := m.frameSpec()
	room := m.frame.Workspace(spec)
	var inside []kit.Target
	switch {
	case showsUpdates(m.page):
		spec.Workspace, inside = m.listPage(m.updatesText(), room)
	case m.page == pageShares:
		spec.Workspace, inside = m.listPage(m.sharesText(), room)
	case showsMembers(m.page):
		spec.Workspace, inside = m.listPage(m.membersText(), room)
	case m.page == pageRights:
		spec.Workspace, inside = m.listPage(m.rightsText(), room)
	default:
		p := m.shown[m.index()]
		spec.Workspace = m.wrapped(m.statusText(p)+m.serviceText(p)+m.availableText(p)+m.setupText()+m.joinText(), room.Width)
	}
	view, targets := m.frame.Render(m.styles, spec)
	targets = append(targets, inside...)
	if part, input, _ := m.modal(); part != nil {
		view, targets = m.drawOver(part, input, spec, view)
	}
	m.view = m.styles.Paint(view, m.width, m.height)
	m.mouse = kit.NewMouseMap(targets, m.prefs.MouseEnabled)
}

func (m *model) View() tea.View {
	v := tea.NewView(m.view)
	v.AltScreen = true
	if m.prefs.MouseEnabled {
		v.MouseMode = tea.MouseModeCellMotion
	}
	return v
}
