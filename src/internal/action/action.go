// Package action parses the action lists of onclick attributes (spec section
// 9.4).
package action

import (
	"fmt"
	"strings"
)

// Action is one parsed action.
type Action struct {
	Name   string // open, close, focus or quit
	Target string // id of the target without "#", or "" for none
}

// String returns the action as it would be written.
func (a Action) String() string {
	if a.Target == "" {
		return a.Name + "()"
	}
	return a.Name + "(#" + a.Target + ")"
}

// Parse parses an action list such as "close(); focus(#name)". Actions with
// an unknown name or a malformed target are left out and described in
// problems.
func Parse(src string) (actions []Action, problems []string) {
	for _, part := range strings.Split(src, ";") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		a, err := parseOne(part)
		if err != nil {
			problems = append(problems, fmt.Sprintf("action %q ignored: %v", part, err))
			continue
		}
		actions = append(actions, a)
	}
	return actions, problems
}

func parseOne(s string) (Action, error) {
	open := strings.IndexByte(s, '(')
	if open < 0 || !strings.HasSuffix(s, ")") {
		return Action{}, fmt.Errorf("expected name(...)")
	}
	a := Action{Name: strings.TrimSpace(s[:open])}
	arg := strings.TrimSpace(s[open+1 : len(s)-1])
	if arg != "" {
		id, ok := strings.CutPrefix(arg, "#")
		if !ok || id == "" || strings.ContainsAny(id, " \t\n#()") {
			return Action{}, fmt.Errorf("target must be written as #id")
		}
		a.Target = id
	}
	switch a.Name {
	case "open", "focus":
		if a.Target == "" {
			return Action{}, fmt.Errorf("%s needs a target", a.Name)
		}
	case "close":
	case "quit":
		if a.Target != "" {
			return Action{}, fmt.Errorf("quit takes no target")
		}
	default:
		return Action{}, fmt.Errorf("unknown action %q", a.Name)
	}
	return a, nil
}
