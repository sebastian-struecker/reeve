package hook

import (
	"reflect"
	"strings"
	"testing"
)

func words(cmds []Cmd) [][]string {
	var out [][]string
	for _, c := range cmds {
		out = append(out, c.Words)
	}
	return out
}

func TestParseCommandsWords(t *testing.T) {
	t.Parallel()
	cases := []struct {
		in   string
		want [][]string
	}{
		{`git push`, [][]string{{"git", "push"}}},
		{`cd x && git push origin HEAD`, [][]string{{"cd", "x"}, {"git", "push", "origin", "HEAD"}}},
		{`a; b || c | d & e |& f`, [][]string{{"a"}, {"b"}, {"c"}, {"d"}, {"e"}, {"f"}}},
		{"a\nb", [][]string{{"a"}, {"b"}}},
		{`echo "git push"`, [][]string{{"echo", "git push"}}},
		{`echo 'git push --no-verify'`, [][]string{{"echo", "git push --no-verify"}}},
		{`git commit -m "don't use --no-verify"`, [][]string{{"git", "commit", "-m", "don't use --no-verify"}}},
		{`echo a\ b "x\"y" ''`, [][]string{{"echo", "a b", `x"y`, ""}}},
		{`(cd sub; git push)`, [][]string{{"cd", "sub"}, {"git", "push"}}},
		{`echo $(git push) done`, [][]string{{"git", "push"}, {"echo", "$(git push)", "done"}}},
		{"echo `git push`", [][]string{{"git", "push"}, {"echo", "`git push`"}}},
		{`echo "$(git push --no-verify)"`, [][]string{{"git", "push", "--no-verify"}, {"echo", "$(git push --no-verify)"}}},
		{`FOO=1 git push # a comment with git push`, [][]string{{"FOO=1", "git", "push"}}},
		{`echo $'a\'b'`, [][]string{{"echo", "a'b"}}},
		{`git $'\x70ush'`, [][]string{{"git", "push"}}},
		{`echo $'a\nb' $'\t' $'\101\x41\u00e9'`, [][]string{{"echo", "a\nb", "\t", "AAé"}}},
		{`echo $'\x24' $'\e' $'\q' $'\x' $'\c'`, [][]string{{"echo", "$", "\x1b", `\q`, `\x`, `\c`}}},
		{`echo $'\cA' $'\c\\x' $'\c\'x'`, [][]string{{"echo", "\x01", "\x1cx", "\x1c'x"}}},
		{`echo $'a\x00b' $'a\0b'`, [][]string{{"echo", "a", "a"}}},
		{`echo $''`, [][]string{{"echo", ""}}},
		{`echo ${HOME} $((1+2))`, [][]string{{"echo", "${HOME}", "$((1+2))"}}},
		{"git \\\npush", [][]string{{"git", "push"}}},
		{`echo "unterminated`, [][]string{{"echo", "unterminated"}}},
		{`git $"push" "cost $"`, [][]string{{"git", "push", "cost $"}}},
		{`echo "${x:-$(git push)}" ${y:-a}`, [][]string{{"git", "push"}, {"echo", "${x:-$(git push)}", "${y:-a}"}}},
		{`echo $((1 + $(git push)))`, [][]string{{"git", "push"}, {"echo", "$((1 + $(git push)))"}}},
		{`echo $((git push); ls)`, [][]string{{"git", "push"}, {"ls"}, {"echo", "$((git push); ls)"}}},
		{"echo `echo \\`git push\\``", [][]string{{"git", "push"}, {"echo", "`git push`"}, {"echo", "`echo \\`git push\\``"}}},
		{`echo "$(case x in x) git push;; esac)" b`, [][]string{{"case", "x", "in", "x"}, {"git", "push"}, {"esac"}, {"echo", "$(case x in x) git push;; esac)", "b"}}},
		{`echo "$(case x in esac)"; git push`, [][]string{{"case", "x", "in", "esac"}, {"echo", "$(case x in esac)"}, {"git", "push"}}},
		{`echo "$(command case x in)"; git push`, [][]string{{"command", "case", "x", "in"}, {"echo", "$(command case x in)"}, {"git", "push"}}},
		{`echo "${x:-$({ :; }; git push)}"`, [][]string{{"{", ":"}, {"}"}, {"git", "push"}, {"echo", "${x:-$({ :; }; git push)}"}}},
		{"echo \"${x:-`{ :; }; git push`}\"", [][]string{{"{", ":"}, {"}"}, {"git", "push"}, {"echo", "${x:-`{ :; }; git push`}"}}},
		{`echo "$(time case x in x) git push;; esac)"`, [][]string{{"time", "case", "x", "in", "x"}, {"git", "push"}, {"esac"}, {"echo", "$(time case x in x) git push;; esac)"}}},
		{`echo ${x/{/a}; git push`, [][]string{{"echo", "${x/{/a}"}, {"git", "push"}}},
		// Bytes stay bytes: a character of several is copied whole.
		{`rm tëst_ü.go "dä ö" 'ß' x\é $'ñ'`, [][]string{{"rm", "tëst_ü.go", "dä ö", "ß", "xé", "ñ"}}},
	}
	for _, c := range cases {
		got := words(ParseCommands(c.in))
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%q:\n got %q\nwant %q", c.in, got, c.want)
		}
	}
}

func TestParseCommandsRedirects(t *testing.T) {
	t.Parallel()
	cmds := ParseCommands(`echo hi > docs/a.txt 2>&1 >>log &>all <in`)
	if len(cmds) != 1 {
		t.Fatalf("got %d commands", len(cmds))
	}
	if got := cmds[0].Words; !reflect.DeepEqual(got, []string{"echo", "hi"}) {
		t.Errorf("words %q", got)
	}
	want := []Redirect{{Op: ">", Target: "docs/a.txt"}, {Op: ">&", Target: "1"}, {Op: ">>", Target: "log"}, {Op: "&>", Target: "all"}, {Op: "<", Target: "in"}}
	if got := cmds[0].Redirects; !reflect.DeepEqual(got, want) {
		t.Errorf("redirects %+v", got)
	}
}

func TestParseCommandsHeredocIsData(t *testing.T) {
	t.Parallel()
	in := "git commit -F - <<'EOF'\nfix: never git push --no-verify\nEOF\necho done"
	cmds := ParseCommands(in)
	got := words(cmds)
	want := [][]string{{"git", "commit", "-F", "-"}, {"echo", "done"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q", got)
	}
	if b := cmds[0].Redirects[0].Body; !strings.Contains(b, "never git push") {
		t.Fatalf("body %q", b)
	}
}

// Without quotes around its delimiter, the shell runs what a heredoc
// substitutes; an escaped $ or backquote stays text.
func TestParseCommandsHeredocExpands(t *testing.T) {
	t.Parallel()
	cmds := ParseCommands("cat <<EOF\nit's $(git push) \\$(a) \\`b\\`\nEOF\nls")
	if got := words(cmds); !reflect.DeepEqual(got, [][]string{{"cat"}, {"git", "push"}, {"ls"}}) {
		t.Fatalf("got %q", got)
	}
}

func TestParseCommandsTabHeredoc(t *testing.T) {
	t.Parallel()
	cmds := ParseCommands("cat <<-END > x\n\tgit push\n\tEND\nls")
	if got := words(cmds); !reflect.DeepEqual(got, [][]string{{"cat"}, {"ls"}}) {
		t.Fatalf("got %q", got)
	}
}

// Quoted glob characters match themselves, so the glob the shell matches
// escapes them; a word with none quoted has no entry.
func TestParseCommandsGlobs(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		in   string
		want map[string]string
	}{
		{`rm a*`, nil},
		{`rm "git push"`, nil},
		{`rm 'app/[id]'/*.test.ts`, map[string]string{"app/[id]/*.test.ts": `app/\[id\]/*.test.ts`}},
		{`rm "app/[id]/"*`, map[string]string{"app/[id]/*": `app/\[id\]/*`}},
		{`rm app/\[id\]/*`, map[string]string{"app/[id]/*": `app/\[id\]/*`}},
		{`rm 'a*'`, map[string]string{"a*": `a\*`}},
		{`rm 'ü[1]'/*`, map[string]string{"ü[1]/*": `ü\[1\]/*`}},
		{`rm "ü"*`, nil},
		{"rm '\xff[1]'/*", map[string]string{"\xff[1]/*": "\xff\\[1\\]/*"}}, // by byte, not by character
	} {
		if got := ParseCommands(tc.in)[0].Globs; !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: %q", tc.in, got)
		}
	}
}

// An unfinished command is read to its end, never a panic: the hook would
// let a call it can't read through.
func TestParseCommandsUnfinished(t *testing.T) {
	t.Parallel()
	for _, in := range []string{"$(`", "<(`", "echo $(echo `x", "$('", "$($'", "$(\"", "$(${", "$((", "$(\\", "rm a_test.go\necho $('", "echo $'x"} {
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("%q: %v", in, r)
				}
			}()
			ParseCommands(in)
		}()
	}
	if got := words(ParseCommands("rm a_test.go\necho $('")); len(got) == 0 || !reflect.DeepEqual(got[0], []string{"rm", "a_test.go"}) {
		t.Errorf("the first line: %q", got)
	}
}
