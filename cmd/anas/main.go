package main

import (
	"os"

	"github.com/anas-project/ANAS/internal/runner"
)

func main() {
	if len(os.Args) == 2 && os.Args[1] == runner.OwnerApplyFlag {
		if runner.RunOwnerApply() != nil {
			os.Exit(1)
		}
		return
	}
	if err := runner.Main(os.Args[1:]); err != nil {
		// A command that speaks the JSON contract has already written its
		// failure document to stdout. Printing the message again on stderr
		// would be harmless but repeating it here would also mean the exit
		// code came from log.Fatal rather than from the contract's table.
		if !runner.Reported(err) {
			runner.PrintError(err)
		}
		os.Exit(runner.ExitCode(err))
	}
}
