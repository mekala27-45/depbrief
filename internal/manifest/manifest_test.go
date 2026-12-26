package manifest

import (
	"strings"
	"testing"
)

func TestPackageJSON(t *testing.T) {
	m, err := Parse("package.json", []byte(`{"name":"app","dependencies":{"@scope/pkg":"^2.0.0"},"devDependencies":{"vite":"^5.0.0"}}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Deps) != 2 || m.Deps[0].Name != "@scope/pkg" {
		t.Fatalf("unexpected deps: %+v", m.Deps)
	}
}

func TestGoModRefusesUnclosedBlock(t *testing.T) {
	_, err := Parse("go.mod", []byte("module example.com/app\n\nrequire (\n\tgithub.com/a/b v1.0.0\n"))
	if err == nil || !strings.Contains(err.Error(), "never closed") {
		t.Fatalf("expected unclosed block refusal, got %v", err)
	}
}

func TestCargoTargetDependencies(t *testing.T) {
	m, err := Parse("Cargo.toml", []byte("[dependencies]\nserde = \"1.0\"\n\n[target.'cfg(unix)'.dependencies]\nopenssl = \"0.10\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Deps) != 2 {
		t.Fatalf("expected target dependency included, got %+v", m.Deps)
	}
}

func TestPyprojectPoetry(t *testing.T) {
	m, err := Parse("pyproject.toml", []byte("[tool.poetry.dependencies]\npython = \"^3.11\"\nrequests = \"^2.31\"\n\n[tool.poetry.group.dev.dependencies]\npytest = \"^8.0\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Deps) != 2 {
		t.Fatalf("python itself should be skipped, got %+v", m.Deps)
	}
}

func TestUnknownFormatRefused(t *testing.T) {
	if _, err := Parse("deps.txt", []byte("requests==2.31")); err == nil {
		t.Fatal("unknown format should be refused")
	}
}
