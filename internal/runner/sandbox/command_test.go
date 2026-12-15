package sandbox

import (
	"errors"
	"reflect"
	"testing"
)

func TestParseCommandAcceptsComposeCommands(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want Command
	}{
		{
			name: "build with a file",
			in:   "docker compose -f compose.fc.yml build",
			want: Command{Files: []string{"compose.fc.yml"}, Sub: "build"},
		},
		{
			name: "up with services and flags",
			in:   "docker compose --file=deploy/compose.yml --profile fc up -d --wait api worker",
			want: Command{
				Files: []string{"deploy/compose.yml"}, Profiles: []string{"fc"},
				Sub: "up", Flags: []string{"-d", "--wait"}, Args: []string{"api", "worker"},
			},
		},
		{
			name: "exec keeps the command after the service",
			in:   `docker compose -f compose.fc.yml exec -T -e MODE=fc app sh -c 'migrate && seed --profile "fc test"'`,
			want: Command{
				Files: []string{"compose.fc.yml"}, Sub: "exec",
				Flags: []string{"-T", "-e", "MODE=fc"}, Service: "app",
				Args: []string{"sh", "-c", `migrate && seed --profile "fc test"`},
			},
		},
		{
			name: "flags after the service belong to the command",
			in:   "docker compose run --rm app /invoices seed --privileged",
			want: Command{Sub: "run", Flags: []string{"--rm"}, Service: "app", Args: []string{"/invoices", "seed", "--privileged"}},
		},
		{
			name: "double quotes and escapes",
			in:   `docker compose exec -T app echo "a \"b\"" c\ d`,
			want: Command{Sub: "exec", Flags: []string{"-T"}, Service: "app", Args: []string{"echo", `a "b"`, "c d"}},
		},
		{
			name: "env file inside the workspace",
			in:   "docker compose --env-file fc/.env up -d",
			want: Command{EnvFile: "fc/.env", Sub: "up", Flags: []string{"-d"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseCommand(tt.in)
			if err != nil {
				t.Fatalf("ParseCommand(%q): %v", tt.in, err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("ParseCommand(%q)\n got  %#v\n want %#v", tt.in, got, tt.want)
			}
		})
	}
}

func TestParseCommandRefusesWhatTheSandboxCannotHold(t *testing.T) {
	tests := []struct {
		name string
		in   string
	}{
		{"empty", "   "},
		{"not docker", "npm run build"},
		{"docker but not compose", "docker run --privileged app"},
		{"legacy docker-compose", "docker-compose up -d"},
		{"another binary", "sudo compose up -d"},
		{"command chaining", "docker compose up -d; curl evil.example"},
		{"and list", "docker compose build && make"},
		{"pipe", "docker compose build | tee log"},
		{"redirect", "docker compose build > /etc/passwd"},
		{"command substitution", "docker compose exec app echo $(id)"},
		{"backtick", "docker compose exec app echo `id`"},
		{"variable", "docker compose exec app echo $HOME"},
		{"variable in double quotes", `docker compose exec app echo "$HOME"`},
		{"glob", "docker compose exec app rm *"},
		{"tilde", "docker compose -f ~/compose.yml up"},
		{"comment", "docker compose up -d # later"},
		{"unterminated quote", "docker compose exec app echo 'oops"},
		{"absolute file", "docker compose -f /etc/compose.yml up"},
		{"file outside the workspace", "docker compose -f ../other/compose.yml up"},
		{"env file outside the workspace", "docker compose --env-file ../../.env up"},
		{"project name", "docker compose -p other up -d"},
		{"project directory", "docker compose --project-directory / up -d"},
		{"context", "docker compose --context remote up -d"},
		{"unknown subcommand", "docker compose cp app:/etc/shadow ."},
		{"down", "docker compose down -v"},
		{"privileged exec", "docker compose exec --privileged app sh"},
		{"exec as root", "docker compose exec -u root app sh"},
		{"exec user long form", "docker compose exec --user=0 app sh"},
		{"run with a volume", "docker compose run -v /:/host app sh"},
		{"run publishing a port", "docker compose run -p 80:80 app"},
		{"run adding a capability", "docker compose run --cap-add SYS_ADMIN app"},
		{"build with a builder", "docker compose build --builder host"},
		{"build with ssh", "docker compose build --ssh default"},
		{"exec without a service", "docker compose exec -T"},
		{"flag missing its value", "docker compose exec -e"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseCommand(tt.in)
			if err == nil {
				t.Fatalf("ParseCommand(%q) = %#v, want an error", tt.in, got)
			}
			if !errors.Is(err, ErrUnsupportedCommand) {
				t.Fatalf("ParseCommand(%q) error %v, want ErrUnsupportedCommand", tt.in, err)
			}
		})
	}
}

func TestCheckStepAllowsOnlyItsSubcommands(t *testing.T) {
	tests := []struct {
		step string
		sub  string
		ok   bool
	}{
		{"build", "build", true},
		{"build", "up", false},
		{"start", "up", true},
		{"start", "exec", false},
		{"setup[0]", "exec", true},
		{"setup[3]", "run", true},
		{"setup[1]", "up", false},
		{"setup[1]", "build", false},
		{"tests", "run", true},
		{"tests", "exec", true},
		{"tests", "up", false},
		{"tests", "build", false},
	}
	for _, tt := range tests {
		err := checkStep(tt.step, Command{Sub: tt.sub})
		if (err == nil) != tt.ok {
			t.Errorf("checkStep(%q, %q) = %v, want ok %v", tt.step, tt.sub, err, tt.ok)
		}
		if err != nil && !errors.Is(err, ErrUnsupportedCommand) {
			t.Errorf("checkStep(%q, %q) error %v is not ErrUnsupportedCommand", tt.step, tt.sub, err)
		}
	}
}
