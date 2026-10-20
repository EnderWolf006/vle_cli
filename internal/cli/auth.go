package cli

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"github.com/zycdu/vle-cli/internal/vle"
	"golang.org/x/term"
)

func (a *app) auth() *cobra.Command {
	group := &cobra.Command{Use: "auth", Short: "Explicit login, cookie import, session status and logout"}
	var username string
	var stdin bool
	login := cmd("login", "Log in interactively or with --username and --password-stdin", 0, func(_ *cobra.Command, _ []string) error {
		if strings.TrimSpace(username) == "" {
			return usage("--username is required")
		}
		var password string
		if stdin {
			b, e := io.ReadAll(io.LimitReader(a.in, 1<<20))
			if e != nil {
				return e
			}
			password = strings.TrimSuffix(strings.TrimSuffix(string(b), "\n"), "\r")
		} else {
			f, ok := a.in.(*os.File)
			if !ok || !term.IsTerminal(int(f.Fd())) {
				return usage("use --password-stdin when stdin is not a terminal")
			}
			fmt.Fprint(a.err, "Password: ")
			b, e := term.ReadPassword(int(f.Fd()))
			fmt.Fprintln(a.err)
			if e != nil {
				return e
			}
			password = string(b)
		}
		c, e := a.getClient(false)
		if e != nil {
			return e
		}
		p, e := c.Login(a.ctx, username, password)
		if e != nil {
			return e
		}
		a.loaded = true
		return a.output(map[string]any{"authenticated": true, "profile": p, "session_file": a.session}, nil)
	})
	login.Flags().StringVar(&username, "username", "", "Account username")
	login.Flags().BoolVar(&stdin, "password-stdin", false, "Read password from stdin; never saved")
	var cookieFile string
	imp := cmd("import", "Import a Cookie header from stdin or --file", 0, func(_ *cobra.Command, _ []string) error {
		var b []byte
		var e error
		if cookieFile != "" {
			b, e = os.ReadFile(cookieFile)
		} else {
			b, e = io.ReadAll(io.LimitReader(a.in, 1<<20))
		}
		if e != nil {
			return e
		}
		c, e := a.getClient(false)
		if e != nil {
			return e
		}
		if e = c.ImportCookies(string(b)); e != nil {
			return e
		}
		p, e := c.Get(a.ctx, "/user", nil)
		if e != nil {
			return e
		}
		return a.output(map[string]any{"authenticated": true, "profile": p, "session_file": a.session}, nil)
	})
	imp.Flags().StringVar(&cookieFile, "file", "", "File containing the Cookie header")
	status := cmd("status", "Validate saved session against the profile page", 0, func(_ *cobra.Command, _ []string) error {
		c, e := a.getClient(true)
		if e != nil {
			return e
		}
		p, e := c.Get(a.ctx, "/user", nil)
		return a.output(map[string]any{"authenticated": true, "profile": p, "session_file": a.session}, e)
	})
	var remote bool
	logout := cmd("logout", "Remove local session; optionally invalidate server session", 0, func(_ *cobra.Command, _ []string) error {
		if remote {
			c, e := a.getClient(true)
			if e != nil {
				return e
			}
			_, e = c.Get(a.ctx, "/user/logout", nil)
			if e != nil && vle.Code(e) != "auth" {
				return e
			}
		}
		e := os.Remove(a.session)
		if e != nil && !os.IsNotExist(e) {
			return e
		}
		return a.emit(map[string]any{"logged_out": true, "remote": remote})
	})
	logout.Flags().BoolVar(&remote, "remote", false, "Also request server logout")
	group.AddCommand(login, imp, status, logout)
	return group
}
