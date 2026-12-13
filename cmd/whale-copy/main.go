package main

import (
	"flag"
	"fmt"
	"os"

	"netease-music-mygo/internal/whale"
)

func main() {
	operation := flag.String("operation", "backup", "backup, restore or migrate")
	source := flag.String("source", "", "existing data or backup directory")
	destination := flag.String("destination", "", "new destination directory")
	flag.Parse()
	var report whale.Snapshot
	var err error
	switch {
	case *source == "" || *destination == "":
		err = fmt.Errorf("source and destination are required")
	case *operation == "backup":
		report, err = whale.CreateSnapshot(*source, *destination)
	case *operation == "restore":
		report, err = whale.RestoreSnapshot(*source, *destination)
	case *operation == "migrate":
		report, err = whale.MigrateSnapshot(*source, *destination)
	default:
		err = fmt.Errorf("unknown operation %q", *operation)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Printf("%s: %d songs, %d verified files\n", *operation, report.Songs, len(report.Files))
}
