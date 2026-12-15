package tui

import (
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/uiprefs"

	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/service"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

const testAddress = "https://relay.example"

// withConnection is the status page of a client with the connection s.
func withConnection(t *testing.T, language string, s client.Status) *model {
	t.Helper()
	m := newTestModel(t, state.RoleClient)
	m.prefs.Language = language
	if err := m.rebuildText(); err != nil {
		t.Fatal(err)
	}
	info := m.infos[0]
	info.Connection = &s
	m.Update(statusMsg{infos: []service.RoleInfo{info}})
	return m
}

func TestGoldenConnection(t *testing.T) {
	retry := time.Date(2030, 1, 2, 3, 4, 5, 0, time.Local)
	for name, s := range map[string]client.Status{
		"connected": {Phase: client.Connected, Address: testAddress, Relay: "Home"},
		"client-old": {Phase: client.Waiting, Address: testAddress, Retry: &retry,
			Problem: &client.Problem{Reason: client.ClientTooOld, Release: "9.0.0"}},
	} {
		checkGolden(t, "connection-"+name+".en", withConnection(t, uiprefs.LanguageEnglish, s))
		checkGolden(t, "connection-"+name+".de", withConnection(t, uiprefs.LanguageGerman, s))
	}
}

func TestEveryProblemHasItsOwnText(t *testing.T) {
	seen := map[string]client.Reason{}
	for _, reason := range []client.Reason{client.Unreachable, client.WrongServer, client.NotAdmitted, client.TooMany,
		client.ClientTooOld, client.ServerTooOld, client.Replaced, client.Gone, client.Stopping, client.Other} {
		p := client.Problem{Reason: reason}
		m := withConnection(t, uiprefs.LanguageEnglish, client.Status{Phase: client.Waiting, Address: testAddress, Problem: &p})
		for _, text := range []string{m.problemText(p), p.String()} {
			if seen[text] != "" && seen[text] != reason {
				t.Errorf("%s: %q is also the text of %s", reason, text, seen[text])
			}
			seen[text] = reason
		}
	}
}
