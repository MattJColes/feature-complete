package intent

import (
	"path"
	"slices"
	"strings"

	"github.com/MattJColes/feature-complete/internal/contract"
)

// Class is what kind of change a pull request is. Every class but Runtime
// ends the run not_applicable, with the class as its reason.
type Class string

// The classes intake can give a change.
const (
	// Runtime is a change a user or an API client can see.
	Runtime Class = "runtime"
	// DocsOnly touches documentation only.
	DocsOnly Class = "docs_only"
	// ConfigOnly touches repository tooling, such as CI or lint settings,
	// and perhaps docs.
	ConfigOnly Class = "config_only"
	// InfraOnly touches infrastructure as code, and perhaps docs or tooling.
	InfraOnly Class = "infra_only"
	// LibraryInternal changes code with no visible effect. Only the triage
	// model gives this class, as path rules cannot tell it from Runtime.
	LibraryInternal Class = "library_internal"
)

// Intake is what the path rules made of a change's files.
type Intake struct {
	// Class is set when Decided is true.
	Class Class
	// Decided is false when the change touches code: only the triage model
	// can tell a runtime change from a library_internal one.
	Decided bool
	// Infra lists the infrastructure files, sorted. In a runtime change they
	// get no criteria and the result warns infra_not_verified.
	Infra []string
}

type kind int

// The kinds, strongest first: a renamed file takes the stronger of its two
// paths' kinds.
const (
	kindCode kind = iota
	kindInfra
	kindConfig
	kindDocs
)

// Classify applies the path rules to a change's files. A renamed file counts
// under its old path too, so moving code into docs/ still touches code.
func Classify(files []contract.ChangedFile) Intake {
	var code, config bool
	var infra []string
	for _, f := range files {
		k := fileKind(f.Path)
		if f.PreviousPath != "" {
			k = min(k, fileKind(f.PreviousPath))
		}
		switch k {
		case kindCode:
			code = true
		case kindConfig:
			config = true
		case kindInfra:
			infra = append(infra, f.Path)
		case kindDocs:
		}
	}
	slices.Sort(infra)
	switch {
	case code:
		return Intake{Infra: infra}
	case len(infra) > 0:
		return Intake{Class: InfraOnly, Decided: true, Infra: infra}
	case config:
		return Intake{Class: ConfigOnly, Decided: true}
	default:
		return Intake{Class: DocsOnly, Decided: true}
	}
}

// fileKind sorts one path. Documentation by extension wins, so infra/README.md
// is docs; then infrastructure, then tooling config, then docs folders.
// Anything else is code.
func fileKind(p string) kind {
	lower := strings.ToLower(p)
	base := path.Base(lower)
	dirs := strings.Split(path.Dir(lower), "/")
	switch {
	case isDocsFile(base):
		return kindDocs
	case isInfra(base, dirs):
		return kindInfra
	case isConfig(base, dirs):
		return kindConfig
	case hasDir(dirs, "docs", "doc"):
		return kindDocs
	default:
		return kindCode
	}
}

func isDocsFile(base string) bool {
	switch path.Ext(base) {
	case ".md", ".mdx", ".markdown", ".rst", ".adoc":
		return true
	}
	stem := strings.TrimSuffix(base, path.Ext(base))
	switch stem {
	case "license", "licence", "copying", "notice", "authors", "contributors", "changelog", "history":
		return true
	}
	return false
}

// isInfra reports whether a file is infrastructure as code: CDK, CloudFormation
// and SAM, Terraform, Pulumi, Helm or Kubernetes. The sandbox cannot deploy
// any of it, so it never gets criteria.
func isInfra(base string, dirs []string) bool {
	switch path.Ext(base) {
	case ".tf", ".tfvars", ".hcl":
		return true
	}
	switch base {
	case "cdk.json", "cdk.context.json", "pulumi.yaml", "pulumi.yml", "chart.yaml",
		"template.yaml", "template.yml", "samconfig.toml", "kustomization.yaml", "helmfile.yaml":
		return true
	}
	if strings.HasPrefix(base, "pulumi.") && (strings.HasSuffix(base, ".yaml") || strings.HasSuffix(base, ".yml")) {
		return true
	}
	for _, suffix := range []string{".cfn.json", ".cfn.yaml", ".cfn.yml", ".template.json"} {
		if strings.HasSuffix(base, suffix) {
			return true
		}
	}
	return hasDir(dirs, "infra", "infrastructure", "cdk", "terraform", "pulumi",
		"helm", "charts", "k8s", "kubernetes", "cloudformation", "cfn")
}

// isConfig reports whether a file configures repository tooling: CI, linters,
// formatters, editors, dependency bots, release tooling, or feature-complete
// itself. None of it changes what the app does.
func isConfig(base string, dirs []string) bool {
	if hasTopDir(dirs, ".github", ".gitlab", ".circleci", ".vscode", ".idea", ".devcontainer",
		".husky", ".changeset", ".feature-complete") {
		return true
	}
	switch base {
	case ".gitignore", ".gitattributes", ".editorconfig", ".pre-commit-config.yaml",
		".golangci.yml", ".golangci.yaml", "renovate.json", "codeowners", ".gitlab-ci.yml",
		"azure-pipelines.yml", ".travis.yml", "release-please-config.json",
		".release-please-manifest.json", ".feature-complete.yml", ".feature-complete.yaml",
		".markdownlint.json", ".markdownlint.yaml", ".yamllint", ".yamllint.yml":
		return true
	}
	for _, prefix := range []string{".eslintrc", ".prettierrc", ".stylelintrc", ".renovaterc",
		"commitlint.config.", ".commitlintrc", ".releaserc", "eslint.config.", "prettier.config."} {
		if strings.HasPrefix(base, prefix) {
			return true
		}
	}
	return false
}

func hasDir(dirs []string, names ...string) bool {
	for _, d := range dirs {
		if slices.Contains(names, d) {
			return true
		}
	}
	return false
}

func hasTopDir(dirs []string, names ...string) bool {
	return len(dirs) > 0 && slices.Contains(names, dirs[0])
}
