package runx

import (
	"bufio"
	"fmt"
	"io"
	"strings"
)

// A prompt is shown only when stdin and stdout are terminals; reeve never
// opens /dev/tty.

// ReadAnswer also reports whether the line ended with a newline; a nil in
// has run out.
func ReadAnswer(in *bufio.Reader) (answer string, ended bool) {
	if in == nil {
		return "", false
	}
	line, _ := in.ReadString('\n') // on EOF or an error, line holds what came
	return strings.TrimSpace(line), strings.HasSuffix(line, "\n")
}

// Ask ends the prompt's line when the input ran out before a newline.
func Ask(in *bufio.Reader, out io.Writer, prompt string) string {
	fmt.Fprint(out, prompt)
	answer, ended := ReadAnswer(in)
	if !ended {
		fmt.Fprintln(out)
	}
	return answer
}

func Yes(answer string) bool {
	a := strings.ToLower(answer)
	return a == "y" || a == "yes"
}
