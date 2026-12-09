package stacks

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/sebastian-struecker/reeve/internal/fsx"
)

var (
	// includeBuild doesn't match.
	gradleInclude = regexp.MustCompile(`(?m)^\s*include\b\s*\(?([^)\n]*)\)?\s*$`)
	gradleLiteral = regexp.MustCompile(`^\s*(?:'([^'$]*)'|"([^"$]*)")\s*$`)
	// A block comment may hold an include.
	gradleBlock = regexp.MustCompile(`(?s)/\*.*?\*/`)
	// An include under a condition may not apply.
	gradleBranch = regexp.MustCompile(`(?m)^\s*(?:if|when)\b`)
)

func gradleSettingsFile(root string) string {
	for _, f := range []string{"settings.gradle.kts", "settings.gradle"} {
		if fsx.IsFile(filepath.Join(root, f)) {
			return filepath.Join(root, f)
		}
	}
	return ""
}

// gradleSettings maps ":a" and "a" to folder a, ":a:b" to a/b. A projectDir
// assignment, a non-literal or multi-line include, or an if or when means
// reeve can't tell.
func gradleSettings(root string) ([]string, bool) {
	f := gradleSettingsFile(root)
	if f == "" {
		return nil, false
	}
	data, err := os.ReadFile(f)
	text := gradleBlock.ReplaceAllString(string(data), "")
	if err != nil || strings.Contains(text, "projectDir") || gradleBranch.MatchString(text) {
		return nil, false
	}
	var members []string
	for _, m := range gradleInclude.FindAllStringSubmatch(text, -1) {
		args := strings.TrimSpace(m[1])
		if args == "" || strings.HasSuffix(args, ",") {
			return nil, false
		}
		for _, a := range strings.Split(args, ",") {
			lit := gradleLiteral.FindStringSubmatch(a)
			if lit == nil {
				return nil, false
			}
			p := lit[1] + lit[2]
			members = append(members, strings.ReplaceAll(strings.TrimPrefix(p, ":"), ":", "/"))
		}
	}
	return members, len(members) > 0
}

// gradleProject adds the included projects' build files at the root, so a
// settings-only root still finds a plugin declared in app/build.gradle.kts.
func gradleProject(repoRoot, dir, recognised string) string {
	var b strings.Builder
	b.WriteString(recognised)
	add := func(folder string) {
		for _, f := range []string{"build.gradle.kts", "build.gradle"} {
			if data, err := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(folder), f)); err == nil {
				b.WriteString("\n")
				b.Write(data)
				return
			}
		}
	}
	add("")
	if dir == "" {
		members, _ := gradleSettings(repoRoot)
		for _, m := range members {
			add(m)
		}
	}
	return b.String()
}
