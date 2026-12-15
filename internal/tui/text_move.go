package tui

import kit "github.com/castrowithcee/qatlas-kit/tui"

// The texts about the export and the import of the server.
const (
	textKeyMove          kit.TextID = "relay.key.move"
	textMoveTitle        kit.TextID = "relay.move.title"
	textMoveWhat         kit.TextID = "relay.move.what"
	textMoveWhatHint     kit.TextID = "relay.move.what.hint"
	textMoveExport       kit.TextID = "relay.move.export"
	textMoveImport       kit.TextID = "relay.move.import"
	textMoveFile         kit.TextID = "relay.move.file"
	textMoveFileHint     kit.TextID = "relay.move.file.hint"
	textMovePassword     kit.TextID = "relay.move.password"
	textMovePasswordHint kit.TextID = "relay.move.password.hint"
	textMoveAgain        kit.TextID = "relay.move.again"
	textMoveAgainHint    kit.TextID = "relay.move.again.hint"
	textMoveNoFile       kit.TextID = "relay.move.nofile"
	textMoveNoPassword   kit.TextID = "relay.move.nopassword"
	textMoveShort        kit.TextID = "relay.move.short"
	textMoveDiffers      kit.TextID = "relay.move.differs"
	textMoveExported     kit.TextID = "relay.move.exported"
	textMoveGoesOn       kit.TextID = "relay.move.goeson"
	textMoveReplaces     kit.TextID = "relay.move.replaces"
)

func englishMove() map[kit.TextID]string {
	return map[kit.TextID]string{
		textKeyMove:          "move server",
		textMoveTitle:        "Move the server",
		textMoveWhat:         "Do",
		textMoveWhatHint:     "Export the server where it runs, import it where it shall run. The clients follow as soon as the domain leads there.",
		textMoveExport:       "export to a new file",
		textMoveImport:       "import from a file",
		textMoveFile:         "File",
		textMoveFileHint:     "Path on this machine, such as /root/relay.export.",
		textMovePassword:     "Password",
		textMovePasswordHint: "It encrypts the file. Whoever has both can pose as this server, so keep them apart.",
		textMoveAgain:        "Again",
		textMoveAgainHint:    "The same password, only for an export.",
		textMoveNoFile:       "Say which file.",
		textMoveNoPassword:   "The password is missing.",
		textMoveShort:        "Use at least %d characters.",
		textMoveDiffers:      "The two passwords differ.",
		textMoveExported:     "The server is in %s. Import it on the new machine and remove the server here. Then let the domain lead there, and delete the file.",
		textMoveGoesOn:       "Goes on with the server \"%s\" as exported on %s, with its key, members, groups and rights.",
		textMoveReplaces:     "Replaces the server that this machine has. Its members cannot connect any more. Its state stays aside in its folder.",
	}
}

func germanMove() map[kit.TextID]string {
	return map[kit.TextID]string{
		textKeyMove:          "Server umziehen",
		textMoveTitle:        "Server umziehen",
		textMoveWhat:         "Aktion",
		textMoveWhatHint:     "Exportiere den Server, wo er läuft, und importiere ihn, wo er laufen soll. Die Clients folgen, sobald die Domain dorthin führt.",
		textMoveExport:       "in eine neue Datei exportieren",
		textMoveImport:       "aus einer Datei importieren",
		textMoveFile:         "Datei",
		textMoveFileHint:     "Pfad auf diesem Rechner, etwa /root/relay.export.",
		textMovePassword:     "Passwort",
		textMovePasswordHint: "Es verschlüsselt die Datei. Wer beides hat, kann sich als dieser Server ausgeben. Bewahre es getrennt auf.",
		textMoveAgain:        "Noch einmal",
		textMoveAgainHint:    "Dasselbe Passwort, nur beim Export.",
		textMoveNoFile:       "Gib an, welche Datei.",
		textMoveNoPassword:   "Das Passwort fehlt.",
		textMoveShort:        "Nimm mindestens %d Zeichen.",
		textMoveDiffers:      "Die beiden Passwörter unterscheiden sich.",
		textMoveExported:     "Der Server steht in %s. Importiere ihn auf dem neuen Rechner und entferne den Server hier. Lass dann die Domain dorthin führen und lösche die Datei.",
		textMoveGoesOn:       "Führt den Server \"%s\" im Stand vom %s weiter, mit seinem Schlüssel, Mitgliedern, Gruppen und Rechten.",
		textMoveReplaces:     "Ersetzt den Server, den dieser Rechner hat. Dessen Mitglieder können sich nicht mehr verbinden. Sein Zustand bleibt in seinem Ordner beiseitegelegt.",
	}
}
