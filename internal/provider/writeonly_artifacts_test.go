package provider

// terraform-plugin-testing does not give access to the saved plan file, so this
// test serves the provider in-process and drives the CLI itself.

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/hashicorp/go-plugin"
	"github.com/hashicorp/go-version"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6/tf6server"
)

const secretAddress = "registry.terraform.io/charpand/mailboxorg"

// serveSecretProvider returns the TF_REATTACH_PROVIDERS value for the provider.
func serveSecretProvider(t *testing.T) string {
	t.Helper()
	// The in-process server logs at trace level unless told otherwise.
	t.Setenv("TF_LOG_SDK", "off")
	ctx, cancel := context.WithCancel(context.Background())
	reattach := make(chan *plugin.ReattachConfig)
	closed := make(chan struct{})
	served := make(chan error, 1)
	go func() {
		served <- tf6server.Serve(secretAddress, func() tfprotov6.ProviderServer {
			s, err := newSecretProvider()
			if err != nil {
				panic(err)
			}
			return s
		}, tf6server.WithDebug(ctx, reattach, closed))
	}()
	t.Cleanup(func() { cancel(); <-closed })

	var cfg *plugin.ReattachConfig
	select {
	case cfg = <-reattach:
	case err := <-served:
		t.Fatalf("serve provider: %v", err)
	}
	b, err := json.Marshal(map[string]any{secretAddress: map[string]any{
		"Protocol": string(cfg.Protocol), "ProtocolVersion": cfg.ProtocolVersion, "Pid": cfg.Pid, "Test": cfg.Test,
		"Addr": map[string]string{"Network": cfg.Addr.Network(), "String": cfg.Addr.String()},
	}})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

type cli struct {
	t        *testing.T
	bin, dir string
	env      []string
}

func (c cli) run(args ...string) []byte {
	c.t.Helper()
	cmd := exec.Command(c.bin, args...)
	cmd.Dir, cmd.Env = c.dir, c.env
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		c.t.Fatalf("%s %v: %v\n%s%s", c.bin, args, err, stdout.String(), stderr.String())
	}
	return stdout.Bytes()
}

// planContents returns every file in a saved plan, which is a zip archive.
func planContents(t *testing.T, file string) []byte {
	t.Helper()
	r, err := zip.OpenReader(file)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	var all []byte
	for _, f := range r.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, b...)
	}
	return all
}

func TestWriteOnlyValueInPlanAndStateFiles(t *testing.T) {
	bin := os.Getenv("TF_ACC_TERRAFORM_PATH")
	if bin == "" {
		var err error
		if bin, err = exec.LookPath("terraform"); err != nil {
			t.Fatal(err)
		}
	}
	out, err := exec.Command(bin, "version", "-json").Output()
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Version string `json:"terraform_version"`
	}
	if err := json.Unmarshal(out, &v); err != nil {
		t.Fatal(err)
	}
	if version.Must(version.NewVersion(v.Version)).LessThan(version.Must(version.NewVersion("1.11.0"))) {
		t.Skip("write-only attributes need 1.11")
	}

	const marker = "Zq7-marker-secret"
	const literalVariable = `variable "pw" {
  type      = string
  sensitive = true
}`
	const ephemeralVariable = `variable "pw" {
  type      = string
  sensitive = true
  ephemeral = true
}`
	for _, tc := range []struct {
		name, variable, value string
		inPlan                bool
	}{
		{name: "ephemeral variable", variable: ephemeralVariable, value: "var.pw"},
		// Not a provider fault, but users must know: the plan file keeps
		// ordinary variables and the configuration itself.
		{name: "ordinary variable", variable: literalVariable, value: "var.pw", inPlan: true},
		{name: "literal", value: `"` + marker + `"`, inPlan: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := secretAPI(t)
			dir := t.TempDir()
			config := `
terraform {
  required_providers {
    mailboxorg = { source = "` + secretAddress + `" }
  }
}
` + tc.variable + secretConfig(srv.URL, "password_wo = "+tc.value+"\npassword_wo_version = 1")
			if err := os.WriteFile(filepath.Join(dir, "main.tf"), []byte(config), 0o600); err != nil {
				t.Fatal(err)
			}
			env := append(os.Environ(), "TF_REATTACH_PROVIDERS="+serveSecretProvider(t), "CHECKPOINT_DISABLE=1", "TF_LOG=", "TF_CLI_ARGS=")
			if tc.variable != "" {
				env = append(env, "TF_VAR_pw="+marker)
			}
			tf := cli{t: t, bin: bin, dir: dir, env: env}

			// CLI trace logs must not contain the secret either.
			logFile := filepath.Join(dir, "cli.log")
			tf.env = append(tf.env, "TF_LOG=TRACE", "TF_LOG_PATH="+logFile)

			tf.run("init", "-input=false")
			tf.run("plan", "-input=false", "-out=saved.plan")
			plan := planContents(t, filepath.Join(dir, "saved.plan"))
			if got := bytes.Contains(plan, []byte(marker)); got != tc.inPlan {
				t.Errorf("secret in saved plan = %v, want %v", got, tc.inPlan)
			}
			tf.run("apply", "-input=false", "saved.plan")
			if got, want := sentPasswords(t, srv), "test.create "+marker; got != want {
				t.Errorf("passwords sent = %q, want %q", got, want)
			}
			state, err := os.ReadFile(filepath.Join(dir, "terraform.tfstate"))
			if err != nil {
				t.Fatal(err)
			}
			if bytes.Contains(state, []byte(marker)) {
				t.Error("secret found in state")
			}
			logs, err := os.ReadFile(logFile)
			if err != nil {
				t.Fatal(err)
			}
			if len(logs) == 0 || bytes.Contains(logs, []byte(marker)) {
				t.Errorf("CLI log is empty or contains the secret (%d bytes)", len(logs))
			}
		})
	}
}
