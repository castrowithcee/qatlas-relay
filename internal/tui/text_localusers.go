package tui

import kit "github.com/castrowithcee/qatlas-kit/tui"

// The texts about the local users of a right.
const (
	textUsers           kit.TextID = "relay.right.users"
	textUsersTitle      kit.TextID = "relay.right.users.title"
	textUsersHint       kit.TextID = "relay.right.users.hint"
	textUsersSave       kit.TextID = "relay.right.users.save"
	textUsersSet        kit.TextID = "relay.right.users.set"
	textUsersJoin       kit.TextID = "relay.right.users.join"
	textUsersJoinEffect kit.TextID = "relay.right.users.join.effect"
)

func englishLocalUsers() map[kit.TextID]string {
	return map[kit.TextID]string{
		textUsers:           "local users",
		textUsersTitle:      "Local users of this right",
		textUsersHint:       "The users of this machine who may connect with it, with commas in between. Whoever manages the client may anyway.",
		textUsersSave:       "save",
		textUsersSet:        "Local users who may connect with %[2]s now: %[1]d",
		textUsersJoin:       "The right is assigned. These users are not in the group for it yet.",
		textUsersJoinEffect: "An administrator runs this once for each, then the user signs in again. The group alone opens nothing.",
	}
}

func germanLocalUsers() map[kit.TextID]string {
	return map[kit.TextID]string{
		textUsers:           "Lokale Benutzer",
		textUsersTitle:      "Lokale Benutzer dieses Rechts",
		textUsersHint:       "Die Benutzer dieses Rechners, die sich damit verbinden dürfen, durch Kommas getrennt. Wer den Client verwaltet, darf es ohnehin.",
		textUsersSave:       "Speichern",
		textUsersSet:        "Lokale Benutzer, die sich jetzt mit %[2]s verbinden dürfen: %[1]d",
		textUsersJoin:       "Das Recht ist zugeordnet. Diese Benutzer sind noch nicht in der Gruppe dafür.",
		textUsersJoinEffect: "Das führt ein Administrator je Benutzer einmal aus, danach meldet sich der Benutzer neu an. Die Gruppe allein öffnet nichts.",
	}
}
