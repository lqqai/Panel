package deploy

import (
	"os"
	"path/filepath"
	"strings"
)

// DetectedStack summarizes the framework/runtime detected inside a cloned repository directory.
type DetectedStack struct {
	Runtime    string `json:"runtime"` // compose | dockerfile | node | go | python | static
	Framework  string `json:"framework"`
	InstallCmd string `json:"install_cmd,omitempty"`
	BuildCmd   string `json:"build_cmd,omitempty"`
	StartCmd   string `json:"start_cmd,omitempty"`
	PortHint   int    `json:"port_hint,omitempty"`
}

func exists(dir, name string) bool {
	_, err := os.Stat(filepath.Join(dir, name))
	return err == nil
}

// DetectProject inspects dir and proposes a zero-config build/start plan (Nixpacks style).
func DetectProject(dir string) DetectedStack {
	for _, f := range []string{"docker-compose.yml", "docker-compose.yaml", "compose.yml", "compose.yaml"} {
		if exists(dir, f) {
			return DetectedStack{Runtime: "compose", Framework: "Docker Compose", StartCmd: "docker compose -f " + f + " up -d --build"}
		}
	}
	if exists(dir, "Dockerfile") {
		return DetectedStack{Runtime: "dockerfile", Framework: "Dockerfile", BuildCmd: "docker build -t app ."}
	}
	if exists(dir, "package.json") {
		raw, _ := os.ReadFile(filepath.Join(dir, "package.json"))
		txt := string(raw)
		if strings.Contains(txt, `"next"`) {
			return DetectedStack{Runtime: "node", Framework: "Next.js", InstallCmd: "npm install", BuildCmd: "npm run build", StartCmd: "npm start", PortHint: 3000}
		}
		if strings.Contains(txt, `"vite"`) {
			return DetectedStack{Runtime: "static", Framework: "Vite SPA", InstallCmd: "npm install", BuildCmd: "npm run build", PortHint: 80}
		}
		return DetectedStack{Runtime: "node", Framework: "Node.js", InstallCmd: "npm install", BuildCmd: "", StartCmd: "npm start", PortHint: 3000}
	}
	if exists(dir, "go.mod") {
		return DetectedStack{Runtime: "go", Framework: "Go", InstallCmd: "go mod download", BuildCmd: "go build -o app .", StartCmd: "./app", PortHint: 8080}
	}
	if exists(dir, "pyproject.toml") || exists(dir, "requirements.txt") {
		return DetectedStack{Runtime: "python", Framework: "Python", InstallCmd: "python3 -m venv .venv && .venv/bin/pip install -r requirements.txt", StartCmd: ".venv/bin/python app.py", PortHint: 8000}
	}
	if exists(dir, "index.html") {
		return DetectedStack{Runtime: "static", Framework: "Static HTML", PortHint: 80}
	}
	return DetectedStack{Runtime: "static", Framework: "Unknown"}
}
