package service

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf16"

	"golang.org/x/sys/windows"

	"github.com/castrowithcee/qatlas-kit/selfupdate"
)

// onlyAdminsChange trusts the folder of the program, the only one an update writes to: the setup of the service closes
// it to everyone else.
func onlyAdminsChange(string) error { return nil }

// updaterTask is the job as a task of the Task Scheduler. S-1-5-18 is the system itself.
const updaterTask = `<?xml version="1.0" encoding="UTF-16"?>
<Task version="1.2" xmlns="http://schemas.microsoft.com/windows/2004/02/mit/task">
  <RegistrationInfo><Description>Keeps Qatlas Relay up to date</Description></RegistrationInfo>
  <Triggers>
    <TimeTrigger>
      <Repetition><Interval>PT15M</Interval><StopAtDurationEnd>false</StopAtDurationEnd></Repetition>
      <StartBoundary>%s</StartBoundary>
      <Enabled>true</Enabled>
    </TimeTrigger>
  </Triggers>
  <Principals><Principal id="Author"><UserId>S-1-5-18</UserId><RunLevel>HighestAvailable</RunLevel></Principal></Principals>
  <Settings>
    <MultipleInstancesPolicy>IgnoreNew</MultipleInstancesPolicy>
    <DisallowStartIfOnBatteries>false</DisallowStartIfOnBatteries>
    <StopIfGoingOnBatteries>false</StopIfGoingOnBatteries>
    <StartWhenAvailable>true</StartWhenAvailable>
    <ExecutionTimeLimit>PT1H</ExecutionTimeLimit>
    <Enabled>true</Enabled>
  </Settings>
  <Actions Context="Author"><Exec><Command>%s</Command><Arguments>%s</Arguments></Exec></Actions>
</Task>
`

// updaterDefinition is the task for program, encoded as the Task Scheduler wants it. It first starts 15 minutes from now.
func updaterDefinition(program string, now time.Time) ([]byte, error) {
	var path bytes.Buffer
	if err := xml.EscapeText(&path, []byte(program)); err != nil {
		return nil, err
	}
	text := fmt.Sprintf(updaterTask, now.Add(15*time.Minute).Format("2006-01-02T15:04:05"), path.String(), strings.Join(updaterArguments, " "))
	out := []byte{0xff, 0xfe}
	for _, unit := range utf16.Encode([]rune(text)) {
		out = binary.LittleEndian.AppendUint16(out, unit)
	}
	return out, nil
}

// schtasks is the Task Scheduler on the command line, by its full path, because it gets administrator rights.
func (h services) schtasks(ctx context.Context, args ...string) error {
	_, err := h.run(ctx, filepath.Join(systemFolder(), "schtasks.exe"), args...)
	return err
}

func (h services) installUpdater(ctx context.Context) error {
	text, err := updaterDefinition(h.program(), time.Now())
	if err != nil {
		return err
	}
	// Only administrators write to the folder of the program.
	f, err := os.CreateTemp(filepath.Dir(h.program()), "task-*.xml")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(text)
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	// A task that someone else made under this name must not lend its owner to the new one.
	if err := h.removeUpdater(ctx); err != nil {
		return err
	}
	return h.schtasks(ctx, "/create", "/tn", UpdaterName, "/xml", f.Name())
}

func (h services) removeUpdater(ctx context.Context) error {
	if !h.hasUpdater(ctx) {
		return nil
	}
	return h.schtasks(ctx, "/delete", "/tn", UpdaterName, "/f")
}

func (h services) hasUpdater(ctx context.Context) bool {
	// The services of the system do not belong to another root.
	return h.root == "" && h.schtasks(ctx, "/query", "/tn", UpdaterName) == nil
}

// updaterCompanions is empty: the definition of the task is no file.
func (h services) updaterCompanions() []selfupdate.Companion { return nil }

func (h services) renewUpdater(context.Context) error { return nil }

func systemFolder() string {
	dir, err := windows.GetSystemDirectory()
	if err != nil {
		return `C:\Windows\System32`
	}
	return dir
}
