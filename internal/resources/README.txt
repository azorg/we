package resources // import "github.com/azorg/we/internal/resources"

Package resources resolves and loads skills, prompt templates and theme search
paths shared by the run and TUI commands.

FUNCTIONS

func ExpandCommand(line string, skills []ext.Skill, prompts []ext.Prompt, enableSkillCommands bool) (string, bool)
    ExpandCommand expands a leading /skill:<name> or /<prompt-template> command
    with arguments. It returns ("", false) when the leading token is not a known
    command or skill commands are disabled.

func SkillCatalog(skills []ext.Skill) []core.SkillCatalogEntry
    SkillCatalog converts loaded skills to system prompt catalog entries,
    excluding skills with disable-model-invocation.


TYPES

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
    Options configures resource resolution for one command invocation.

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
    Resolved holds the loaded resources and ordered theme search paths.

func Resolve(opts Options) Resolved
    Resolve discovers and loads skills and prompt templates and builds the
    ordered theme path list from configuration, packages, discovered roots and
    explicit paths.

