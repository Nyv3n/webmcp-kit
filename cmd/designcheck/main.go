// Command designcheck reports colour literals outside the token and colour files, unsafe icon data and
// unknown icon names, as configured in design.config.json.
//
// Usage: designcheck -config design.config.json
//
// Exit status: 0 without findings, 1 with findings, 2 when the configuration or a file cannot be read.
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/Nyv3n/webmcp-kit/testkit/design"
)

func main() {
	config := flag.String("config", "design.config.json", "path of the design check configuration")
	flag.Parse()

	cfg, err := design.LoadConfig(*config)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	findings, err := design.Check(cfg)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	for _, f := range findings {
		fmt.Println(f)
	}
	if len(findings) > 0 {
		fmt.Fprintf(os.Stderr, "%d design finding(s); fix them or list each in the exceptions file with a reason\n", len(findings))
		os.Exit(1)
	}
	fmt.Println("design check: no findings")
}
