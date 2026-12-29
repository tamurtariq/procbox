package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"
)

const version = "0.6.0-alpha.1"
const usage = "ProcBox " + version + " | Windows and Linux dev server supervision\n\n" +
	"  procbox integrate install|status|remove claude|codex|opencode|all [--json]\n" +
	"  procbox start --name web --port 5173 [--http /health] [--timeout 15s] [--json] -- npm run dev\n" +
	"  procbox run --name web [--port 5173] -- npm run dev\n" +
	"  procbox status [name] [--id RUN_ID] [--json]\n" +
	"  procbox wait NAME [--id RUN_ID] [--http /health] [--timeout 15s] [--json]\n" +
	"  procbox logs NAME [--id RUN_ID] [--tail N] [--json]\n" +
	"  procbox stop NAME [--id RUN_ID] [--force] [--verify] [--json]\n\n" +
	"start checks TCP ownership and optionally waits for a loopback HTTP 2xx.\n" +
	"run stays in the foreground.\n" +
	"stop always verifies the job and any declared TCP port. --force permits\n" +
	"termination of remaining job members after a graceful stop attempt."

func cli(args []string) (int, error) {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		fmt.Println(usage)
		return 0, nil
	}
	if args[0] == "version" || args[0] == "--version" {
		fmt.Println(version)
		return 0, nil
	}
	s, err := here()
	if err != nil {
		return 1, err
	}
	action := args[0]
	args = args[1:]
	if action == "integrate" {
		return integrate(s.dir, args)
	}
	f := flag.NewFlagSet(action, flag.ContinueOnError)
	if action == "run" || action == "start" || action == "_supervise" {
		name := f.String("name", "", "service name")
		port := f.Int("port", 0, "expected TCP port")
		var asJSON bool
		var probe readiness
		if action != "run" {
			probe.flags(f)
		}
		if action == "start" {
			f.BoolVar(&asJSON, "json", false, "machine-readable startup report")
		}
		if err = f.Parse(args); err != nil {
			return 1, err
		}
		if f.NArg() == 0 {
			return 1, errors.New("expected a command after --")
		}
		if action != "run" && (*port < 1 || *port > 65535) {
			return 1, errors.New("start requires --port between 1 and 65535")
		}
		if action != "run" {
			if err := probe.validate(); err != nil {
				return 1, err
			}
		}
		if action == "start" {
			return s.start(*name, *port, f.Args(), asJSON, probe)
		}
		return s.run(*name, *port, f.Args(), action == "_supervise", probe)
	}
	if action != "status" && action != "stop" && action != "logs" && action != "wait" {
		return 1, errors.New(usage)
	}
	var name string
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		name = args[0]
		args = args[1:]
	}
	asJSON := f.Bool("json", false, "machine-readable output")
	q := request{Action: action}
	var probe readiness
	var lines int
	f.Func("id", "require this run ID", func(id string) error {
		if id == "" {
			return errors.New("run ID must not be empty")
		}
		q.ID = id
		return nil
	})
	if action == "wait" {
		q.Action = "status"
		probe.flags(f)
	}
	if action == "logs" {
		f.IntVar(&lines, "tail", maxLog, "maximum lines to print")
	}
	if action == "stop" {
		f.BoolVar(&q.Force, "force", false, "allow forced shutdown of owned processes")
		f.Bool("verify", true, "always enabled")
	}
	if err = f.Parse(args); err != nil {
		return 1, err
	}
	if f.NArg() == 1 && name == "" {
		name = f.Arg(0)
	} else if f.NArg() != 0 {
		return 1, errors.New("unexpected arguments")
	}
	names := []string{name}
	if action == "logs" && (lines < 1 || lines > maxLog) {
		return 1, fmt.Errorf("--tail must be between 1 and %d", maxLog)
	}
	if action == "wait" {
		if err := probe.validate(); err != nil {
			return 1, err
		}
	}
	if name == "" {
		if action != "status" || q.ID != "" {
			return 1, errors.New("service name required")
		}
		names, err = s.names()
		if err != nil {
			return 1, err
		}
	}
	reports := []report{}
	code := 0
	for _, n := range names {
		var r report
		if action == "wait" {
			r, err = probe.wait(func(deadline time.Time) (report, error) {
				return s.callUntil(n, q, deadline)
			})
			if err != nil {
				r.Name = n
				r.Error = err.Error()
				if r.ID == "" {
					r.Active = -1
					r.PortState = "unknown"
				}
			}
		} else {
			r, err = s.call(n, q)
			if err != nil {
				return 1, err
			}
		}
		if action == "logs" {
			if r.Error != "" {
				r.Log = ""
			} else {
				r.Log = lastLines(r.Log, lines)
			}
		}
		if r.Error != "" || action == "stop" && !r.Verified {
			code = 2
		}
		reports = append(reports, r)
	}
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		if action == "status" {
			return code, enc.Encode(reports)
		}
		return code, enc.Encode(reports[0])
	}
	if len(reports) == 0 {
		fmt.Println("No active jobs in", s.dir)
	}
	for _, r := range reports {
		if action == "logs" {
			fmt.Print(r.Log)
			if r.Error != "" {
				fmt.Fprintln(os.Stderr, r.Error)
			}
			continue
		}
		fmt.Printf("%s  id=%s  active=%d  pids=%v  tcp=%d (%s)", r.Name, r.ID, r.Active, r.PIDs, r.Port, r.PortState)
		if r.HTTPStatus != 0 {
			fmt.Printf("  http=%d", r.HTTPStatus)
		}
		if action == "stop" {
			fmt.Printf("  verified=%t  forced=%t", r.Verified, r.Forced)
		}
		fmt.Println()
		if r.Error != "" {
			fmt.Fprintln(os.Stderr, r.Error)
		}
	}
	return code, nil
}
func main() {
	code, err := cli(os.Args[1:])
	if err != nil {
		if code == 0 {
			code = 1
		}
		fmt.Fprintln(os.Stderr, "procbox:", err)
	}
	os.Exit(code)
}
