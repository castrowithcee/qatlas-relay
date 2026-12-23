package tui

import (
	"errors"
	"slices"
	"time"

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
	icons    *kit.Icons
	keys     *kit.Keymap
	text     kit.Translator

	styles  kit.Styles
	profile kit.ColorProfile
	charset kit.CharsetMode
	// fg and bg are what the terminal reported; the terminal theme needs both.
	fg, bg kit.Color
	term   *kit.TerminalColors

	width, height int
	help          *kit.Help
	over          overlays
	updates       updates
	shares        sharesPage
	setup         serverSetup
	members       membersPage
	join          joining
	rights        rightsPage
	requests      requestsPage
	ports         portsPage
	live          livePage
	own           userClient
	mode          modeSwitch
	leave         leaving
	settings      settingsPage
	// toast is what just happened; ticking says that a redraw of it is on its way.
	toast   kit.Toast
	ticking bool
	// clock is the time toasts are measured against; it is not now, which tests keep still.
	clock func() time.Time
	mouse *kit.MouseMap
	// clicks lasts over the drawn frames, so that a double click is told from two single ones.
	clicks kit.Clicks
	// now is the clock of the times that the pages show.
	now  func() time.Time
	view string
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
	icons, err := kit.NewIcons(kit.IconsSpec{Own: areaIcons(), Environ: []string{}})
	if err != nil {
		return nil, err
	}
	// The schema knows the pages of every role, so a setting stays valid when a role comes or goes.
	schema := uiprefs.Schema{Themes: themes.Names(), Areas: pageIDs(pages), DefaultArea: string(startPage), ReleaseCheck: true}
	prefs, warnings := uiprefs.LoadWarnings(uiprefs.Path(dir), schema)
	m := &model{dir: dir, prefs: prefs, schema: schema, themes: themes, icons: icons, keys: keys, profile: profile, charset: charset,
		shown: pagesOf(rolesOf(infos)), infos: infos, now: time.Now, clock: time.Now}
	m.mouse = kit.NewMouseMap(nil, false, &m.clicks)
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
		m.tell(kit.MessageWarning, warnings[0].Format(m.text))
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
	m.text = text
	return errors.Join(m.rebuildUpdates(), m.rebuildShares(), m.rebuildMembers(), m.rebuildRights(), m.rebuildRequests(), m.rebuildPorts(), m.rebuildLive(), m.rebuildSettings())
}

// restyle resolves the theme in force; a theme the set does not know falls back to the terminal theme.
func (m *model) restyle() {
	var known bool
	m.styles, known = m.themes.Resolve(m.prefs.Theme, m.profile, m.charset, m.term)
	if !known {
		m.prefs.Theme = kit.ThemeTerminal
		m.styles, _ = m.themes.Resolve(m.prefs.Theme, m.profile, m.charset, m.term)
	}
	_ = m.icons.Choose(m.prefs.IconChoice()) // only an unknown form is refused
	m.styles = m.styles.WithIcons(m.icons)
}

func (m *model) Init() tea.Cmd {
	return tea.Batch(m.askColors(), m.nextStatus(), m.checkRelease(), m.loadPage(), m.tickToast())
}

// askColors asks the terminal for its colors where the theme in force needs them.
func (m *model) askColors() tea.Cmd {
	if m.term != nil || !m.themes.AsksTerminalColors(m.prefs.Theme, m.profile) {
		return nil
	}
	return tea.Batch(tea.RequestForegroundColor, tea.RequestBackgroundColor)
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := m.handle(msg)
	cmd = tea.Batch(cmd, m.loadPage(), m.tickToast())
	m.refresh()
	return m, cmd
}

// loadPage asks for what the open page shows and does not know yet.
func (m *model) loadPage() tea.Cmd {
	return tea.Batch(m.loadUpdates(), m.loadShares(), m.loadMembers(), m.loadRights(), m.loadRequests(), m.loadPorts(), m.loadLive())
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
		return tea.Batch(m.nextStatus(), m.checkRelease())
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
		// Every event goes to the map, motion and release included, so that a scroll bar can be dragged.
		if res := m.mouse.Handle(msg); !m.toast.Click(res) && res.Handled {
			return m.pointer(res)
		}
	case toastTickMsg:
		m.ticking = false
	default:
		return m.handleAnswer(msg)
	}
	return nil
}

// handleAnswer takes the answers to what the pages asked for.
func (m *model) handleAnswer(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case releasesMsg, targetMsg, checkedMsg, foundMsg, installedMsg:
		return m.handleUpdates(msg)
	case sharesMsg, shareChangedMsg:
		m.handleShares(msg)
	case membersMsg, invitedMsg, withdrawnMsg, groupSavedMsg, limitSavedMsg:
		m.handleMembers(msg)
	case rightsMsg, usersMsg, givenMsg, groupGivenMsg, rightChangedMsg:
		m.handleRights(msg)
	case requestsMsg, askedMsg, answeredMsg, endedMsg:
		m.handleRequests(msg)
	case portsMsg, portOpenedMsg, portClosedMsg:
		m.handlePorts(msg)
	case liveMsg, historyMsg, historyChangedMsg, historyDeletedMsg:
		m.handleLive(msg)
	case serviceCheckedMsg:
		m.handleChecked(msg)
	case planMsg, setupMsg:
		return m.handleSetup(msg)
	case exportedMsg, openedMsg:
		return m.handleMove(msg)
	case joinedMsg, waitingMsg, decidedMsg:
		return m.handleJoin(msg)
	case userClientMsg:
		return m.handleUserClient(msg)
	case switchedMsg:
		return m.handleSwitch(msg)
	case leftMsg:
		return m.handleLeft(msg)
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
	if m.help != nil {
		return m.help, m.help.Input(), m.helpDone
	}
	return m.belowHelp()
}

func (m *model) belowHelp() (kit.Modal, kit.InputFocus, func(kit.ActionID, bool) tea.Cmd) {
	if m.over != (overlays{}) {
		return m.over.modal(m)
	}
	return m.window()
}

// window returns the question or the form that is open over the page.
func (m *model) window() (part kit.Modal, input kit.InputFocus, answer func(kit.ActionID, bool) tea.Cmd) {
	switch {
	case m.updates.ask != nil:
		return m.updates.ask, m.updates.ask.Input(), m.answerUpdate
	case m.shares.ask != nil:
		return m.shares.ask, m.shares.ask.Input(), m.answerShare
	case m.shares.form != nil:
		return m.shares.form, m.shares.form.Input(), m.answerForm
	case m.join.form != nil:
		return m.join.form, m.join.form.Input(), m.answerJoin
	case m.join.ask != nil:
		return m.join.ask, m.join.ask.Input(), m.answerMachine
	case m.own.note != nil:
		return m.own.note, m.own.note.Input(), m.answerLingerNote
	case m.own.ask != nil:
		return m.own.ask, m.own.ask.Input(), m.answerUserClient
	case m.leave.ask != nil:
		return m.leave.ask, m.leave.ask.Input(), m.answerLeave
	case m.mode.ask != nil:
		return m.mode.ask, m.mode.ask.Input(), m.answerSwitch
	}
	return m.firstOpen(m.setup.modal, m.members.modal, m.rights.modal, m.requests.modal, m.ports.modal, m.live.history.modal)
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
		return m.membersList(), func(kit.ItemID) tea.Cmd { m.membersAction(actEnter); return nil }
	case m.rightsActive():
		return m.rights.list, func(kit.ItemID) tea.Cmd { m.rightsAction(actEnter); return nil }
	case m.requestsActive():
		return m.requests.list, func(kit.ItemID) tea.Cmd { m.requestsAction(actEnter); return nil }
	case m.portsActive():
		return m.ports.list, func(kit.ItemID) tea.Cmd { return nil }
	case m.liveActive():
		return m.liveList(), func(kit.ItemID) tea.Cmd { return nil }
	}
	return nil, nil
}

func (m *model) key(msg tea.KeyPressMsg) tea.Cmd {
	if part, input, answer := m.modal(); part != nil {
		if msg.String() == "ctrl+c" {
			return m.quitNow()
		}
		if action, ok := m.answerKeys().Match(msg, input); ok && m.everywhere(action) {
			return nil
		}
		return answer(part.Update(msg))
	}
	if m.settingsFocused() {
		m.toast = kit.Toast{}
		if cmd, done := m.settingsDone(m.settings.form.Update(msg)); done {
			return cmd
		}
	}
	action, ok := m.pageKeys().Match(msg, m.input())
	// Left and right change the page, since no list has groups.
	if list, open := m.rows(); list != nil && action != actLeft && action != actRight {
		if id, handled := list.Update(msg); handled && id != "" {
			return open(id)
		} else if handled {
			return nil
		}
	}
	if ok {
		return m.run(action)
	}
	return nil
}

func (m *model) pointer(res kit.MouseResult) tea.Cmd {
	part, _, answer := m.modal()
	list, open := m.rows()
	switch {
	case part != nil && res.WheelSteps != 0:
		part.Wheel(res.WheelSteps)
	case part != nil && res.Item == "" && m.everywhere(res.Action):
	case part != nil:
		return answer(part.Click(res))
	case res.Zone == kit.ZoneForm:
		return m.settingsPointer(res)
	case list != nil && res.WheelSteps != 0:
		list.Wheel(res.WheelSteps)
	case list != nil && res.Item != "":
		if m.liveActive() {
			list = m.focusLive(kit.ItemID(res.Item))
		}
		if id, _ := list.Click(res); id != "" {
			return open(id)
		}
	case res.Action != "":
		return m.run(res.Action)
	default:
		m.openPlace(res.Area, res.Tab)
	}
	return nil
}

// run does one action, for its key and for a click.
func (m *model) run(action kit.ActionID) tea.Cmd {
	m.toast = kit.Toast{}
	if m.settingsFocused() {
		if cmd, done := m.settingsDone(m.settings.form.Act(action)); done {
			return cmd
		}
		if action == actUp { // above the first field
			m.focusSettings(false)
		}
	}
	switch action {
	case actQuit, actForceQuit:
		return m.quitNow()
	case actReload, actEnter, actNew, actDelete, actEdit, actHistory, actHistorySwitch, actHistoryKeep, actFilter, actTest:
		return m.listAction(action)
	case actLeft:
		m.step(-1)
	case actRight:
		m.step(1)
	case actHelp, actHelpF9:
		m.openHelp()
	case actActions, actActionsF4:
		m.openActions()
	case actCommand:
		m.openCommands()
	case actMenu:
		m.openMenu()
	case actSave:
		return m.saveSettings()
	case actUpdate:
		return m.findUpdate()
	case actStart:
		return m.startUserClient()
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
	case actStop, actBoot:
		m.askUserClient(action)
	case actSwitch:
		m.askSwitch()
	case actLeave:
		m.askLeave()
	case actCopy:
		m.showContact("")
	case actMove:
		m.openMoveForm()
	case actOperator, actLimit, actLimitAll:
		m.personAction(action)
	case actBack:
		m.back()
	case actShowClient, actShowServer, actShowRestart, actShowRequests:
		m.open(m.statePage(action))
	case actDown, actNext:
		if m.liveActive() {
			m.switchLive()
			return
		}
		m.focusSettings(m.page == pageSettings)
	}
}

// back leads out of the rights between members and the history, and on the settings discards what the save bar offers to.
func (m *model) back() {
	m.members.showRights = false
	m.live.history.close()
	if m.page == pageSettings && m.settings.form.Changed() {
		m.discardSettings()
	}
}

// listAction runs an action for the list of the open page.
func (m *model) listAction(action kit.ActionID) tea.Cmd {
	switch {
	case action == actTest:
		return m.checkMarked()
	case m.page == pageSettings:
		m.focusSettings(m.settings.focused || action == actEnter)
	case m.page == pageShares:
		m.sharesAction(action)
	case showsMembers(m.page):
		m.membersAction(action)
	case m.page == pageRights:
		m.rightsAction(action)
	case m.page == pageRequests:
		m.requestsAction(action)
	case m.page == pagePorts:
		m.portsAction(action)
	case m.page == pageConnections:
		return m.connectionsAction(action)
	default:
		return m.updatesAction(action)
	}
	return nil
}

func (m *model) fail(err error) {
	m.tell(kit.MessageError, err.Error())
}
