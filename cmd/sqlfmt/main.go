// Command sqlfmt reads SQL from standard input and writes it, formatted, to
// standard output.
//
//	echo "select a, b from t" | sqlfmt
package main

import (
	"fmt"
	"io"
	"os"

	"github.com/nisitkaswan/sqlfmt"
)

func main() {
	input, err := io.ReadAll(os.Stdin)
	if err != nil {
		fmt.Fprintln(os.Stderr, "sqlfmt:", err)
		os.Exit(1)
	}

	// Format returns no trailing newline; a terminal and most tools expect
	// one. Empty input produces no output at all.
	if out := sqlfmt.Format(string(input)); out != "" {
		fmt.Println(out)
	}
}
