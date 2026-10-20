package cli

import (
	"github.com/spf13/cobra"
	"github.com/zycdu/vle-cli/internal/vle"
)

func (a *app) assignmentMaterials() *cobra.Command {
	var number int
	p := pageFlags{all: true}
	c := cmd("materials MODULE", "Find numbered assignment attachments and shared guidance with source evidence", 1, func(_ *cobra.Command, args []string) error {
		if number < 1 {
			return usage("assignment must be positive")
		}
		q, e := p.values(nil)
		if e != nil {
			return e
		}
		client, e := a.getClient(true)
		if e != nil {
			return e
		}
		path, e := client.ResolveModule(a.ctx, args[0])
		if e != nil {
			return e
		}
		pages, e := client.Pages(a.ctx, path, q, p.all, p.limit)
		return a.output(vle.AssignmentMaterials(pages, number), e)
	})
	p.bind(c)
	c.Flags().IntVar(&number, "assignment", 1, "Assignment/assessment number (positive integer)")
	return c
}
