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
	group := &cobra.Command{Use: "auth", Short: "Log in, import cookies, check session status and log out"}
	group.AddCommand(a.login("login"), a.importCookies(), a.status("status"), a.logout("logout"))
	return group
}

type authSummary struct {
	Authenticated bool              `json:"authenticated"`
	User          map[string]string `json:"user"`
	BaseURL       string            `json:"base_url"`
	SessionFile   string            `json:"session_file"`
	Profile       *vle.Page         `json:"profile,omitempty"`
	interactive   bool
}

func isTerminal(v any) bool {
	f, ok := v.(*os.File)
	return ok && term.IsTerminal(int(f.Fd()))
}

func renderAuthText(w io.Writer, x authSummary) error {
	name := x.User["name"]
	id := x.User["id"]
	switch {
	case name != "" && id != "":
		if _, e := fmt.Fprintf(w, "Logged in as %s (ID: %s)\n", name, id); e != nil {
			return e
		}
	case name != "":
		if _, e := fmt.Fprintf(w, "Logged in as %s\n", name); e != nil {
			return e
		}
	default:
		if _, e := fmt.Fprintln(w, "Logged in."); e != nil {
			return e
		}
	}
	if _, e := fmt.Fprintf(w, "Session saved to: %s\n", x.SessionFile); e != nil {
		return e
	}
	if x.interactive {
		if _, e := fmt.Fprintln(w, "You can now return to your agent."); e != nil {
			return e
		}
	}
	return nil
}

// authResult is the compact login/status payload; the full profile page is
// only included with --full (or via `vle account get`).
func (a *app) authResult(p vle.Page, full bool) authSummary {
	r := authSummary{Authenticated: true, User: vle.CurrentUser(p), BaseURL: a.base, SessionFile: a.session}
	if full {
		cp := p
		r.Profile = &cp
	}
	return r
}

func (a *app) login(use string) *cobra.Command {
	var username, passwordEnv string
	var stdin, full bool
	c := cmd(use, "Log in with username and password (prompt, --password-stdin or --password-env)", 0, func(_ *cobra.Command, _ []string) error {
		if strings.TrimSpace(username) == "" {
			return &vle.Error{Code: "usage", Message: "--username is required", Hint: a.loginHint()}
		}
		if stdin && passwordEnv != "" {
			return usage("use only one of --password-stdin and --password-env")
		}
		var password string
		interactive := false
		switch {
		case passwordEnv != "":
			v, ok := os.LookupEnv(passwordEnv)
			if !ok || v == "" {
				return &vle.Error{Code: "usage", Message: "environment variable " + passwordEnv + " is not set or empty", Hint: "Ask the user to export the password in the environment this command runs in, or have them run the login in their own terminal."}
			}
			password = v
		case stdin:
			b, e := io.ReadAll(io.LimitReader(a.in, 1<<20))
			if e != nil {
				return e
			}
			password = strings.TrimSuffix(strings.TrimSuffix(string(b), "\n"), "\r")
		default:
			f, ok := a.in.(*os.File)
			if !ok || !term.IsTerminal(int(f.Fd())) {
				return &vle.Error{Code: "usage", Message: "no terminal for the password prompt", Hint: a.loginHint()}
			}
			interactive = true
			if !a.formatExplicit && a.isTTY(a.err) {
				a.humanErr = true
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
		res := a.authResult(p, full)
		res.interactive = interactive
		if interactive && !a.formatExplicit && !full && a.isTTY(a.out) {
			if e = a.save(); e != nil {
				return &vle.Error{Code: "session_write", Message: e.Error(), Data: res}
			}
			return renderAuthText(a.out, res)
		}
		return a.output(res, nil)
	})
	c.Flags().StringVarP(&username, "username", "u", "", "Account username")
	c.Flags().BoolVar(&stdin, "password-stdin", false, "Read the password from stdin; never saved")
	c.Flags().StringVar(&passwordEnv, "password-env", "", "Read the password from this environment variable, e.g. VLE_PASSWORD; never saved")
	c.Flags().BoolVar(&full, "full", false, "Include the full profile page")
	c.Example = "  vle login -u USERNAME                                  # prompts for the password\n" +
		"  vle login -u USERNAME --password-env VLE_PASSWORD      # non-interactive (agents, scripts)\n" +
		"  secret-tool lookup vle pw | vle login -u USERNAME --password-stdin"
	return c
}

func (a *app) importCookies() *cobra.Command {
	var cookieFile string
	var full bool
	c := cmd("import", "Import a browser Cookie header from stdin or --file", 0, func(_ *cobra.Command, _ []string) error {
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
		return a.output(a.authResult(p, full), nil)
	})
	c.Flags().StringVar(&cookieFile, "file", "", "File containing the Cookie header (NAME=VALUE; NAME2=VALUE2)")
	c.Flags().BoolVar(&full, "full", false, "Include the full profile page")
	return c
}

func (a *app) status(use string) *cobra.Command {
	var full bool
	c := cmd(use, "Check whether the saved session is logged in (exit 3 if not)", 0, func(_ *cobra.Command, _ []string) error {
		c, e := a.getClient(true)
		if e != nil {
			return e
		}
		p, e := c.Get(a.ctx, "/user", nil)
		if e != nil {
			return e
		}
		return a.output(a.authResult(p, full), nil)
	})
	c.Flags().BoolVar(&full, "full", false, "Include the full profile page")
	return c
}

func (a *app) logout(use string) *cobra.Command {
	var remote bool
	c := cmd(use, "Remove the local session; --remote also logs out on the server", 0, func(_ *cobra.Command, _ []string) error {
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
	c.Flags().BoolVar(&remote, "remote", false, "Also request server logout")
	return c
}

// exe returns a copy-pasteable path to this binary for hints.
func exe() string {
	p, e := os.Executable()
	if e != nil || p == "" {
		return "vle"
	}
	if strings.ContainsAny(p, " '\"") {
		return `"` + p + `"`
	}
	return p
}

func (a *app) loginHint() string {
	v := exe()
	if a.session != defaultSession() {
		v += " --session " + a.session
	}
	return "Not logged in. Human with a terminal: `" + v + " login -u USERNAME` (prompts for the password). " +
		"Agent/script without a terminal: ask the user to set VLE_PASSWORD, then `" + v + " login -u USERNAME --password-env VLE_PASSWORD`; " +
		"or import a browser Cookie header with `" + v + " auth import --file COOKIE_FILE`. Never put the password on the command line."
}
