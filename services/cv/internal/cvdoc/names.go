package cvdoc

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// commonWords are tool names that are also ordinary words ("Go live", "react to incidents", "at the helm").
var commonWords = map[string]bool{
	"go": true, "node": true, "flux": true, "react": true, "helm": true, "tempo": true, "vault": true, "chef": true,
	"puppet": true, "oracle": true, "envoy": true, "alloy": true, "jest": true, "mocha": true, "svelte": true,
	"angular": true, "nomad": true, "bash": true, "python": true, "windows": true, "claude": true, "gemini": true, "sass": true,
}

// tools are the tools skillmap.json names: those that prove an umbrella requirement and those of a family.
var tools []string

// init runs after match.go's, which reads the skill map's names.
func init() {
	add := func(tool string) {
		if !slices.ContainsFunc(tools, func(have string) bool { return SameSkill(have, tool) }) {
			tools = append(tools, tool)
		}
	}
	for _, list := range skillMap.Covers {
		for _, tool := range list {
			add(tool)
		}
	}
	for _, group := range skillMap.Close {
		for _, tool := range group.Tools {
			add(tool)
		}
	}
	slices.Sort(tools)
}

// Names is every name of skill: its own spelling, then the other names skillmap.json gives it ("k8s" for
// Kubernetes).
func Names(skill string) []string {
	skill = strings.TrimSpace(skill)
	names := []string{skill}
	key := skillKey(skill)
	for _, group := range skillMap.Same {
		if fold(group[0]) != key {
			continue
		}
		for _, name := range group {
			if !slices.ContainsFunc(names, func(have string) bool { return strings.EqualFold(have, name) }) {
				names = append(names, name)
			}
		}
	}
	return names
}

// NamesSkill reports whether text names skill under any of its names, as a whole word. A name that is also an
// ordinary word counts only capitalized and not as the text's first word, so "go live" and "React to alerts" name
// no tool.
func NamesSkill(text, skill string) bool {
	for _, name := range Names(skill) {
		if name != "" && namesWord(text, name) {
			return true
		}
	}
	return false
}

func namesWord(text, name string) bool {
	if !commonWords[lc(name)] {
		return HasWord(text, name)
	}
	for _, at := range wordPattern(name).FindAllStringSubmatchIndex(text, -1) {
		first, _ := utf8.DecodeRuneInString(text[at[4]:])
		if unicode.IsUpper(first) && strings.TrimSpace(text[:at[4]]) != "" {
			return true
		}
	}
	return false
}

// ToolsNotShown are the skill map's tools that skills do not show, under any name or through a tool that proves
// them (EKS shows Kubernetes).
func ToolsNotShown(skills []string) []string {
	have := map[string]string{}
	for _, skill := range skills {
		if key := skillKey(skill); key != "" {
			have[key] = skill
		}
	}
	missing := []string{}
	for _, tool := range tools {
		if !covered(tool, have) {
			missing = append(missing, tool)
		}
	}
	return missing
}
