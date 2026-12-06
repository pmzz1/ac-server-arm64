package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/pmzz1/ac-server-arm64/ac-hub/internal/strackerimport"
)

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintf(os.Stderr, "import-stracker: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string, stdout, stderr *os.File) error {
	fs := flag.NewFlagSet("import-stracker", flag.ContinueOnError)
	fs.SetOutput(stderr)

	hubDBPath := fs.String("db", "", "path to target AC Hub SQLite database")
	strackerDBPath := fs.String("src", "", "path to source Stracker SQLite database (stracker.db3)")
	if err := fs.Parse(args); err != nil {
		return err
	}

	if *hubDBPath == "" || *strackerDBPath == "" {
		fs.Usage()
		return fmt.Errorf("both -db and -src are required")
	}

	stats, err := strackerimport.Run(*hubDBPath, *strackerDBPath)
	if err != nil {
		return err
	}

	fmt.Fprintf(stdout,
		"import complete: drivers=%d tracks=%d cars=%d sessions=%d laps_imported=%d laps_skipped=%d\n",
		stats.Drivers,
		stats.Tracks,
		stats.Cars,
		stats.Sessions,
		stats.LapsImported,
		stats.LapsSkipped,
	)
	return nil
}
