package intent_test

import (
	"slices"
	"testing"

	"github.com/MattJColes/feature-complete/internal/contract"
	"github.com/MattJColes/feature-complete/internal/runner/stages/intent"
)

func files(paths ...string) []contract.ChangedFile {
	out := make([]contract.ChangedFile, 0, len(paths))
	for _, p := range paths {
		out = append(out, contract.ChangedFile{Path: p, Status: "modified"})
	}
	return out
}

func TestClassify(t *testing.T) {
	cases := []struct {
		name    string
		files   []contract.ChangedFile
		class   intent.Class
		decided bool
		infra   []string
	}{
		{"a README and docs", files("README.md", "docs/guide/index.md", "docs/img/flow.png"), intent.DocsOnly, true, nil},
		{"licence and changelog", files("LICENSE", "CHANGELOG", "CONTRIBUTING.rst"), intent.DocsOnly, true, nil},
		{"nested docs folder", files("packages/web/docs/setup.adoc"), intent.DocsOnly, true, nil},
		{"CI and lint config", files(".github/workflows/ci.yml", ".golangci.yml", ".editorconfig"), intent.ConfigOnly, true, nil},
		{"config and docs", files(".gitignore", "README.md"), intent.ConfigOnly, true, nil},
		{"tooling config", files(".eslintrc.json", ".prettierrc", "renovate.json", "commitlint.config.cjs", ".vscode/settings.json"), intent.ConfigOnly, true, nil},
		{"the manifest and Feature Map", files(".feature-complete.yml", ".feature-complete/feature-map.md"), intent.ConfigOnly, true, nil},
		{"a CDK stack", files("cdk.json", "infra/lib/api-stack.ts"), intent.InfraOnly, true, []string{"cdk.json", "infra/lib/api-stack.ts"}},
		{"terraform", files("main.tf", "prod.tfvars", "modules/vpc/variables.tf", "live/terragrunt.hcl"), intent.InfraOnly, true, []string{"live/terragrunt.hcl", "main.tf", "modules/vpc/variables.tf", "prod.tfvars"}},
		{"helm and kubernetes", files("charts/app/Chart.yaml", "charts/app/values.yaml", "k8s/deployment.yaml"), intent.InfraOnly, true, []string{"charts/app/Chart.yaml", "charts/app/values.yaml", "k8s/deployment.yaml"}},
		{"pulumi and SAM", files("Pulumi.yaml", "Pulumi.prod.yaml", "template.yaml", "samconfig.toml"), intent.InfraOnly, true, []string{"Pulumi.prod.yaml", "Pulumi.yaml", "samconfig.toml", "template.yaml"}},
		{"cloudformation", files("cloudformation/db.yml", "stack.cfn.json"), intent.InfraOnly, true, []string{"cloudformation/db.yml", "stack.cfn.json"}},
		{"infra with its docs", files("terraform/main.tf", "README.md"), intent.InfraOnly, true, []string{"terraform/main.tf"}},
		{"source code", files("src/app/page.tsx"), "", false, nil},
		{"a dependency list is not docs", files("requirements.txt"), "", false, nil},
		{"code and its stack", files("src/api/void.ts", "infra/lib/api-stack.ts"), "", false, []string{"infra/lib/api-stack.ts"}},
		{"code beside config", files("cmd/app/main.go", ".github/workflows/ci.yml"), "", false, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := intent.Classify(tc.files)
			if got.Class != tc.class || got.Decided != tc.decided {
				t.Errorf("Classify = %+v, want class %q decided %v", got, tc.class, tc.decided)
			}
			if !slices.Equal(got.Infra, tc.infra) {
				t.Errorf("infra = %v, want %v", got.Infra, tc.infra)
			}
		})
	}
}

func TestARenameTakesTheStrongerKind(t *testing.T) {
	moved := []contract.ChangedFile{{Path: "docs/stack.md", PreviousPath: "infra/stack.ts", Status: "renamed"}}
	if got := intent.Classify(moved); got.Class != intent.InfraOnly {
		t.Errorf("moving infrastructure into docs/ is still an infrastructure change: %+v", got)
	}
}

func TestClassifyReadsTheOldPathOfARename(t *testing.T) {
	moved := []contract.ChangedFile{{Path: "docs/old-handler.md", PreviousPath: "src/handler.go", Status: "renamed"}}
	if got := intent.Classify(moved); got.Decided {
		t.Errorf("moving code into docs/ removes code, so the rules cannot decide: %+v", got)
	}
}
