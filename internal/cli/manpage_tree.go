package cli

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// roffText makes a text from the command tree safe as roff source: no backslash escape, request or control
// line can come from it. Newlines stay, so a text keeps its lines.
func roffText(s string) string {
	s = strings.ReplaceAll(s, `\`, `\e`)
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		if strings.HasPrefix(l, ".") || strings.HasPrefix(l, "'") {
			lines[i] = `\&` + l
		}
	}
	return strings.Join(lines, "\n")
}

// roffName writes a flag or command name so that a hyphen is a minus sign, not a break point.
func roffName(s string) string {
	return strings.ReplaceAll(roffText(s), "-", `\-`)
}

func writeFlags(b *strings.Builder, fs *pflag.FlagSet) {
	fs.VisitAll(func(f *pflag.Flag) {
		if f.Hidden {
			return
		}
		b.WriteString(".TP\n")
		if f.Shorthand != "" {
			b.WriteString(`\fB\-` + roffName(f.Shorthand) + `\fP, `)
		}
		b.WriteString(`\fB\-\-` + roffName(f.Name) + `\fP` + "\n")
		b.WriteString(roffText(f.Usage) + "\n")
	})
}

func writeCommand(b *strings.Builder, c *cobra.Command) {
	b.WriteString(".SS " + roffName(c.CommandPath()) + "\n")
	b.WriteString(".PP\n\\fB" + roffText(c.UseLine()) + "\\fP\n")
	b.WriteString(".PP\n" + roffText(c.Short) + "\n")
	writeFlags(b, c.LocalNonPersistentFlags())
	for _, sub := range c.Commands() {
		if sub.IsAvailableCommand() {
			writeCommand(b, sub)
		}
	}
}

// manpageTree writes <root name>.1 into dir. Nothing in the header varies between runs.
func manpageTree(root *cobra.Command, dir string) error {
	name := root.Name()
	var b strings.Builder
	b.WriteString(".TH \"" + strings.ToUpper(name) + "\" \"1\"\n")
	b.WriteString(".SH NAME\n" + roffName(name) + " \\- " + roffText(root.Short) + "\n")
	b.WriteString(".SH SYNOPSIS\n\\fB" + roffText(root.UseLine()) + "\\fP\n")
	long := root.Long
	if long == "" {
		long = root.Short
	}
	b.WriteString(".SH DESCRIPTION\n" + roffText(long) + "\n")
	b.WriteString(".SH OPTIONS\n")
	writeFlags(&b, root.LocalFlags())
	b.WriteString(".SH COMMANDS\n")
	for _, sub := range root.Commands() {
		if sub.IsAvailableCommand() {
			writeCommand(&b, sub)
		}
	}
	return os.WriteFile(filepath.Join(dir, name+".1"), []byte(b.String()), 0o644)
}
