// Command scorecard formats four evidence-based GRIT scores; it never chooses them.
package main

import (
	"errors"
	"fmt"
	"os"
	"strings"
)

const radar = `            Guts
             G
            /|\
           / | \
   Tenacity  |  Resilience
      T-------+-------R
           \ | /
            \|/
             I
         Initiative`

func scorecard(args []string) (string, error) {
	axes := [...]string{"Guts", "Resilience", "Initiative", "Tenacity"}
	if len(args) != len(axes) {
		return "", errors.New("usage: scorecard G R I T (each 1–5)")
	}
	var b strings.Builder
	fmt.Fprintf(&b, "```text\n%s\n\n", radar)
	total := 0
	for i, arg := range args {
		if len(arg) != 1 || arg[0] < '1' || arg[0] > '5' {
			return "", fmt.Errorf("%s: expected an integer 1–5", axes[i])
		}
		n := int(arg[0] - '0')
		total += n
		fmt.Fprintf(&b, "%c %-11s [%s%s] %d\n", axes[i][0], axes[i], strings.Repeat("#", n), strings.Repeat("-", 5-n), n)
	}
	fmt.Fprintf(&b, "\nTotal GRIT: %d / 20\n```\nLegend / 凡例:\n\n", total)
	b.WriteString("- Guts: 度胸・闘志\n- Resilience: 復元力・粘り強さ\n- Initiative: 自発性・主体性\n- Tenacity: 執念・やり切る力\n")
	return b.String(), nil
}

func main() {
	out, err := scorecard(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	fmt.Print(out)
}
