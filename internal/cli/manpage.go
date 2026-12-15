package cli

import (
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
)

// newManpageCommand writes the manpages into --dir, or the main page to standard output without it.
func newManpageCommand(program *cobracli.Program) *cobra.Command {
	var dir string
	cmd := &cobra.Command{
		Use:   "manpage",
		Short: "Write the manpages into a directory, or the main page to standard output",
		RunE: func(c *cobra.Command, _ []string) error {
			out := dir
			if out == "" {
				tmp, err := os.MkdirTemp("", "qrelay-man-")
				if err != nil {
					return err
				}
				defer func() { _ = os.RemoveAll(tmp) }()
				out = tmp
			}
			err := program.Manpage(out, `\fBqrelay help\fP prints the same topics, some in a short form; this page has the complete text.`,
				manpageTree)
			if err != nil || dir != "" {
				return err
			}
			page, err := os.ReadFile(filepath.Join(out, "qrelay.1"))
			if err != nil {
				return err
			}
			if program.Format() == output.FormatTable {
				_, err = c.OutOrStdout().Write(page)
				return err
			}
			return output.Encode(c.OutOrStdout(), program.Format(),
				output.Object{Fields: []output.Field{{Name: "manpage", Value: string(page)}}})
		},
	}
	cmd.Flags().StringVar(&dir, "dir", "", "directory the manpages are written to")
	return cmd
}
