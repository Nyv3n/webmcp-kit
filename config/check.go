package config

import (
	"fmt"
	"io"
	"strings"
)

// RunCheck implements an app's check-config command: it runs load (which reads the configuration exactly
// as serve does) and the extra checks, prints every problem on its own line or "ok", and returns the exit
// code (0 or 1). It opens no listener and writes no file; load may print the effective settings with
// WriteSettings.
func RunCheck(w io.Writer, load func() error, extra ...func() error) int {
	var problems []string
	add := func(err error) {
		if err == nil {
			return
		}
		for _, line := range strings.Split(err.Error(), "\n") {
			if line = strings.TrimSpace(line); line != "" {
				problems = append(problems, line)
			}
		}
	}
	add(load())
	for _, f := range extra {
		add(f())
	}
	if len(problems) > 0 {
		_, _ = fmt.Fprintln(w, strings.Join(problems, "\n"))
		return 1
	}
	_, _ = fmt.Fprintln(w, "ok")
	return 0
}

// WriteSettings prints settings as NAME=value lines.
func WriteSettings(w io.Writer, s []Setting) {
	for _, x := range s {
		_, _ = fmt.Fprintf(w, "%s=%s\n", x.Name, x.Value)
	}
}

// Problems splits an error returned by Finish into its lines.
func Problems(err error) []string {
	if err == nil {
		return nil
	}
	var out []string
	for _, l := range strings.Split(err.Error(), "\n") {
		if l != "" {
			out = append(out, l)
		}
	}
	return out
}

