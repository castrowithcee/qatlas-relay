package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/version"
)

func newVersionCommand(program *cobracli.Program) *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the version of qrelay",
		RunE: func(c *cobra.Command, _ []string) error {
			if program.Format() == output.FormatTable {
				_, err := fmt.Fprintf(c.OutOrStdout(), "qrelay %s\n", version.Version)
				return err
			}
			return output.Encode(c.OutOrStdout(), program.Format(),
				output.Object{Fields: []output.Field{{Name: "version", Value: version.Version}}})
		},
	}
}
