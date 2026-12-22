// File: "resources.go"

// Package resources resolves and loads skills, prompt templates and theme
// search paths shared by the run and TUI commands.
package resources

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/pkg/ext"
)

// Options configures resource resolution for one command invocation.
type Options struct {
	// Config is the effective configuration providing configured paths and packages.
	Config config.Config

	// WorkDir is the workspace directory used for project trust and resources.
	WorkDir string

	// Trusted enables project resource discovery.
	Trusted bool

	// SkillPaths are explicit skill paths from CLI flags (--skill).
	SkillPaths []string

	// NoSkills disables skill discovery (explicit and configured paths still load).
	NoSkills bool

	// PromptPaths are explicit prompt template paths from CLI flags (--prompt-template).
	PromptPaths []string

	// NoPrompts disables prompt template discovery (explicit and configured paths still load).
	NoPrompts bool

	// ThemePaths are explicit theme paths from CLI flags (--theme).
	ThemePaths []string

	// NoThemes disables user theme discovery (built-ins and explicit paths still load).
	NoThemes bool
}

// Resolved holds the loaded resources and ordered theme search paths.
type Resolved struct {
	// Skills are the merged valid skills.
	Skills []ext.Skill

	// Prompts are the merged prompt templates.
	Prompts []ext.Prompt

	// ThemePaths is the ordered theme file/directory search list.
	ThemePaths []string

	// Warnings lists configuration and skill validation warnings.
	Warnings []string
}

// Resolve discovers and loads skills and prompt templates and builds the
// ordered theme path list from configuration, packages, discovered roots and
// explicit paths.
func Resolve(opts Options) Resolved {
	res := Resolved{}
	cfgRes := opts.Config.ResolveResources()
	res.Warnings = append(res.Warnings, cfgRes.Warnings...)
	agentDir := cfgRes.AgentDir
	ws := strings.TrimSpace(opts.WorkDir)
	if ws == "" {
		ws = "."
	}

	var skillRoots []string
	var promptRoots []string
	if !opts.NoSkills {
		skillRoots = append(skillRoots,
			filepath.Join(agentDir, "skills"),
			cfgRes.ExtensionDir,
		)
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			skillRoots = append(skillRoots, filepath.Join(home, ".agents", "skills"))
		}
	}
	if !opts.NoPrompts {
		promptRoots = append(promptRoots, filepath.Join(agentDir, "prompts"))
	}
	if opts.Trusted {
		if !opts.NoSkills {
			skillRoots = append(skillRoots,
				filepath.Join(ws, ".agents", "skills"),
				filepath.Join(ws, ".we", "skills"),
				filepath.Join(ws, ".we", "ext"),
			)
		}
		if !opts.NoPrompts {
			promptRoots = append(promptRoots, filepath.Join(ws, ".we", "prompts"))
		}
	}

	baseSkills := ext.LoadSkills(skillRoots...)
	if !opts.NoSkills && len(cfgRes.PackageSkills) > 0 {
		baseSkills = mergeSkills(baseSkills, ext.LoadSkillPaths(cfgRes.PackageSkills...))
	}
	explicitSkills := append(append([]string(nil), cfgRes.SkillPaths...), opts.SkillPaths...)
	skills := mergeSkills(baseSkills, ext.LoadSkillPaths(explicitSkills...))
	validSkills := make([]ext.Skill, 0, len(skills))
	for _, sk := range skills {
		if strings.TrimSpace(sk.Path) != "" {
			_, ds, err := ext.ValidateSkill(sk.Path)
			if err != nil || len(ds) > 0 {
				reason := ""
				if err != nil {
					reason = err.Error()
				} else {
					reason = ds[0].Field + ": " + ds[0].Message
				}
				res.Warnings = append(res.Warnings, fmt.Sprintf("skill %q skipped: %s", sk.Name, reason))
				continue
			}
		}
		validSkills = append(validSkills, sk)
	}
	res.Skills = validSkills

	basePrompts := ext.LoadPrompts(promptRoots...)
	if !opts.NoPrompts && len(cfgRes.PackagePrompts) > 0 {
		basePrompts = mergePrompts(basePrompts, ext.LoadPromptPaths(cfgRes.PackagePrompts...))
	}
	explicitPrompts := append(append([]string(nil), cfgRes.PromptPaths...), opts.PromptPaths...)
	res.Prompts = mergePrompts(basePrompts, ext.LoadPromptPaths(explicitPrompts...))

	res.ThemePaths = append(res.ThemePaths, opts.ThemePaths...)
	res.ThemePaths = append(res.ThemePaths, cfgRes.ThemePaths...)
	if !opts.NoThemes {
		res.ThemePaths = append(res.ThemePaths, filepath.Join(agentDir, "themes"))
		res.ThemePaths = append(res.ThemePaths, cfgRes.PackageThemes...)
	}
	return res
}

// SkillCatalog converts loaded skills to system prompt catalog entries,
// excluding skills with disable-model-invocation.
func SkillCatalog(skills []ext.Skill) []core.SkillCatalogEntry {
	out := make([]core.SkillCatalogEntry, 0, len(skills))
	for _, sk := range skills {
		if sk.DisableModelInvocation {
			continue
		}
		out = append(out, core.SkillCatalogEntry{
			Name:        sk.Name,
			Description: sk.Description,
			Location:    sk.Path,
		})
	}
	return out
}

// ExpandCommand expands a leading /skill:<name> or /<prompt-template> command
// with arguments. It returns ("", false) when the leading token is not a
// known command or skill commands are disabled.
func ExpandCommand(line string, skills []ext.Skill, prompts []ext.Prompt, enableSkillCommands bool) (string, bool) {
	fields := strings.Fields(line)
	if len(fields) == 0 {
		return "", false
	}
	cmd := fields[0]
	args := strings.TrimSpace(strings.TrimPrefix(line, cmd))
	if strings.HasPrefix(cmd, "/skill:") {
		if !enableSkillCommands {
			return "", false
		}
		name := strings.TrimPrefix(cmd, "/skill:")
		for _, sk := range skills {
			if sk.Name == name {
				text := sk.Content
				if args != "" {
					text += "\n\n" + args
				}
				return text, true
			}
		}
		return "", false
	}
	name := strings.TrimPrefix(cmd, "/")
	for _, pr := range prompts {
		if pr.Name == name {
			return ext.ExpandPrompt(pr.Content, args), true
		}
	}
	return "", false
}

func mergeSkills(base, extra []ext.Skill) []ext.Skill {
	byName := map[string]ext.Skill{}
	for _, sk := range base {
		byName[sk.Name] = sk
	}
	for _, sk := range extra {
		byName[sk.Name] = sk
	}
	out := make([]ext.Skill, 0, len(byName))
	for _, sk := range byName {
		out = append(out, sk)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func mergePrompts(base, extra []ext.Prompt) []ext.Prompt {
	byName := map[string]ext.Prompt{}
	for _, pr := range base {
		byName[pr.Name] = pr
	}
	for _, pr := range extra {
		byName[pr.Name] = pr
	}
	out := make([]ext.Prompt, 0, len(byName))
	for _, pr := range byName {
		out = append(out, pr)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// EOF: "resources.go"
