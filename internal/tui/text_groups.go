package tui

import kit "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the page of the groups, of the operator and of a right for a group.
const (
	textGroupsNone        kit.TextID = "relay.groups.none"
	textGroupName         kit.TextID = "relay.group.name"
	textGroupNameHint     kit.TextID = "relay.group.name.hint"
	textGroupSight        kit.TextID = "relay.group.sight"
	textGroupSightHint    kit.TextID = "relay.group.sight.hint"
	textGroupVisible      kit.TextID = "relay.group.visible"
	textGroupHidden       kit.TextID = "relay.group.hidden"
	textGroupPeople       kit.TextID = "relay.group.people"
	textGroupPeopleHint   kit.TextID = "relay.group.people.hint"
	textGroupNobody       kit.TextID = "relay.group.nobody"
	textGroupNew          kit.TextID = "relay.group.new"
	textGroupAdd          kit.TextID = "relay.group.add"
	textGroupChange       kit.TextID = "relay.group.change"
	textGroupEdit         kit.TextID = "relay.group.edit"
	textGroupSave         kit.TextID = "relay.group.save"
	textGroupBadName      kit.TextID = "relay.group.badname"
	textGroupTaken        kit.TextID = "relay.group.taken"
	textGroupRemove       kit.TextID = "relay.group.remove"
	textGroupRemoveTitle  kit.TextID = "relay.group.remove.title"
	textGroupRemoveAsk    kit.TextID = "relay.group.remove.ask"
	textGroupRemoveEffect kit.TextID = "relay.group.remove.effect"
	textOperatorMark      kit.TextID = "relay.operator.mark"
	textOperatorTitle     kit.TextID = "relay.operator.title"
	textOperatorSet       kit.TextID = "relay.operator.set"
	textOperatorAsk       kit.TextID = "relay.operator.ask"
	textOperatorEffect    kit.TextID = "relay.operator.effect"
	textOperatorEnd       kit.TextID = "relay.operator.end"
	textOperatorEndAsk    kit.TextID = "relay.operator.end.ask"
	textOperatorEndEffect kit.TextID = "relay.operator.end.effect"
	textRightTo           kit.TextID = "relay.right.to"
	textRightToHint       kit.TextID = "relay.right.to.hint"
	textRightToText       kit.TextID = "relay.right.to.text"
	textRightToGroup      kit.TextID = "relay.right.to.group"
	textRightTwice        kit.TextID = "relay.right.twice"
	textRightGroupScope   kit.TextID = "relay.right.group.scope"
	textRightGroupAsk     kit.TextID = "relay.right.group.ask"
	textRightGroupEffect  kit.TextID = "relay.right.group.effect"
	textRightGroupGiven   kit.TextID = "relay.right.group.given"
	textRightGroupPart    kit.TextID = "relay.right.group.part"
)

func englishGroups() map[kit.TextID]string {
	return map[kit.TextID]string{
		textGroupsNone:        "There is no group yet. Make one with {new}.",
		textGroupName:         "Group",
		textGroupNameHint:     "Such as customers, family or friends.",
		textGroupSight:        "Each other",
		textGroupSightHint:    "Visible: each person learns the names of the others and of the group. Their machines stay hidden.",
		textGroupVisible:      "visible",
		textGroupHidden:       "hidden",
		textGroupPeople:       "Persons",
		textGroupPeopleHint:   "Nobody gets a right with it, and nobody loses one.",
		textGroupNobody:       "nobody",
		textGroupNew:          "New group",
		textGroupAdd:          "new group",
		textGroupChange:       "Change the group",
		textGroupEdit:         "change",
		textGroupSave:         "save",
		textGroupBadName:      "This is no name for a group.",
		textGroupTaken:        "A group has this name already.",
		textGroupRemove:       "remove",
		textGroupRemoveTitle:  "Remove a group",
		textGroupRemoveAsk:    "Remove the group %s?",
		textGroupRemoveEffect: "The persons in it stay members and keep their rights.",
		textOperatorMark:      "%s (operator)",
		textOperatorTitle:     "Operator",
		textOperatorSet:       "operator",
		textOperatorAsk:       "Is %s the operator of this relay?",
		textOperatorEffect:    "Every member then sees this person and can give them a right. The person sees every member and every group.",
		textOperatorEnd:       "not any more",
		textOperatorEndAsk:    "Is %s not the operator any more?",
		textOperatorEndEffect: "The person then sees only whom every other member would see, and is seen like one. Rights stay.",
		textRightTo:           "To",
		textRightToHint:       "Somebody you see, a whole group, or anybody by their contact text.",
		textRightToText:       "the person below",
		textRightToGroup:      "everybody in %s (%d)",
		textRightTwice:        "Leave this empty, or choose \"the person below\".",
		textRightGroupScope:   "With a group the right is for all machines of each person.",
		textRightGroupAsk:     "Give each of these %d persons the right to reach %s?",
		textRightGroupEffect:  "They are in the group %s now. Each gets a right of their own. Whoever joins the group later has none.",
		textRightGroupGiven:   "%d persons may reach %s now.",
		textRightGroupPart:    "Only %d of %d persons got the right. The first that did not: %s",
	}
}

func germanGroups() map[kit.TextID]string {
	return map[kit.TextID]string{
		textGroupsNone:        "Noch gibt es keine Gruppe. Lege mit {new} eine an.",
		textGroupName:         "Gruppe",
		textGroupNameHint:     "Etwa Kunden, Familie oder Freunde.",
		textGroupSight:        "Einander",
		textGroupSightHint:    "Sichtbar: Jede Person erfährt die Namen der anderen und den der Gruppe. Ihre Rechner bleiben verborgen.",
		textGroupVisible:      "sichtbar",
		textGroupHidden:       "verborgen",
		textGroupPeople:       "Personen",
		textGroupPeopleHint:   "Niemand erhält oder verliert damit ein Recht.",
		textGroupNobody:       "niemand",
		textGroupNew:          "Neue Gruppe",
		textGroupAdd:          "Neue Gruppe",
		textGroupChange:       "Gruppe ändern",
		textGroupEdit:         "Ändern",
		textGroupSave:         "Speichern",
		textGroupBadName:      "Das ist kein Name für eine Gruppe.",
		textGroupTaken:        "Eine Gruppe hat diesen Namen schon.",
		textGroupRemove:       "Entfernen",
		textGroupRemoveTitle:  "Gruppe entfernen",
		textGroupRemoveAsk:    "Die Gruppe %s entfernen?",
		textGroupRemoveEffect: "Ihre Personen bleiben Mitglieder und behalten ihre Rechte.",
		textOperatorMark:      "%s (Betreiber)",
		textOperatorTitle:     "Betreiber",
		textOperatorSet:       "Betreiber",
		textOperatorAsk:       "Ist %s der Betreiber dieses Relays?",
		textOperatorEffect:    "Dann sieht jedes Mitglied diese Person und kann ihr ein Recht geben. Sie sieht jedes Mitglied und jede Gruppe.",
		textOperatorEnd:       "Nicht mehr",
		textOperatorEndAsk:    "Ist %s nicht mehr der Betreiber?",
		textOperatorEndEffect: "Dann sieht die Person nur noch, wen jedes andere Mitglied sähe, und wird ebenso gesehen. Rechte bleiben.",
		textRightTo:           "An",
		textRightToHint:       "Jemand, den du siehst, eine ganze Gruppe oder jeder andere mit seinem Kontakttext.",
		textRightToText:       "die Person darunter",
		textRightToGroup:      "alle in %s (%d)",
		textRightTwice:        "Lass das leer oder wähle \"die Person darunter\".",
		textRightGroupScope:   "Bei einer Gruppe gilt das Recht für alle Rechner jeder Person.",
		textRightGroupAsk:     "Jeder dieser %d Personen das Recht auf %s geben?",
		textRightGroupEffect:  "Sie sind jetzt in der Gruppe %s. Jede erhält ein eigenes Recht. Wer später in die Gruppe kommt, hat keines.",
		textRightGroupGiven:   "%d Personen dürfen jetzt %s erreichen.",
		textRightGroupPart:    "Nur %d von %d Personen haben das Recht erhalten. Die erste ohne: %s",
	}
}
