package runner

import (
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/anas-project/ANAS/internal/hostsetup"
)

func printDoctorChecks(out *os.File, checks []hostsetup.Check) {
	fmt.Fprintln(out, emphasize(out, "ANAS environment check"))
	levels := map[string]messageLevel{"ok": levelOK, "note": levelNote, "warning": levelWarning, "error": levelError}
	for _, c := range checks {
		level := levels[c.Level]
		label := fmt.Sprintf("%-8s", level.label())
		if colorEnabled(out) {
			label = "\x1b[1m" + level.color() + label + "\x1b[0m"
		}
		fmt.Fprintf(out, "  %s %s\n", label, c.Summary)
		if c.Fix != "" {
			fmt.Fprintf(out, "  %8s fix: %s\n", "", c.Fix)
		}
	}
}

func runDoctor(args []string, jsonMode bool) error {
	fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	install := fs.Bool("install", false, "install missing software (Debian and Ubuntu)")
	speedup := fs.Bool("chinese-speedup", false, "download packages from the TUNA mirror ("+hostsetup.TUNAMirror+")")
	dockerSource := fs.String("docker-source", hostsetup.DockerSourceDistro, "where Docker comes from: distro or docker-ce")
	yes := fs.Bool("y", false, "install without asking")
	fs.BoolVar(yes, "yes", false, "install without asking")
	registerJSONFlag(fs)
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		return usageErrorf("usage: anas doctor [--install [--docker-source distro|docker-ce] [--chinese-speedup] [-y]] [--json]")
	}
	env := hostsetup.HostEnv()
	checks := hostsetup.Collect(env)
	installed := []string{}
	if *install {
		groups := hostsetup.Missing(checks)
		if len(groups) > 0 {
			plan, err := hostsetup.BuildInstallPlan(env, groups, *dockerSource, *speedup)
			if err != nil {
				return preconditionErrorf("install_unsupported", "%v", err)
			}
			if !jsonMode {
				printDoctorChecks(os.Stdout, checks)
				fmt.Println()
				hostsetup.PrintInstallPlan(os.Stdout, plan, env.EUID != 0)
			}
			if err := confirmDestructive("Run these steps now", *yes); err != nil {
				return err
			}
			if err := hostsetup.RunInstallPlan(plan, env.EUID, os.Stderr); err != nil {
				return failuref("install_failed", "%v", err)
			}
			installed = plan.Packages
			checks = hostsetup.Collect(env)
		}
	}
	if jsonMode {
		if hostsetup.HasErrors(checks) {
			e := preconditionErrorf("environment_incomplete", "the host is missing software ANAS needs")
			e.Detail = map[string]any{"checks": checks, "installed": installed}
			return e
		}
		return emitOK(map[string]any{"checks": checks, "installed": installed})
	} else {
		printDoctorChecks(os.Stdout, checks)
		if !*install && len(hostsetup.Missing(checks)) > 0 {
			fmt.Println()
			printLevel(os.Stdout, levelNote, "fix the items above with: anas doctor --install   (add --chinese-speedup to download from the TUNA mirror)")
		}
	}
	if hostsetup.HasErrors(checks) {
		return preconditionErrorf("environment_incomplete", "the host is missing software ANAS needs")
	}
	return nil
}
