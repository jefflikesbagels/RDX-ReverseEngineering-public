// Hackura provides the same local installer actions from a terminal and browser.
package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"time"

	"github.com/jefflikesbagels/RDX-ReverseEngineering-public/installer/internal/app"
	"github.com/jefflikesbagels/RDX-ReverseEngineering-public/installer/internal/gui"
)

const usage = `Hackura installer
  hackura [gui]       Open the local GUI. Use --no-open to print the link only.
  hackura doctor      Locate PowerShell 7, JDK 17, Android SDK and ADB
  hackura setup       Review SDK terms and fetch missing tools
  hackura setup-check  Prepare ADB and PowerShell 7 for T400 reports
  hackura setup-powershell  Prepare only PowerShell 7
  hackura setup-adb   Review SDK terms and fetch only USB connection tools
  hackura check       Inspect the single connected head unit
  hackura compat      Check compatibility and save a private report
  hackura build       Build a signed app from prepared local Java sources
  hackura verify      Verify the selected APK without connecting to a car
  hackura install     Review and install or update the selected APK
  hackura auto        Check, build, verify and prompt before installing
  hackura uninstall   Review and remove the selected app and its data
  hackura devices     Show saved Hackura phones and local IDs
  hackura rename      Change a saved nickname with --id and --name
  hackura logs        Copy saved Hackura logs to a private folder

Options after the command
  --root DIR          Trusted tester kit or repository root
  --target APP        hackura (default) or diagnostic
  --apk FILE          Signed APK, absolute or relative to the project root
  --version           Print installer version

Keep the vehicle parked. Only use a trusted local project on an authorized head unit.
`

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	code := run(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr)
	cancel()
	os.Exit(code)
}

func run(ctx context.Context, args []string, in io.Reader, out, stderr io.Writer) int {
	q := app.Request{Action: "gui"}
	if len(args) > 0 {
		switch args[0] {
		case "-h", "--help", "help":
			fmt.Fprint(out, usage)
			return 0
		case "--version", "version":
			fmt.Fprintln(out, app.Version)
			return 0
		}
		if !strings.HasPrefix(args[0], "-") {
			q.Action = args[0]
			args = args[1:]
		}
	}
	fs := flag.NewFlagSet("hackura", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { fmt.Fprint(stderr, usage) }
	fs.StringVar(&q.Root, "root", app.DefaultRoot(), "project root")
	fs.StringVar(&q.Target, "target", "hackura", "application")
	fs.StringVar(&q.APK, "apk", "", "signed APK")
	fs.StringVar(&q.ID, "id", "", "phone ID")
	fs.StringVar(&q.Name, "name", "", "nickname")
	noOpen := fs.Bool("no-open", false, "do not open the browser")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if fs.NArg() != 0 || (q.Target != "diagnostic" && q.Target != "hackura") || q.Action == "confirm" || q.Action == "cancel" {
		fmt.Fprint(stderr, usage)
		return 2
	}
	if q.Action == "gui" {
		if err := gui.Run(ctx, q, !*noOpen, out); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return 0
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	var engine app.Engine
	log := func(s string) { fmt.Fprintln(out, s) }
	for {
		r, err := engine.Run(ctx, q, log)
		if t := r.Tools; t != nil && (q.Action == "doctor" || q.Action == "confirm") {
			fmt.Fprintf(out, "JDK 17       %s\nAndroid SDK  %s\nADB          %s\nPowerShell 7 %s\n", orMissing(t.JavaHome), orMissing(t.SDK), orMissing(t.ADB), orMissing(t.PowerShell))
		}
		if c := r.Car; c != nil {
			fmt.Fprintf(out, "Model %q  •  API %d  •  Profile match %t\nHackura installed %t  •  Diagnostics installed %t\n", c.Model, c.API, c.Compatible, c.Hackura, c.Diagnostic)
			for _, reason := range c.Issues {
				fmt.Fprintln(out, "- "+reason)
			}
		}
		if cmp := r.Comparison; cmp != nil {
			fmt.Fprintf(out, "T400 comparison • %d fields • %d differences\n", len(cmp.Items), cmp.Mismatches)
			for _, item := range cmp.Items {
				if !item.OK {
					fmt.Fprintf(out, "- %s  observed %q  expected %q\n", item.Item, item.Car, item.Tested)
				}
			}
		}
		if a := r.APK; a != nil {
			fmt.Fprintf(out, "Package %s (%s)\nAPK %s\nSHA-256 %s\n", a.Package, a.Label, a.Path, a.SHA256)
		}
		for _, p := range r.Phones {
			fmt.Fprintf(out, "%s   %q   main=%t\n", p.ID, p.Name, p.Main)
		}
		if r.Report != "" {
			fmt.Fprintln(out, "Saved", r.Report)
		}
		if err != nil {
			fmt.Fprintln(stderr, "Stopped:", err)
			return 1
		}
		fmt.Fprintln(out, r.Summary)
		if r.Ticket == "" {
			if t := r.Tools; q.Action == "doctor" && t != nil && (t.JavaHome == "" || t.SDK == "" || t.ADB == "" || t.PowerShell == "") {
				return 1
			}
			return 0
		}
		fmt.Fprint(out, "Type YES to confirm, or Enter to cancel: ")
		answer, err := bufio.NewReader(in).ReadString('\n')
		if err != nil || strings.TrimSpace(answer) != "YES" {
			fmt.Fprintln(out, "Cancelled before applying changes.")
			return 2
		}
		q = app.Request{Action: "confirm", Ticket: r.Ticket}
	}
}

func orMissing(s string) string {
	if s == "" {
		return "missing"
	}
	return s
}
