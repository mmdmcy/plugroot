package main

// Start, stop, restart and logs for a declared service.

import (
	"fmt"
	"os"
	"strings"
	"time"
)

func cmdAction(ctx *Context, action string, args []string) (int, error) {
	if len(args) != 1 || strings.HasPrefix(args[0], "-") {
		fmt.Fprintf(os.Stderr, "usage: plugroot %s <service|all>\n", action)
		return 2, nil
	}
	target := args[0]
	services := ctx.servicesForTarget(target)
	if len(services) == 0 {
		fmt.Fprintf(os.Stderr, "unknown service: %s\n", target)
		return 2, nil
	}
	for _, s := range services {
		if !hasControl(s, action) {
			fmt.Fprintf(os.Stderr, "%s does not allow `%s`\n", s.ID, action)
			return 2, nil
		}
	}
	final := 0
	for _, s := range services {
		fmt.Printf("==> %s %s\n", s.ID, action)
		var out CmdOutput
		if action == "logs" {
			out = logsFor(ctx, s)
		} else {
			out = runFixedAction(ctx, s, action)
		}
		printCmdOutput(out)
		if out.Code != 0 {
			final = min(out.Code, 255)
		}
	}
	return final, nil
}

func hasControl(s Service, action string) bool {
	for _, control := range s.Controls {
		if control == action {
			return true
		}
	}
	return false
}

// composeArgs is `docker compose` for the service's directory and its
// compose.yaml.
func composeArgs(ctx *Context, s Service) ([]string, bool) {
	if s.Path == nil {
		return nil, false
	}
	dir := resolvePath(ctx.Root, *s.Path)
	return []string{"compose", "--project-directory", dir, "-f", joinPath(dir, "compose.yaml")}, true
}

// composeEnvValues is every environment value plus the service's env_file,
// passed to docker compose through its environment, never as --env-file.
func composeEnvValues(ctx *Context, s Service) map[string]string {
	values, _ := composeEnvValuesStrict(ctx, s)
	return values
}

func composeEnvValuesStrict(ctx *Context, s Service) (map[string]string, error) {
	values := make(map[string]string, len(ctx.EnvValues))
	for key, value := range ctx.EnvValues {
		values[key] = value
	}
	if s.EnvFile != nil {
		extra, err := loadEnvFileStrict(resolvePath(ctx.Root, *s.EnvFile))
		if err != nil {
			return nil, err
		}
		for key, value := range extra {
			values[key] = value
		}
	}
	return values, nil
}

func logsFor(ctx *Context, s Service) CmdOutput {
	return logsForWithTimeout(ctx, s, 0)
}

func logsForWithTimeout(ctx *Context, s Service, timeout time.Duration) CmdOutput {
	switch s.Kind {
	case "compose":
		args, ok := composeArgs(ctx, s)
		if !ok {
			return CmdOutput{Code: 2, Text: "compose service is missing path"}
		}
		envs, err := composeEnvValuesStrict(ctx, s)
		if err != nil {
			return CmdOutput{Code: 1, Text: err.Error()}
		}
		args = append(args, "logs", "--tail", "200", "--no-color")
		if timeout > 0 {
			return runCommandTimeout(timeout, "docker", args, "", envs)
		}
		return runCommandWithEnvValues("docker", args, "", envs)
	case "systemd":
		if timeout > 0 {
			return runCommandTimeout(timeout, "journalctl", []string{"-u", deref(s.Unit, ""), "-n", "200", "--no-pager"}, "", nil)
		}
		return runCommand("journalctl", []string{"-u", deref(s.Unit, ""), "-n", "200", "--no-pager"}, "", nil)
	case "user-systemd":
		prefix, ok := userSystemdPrefix(deref(s.User, ""))
		if !ok {
			return CmdOutput{Code: 2, Text: "user not found"}
		}
		if timeout > 0 {
			full := append(append(append([]string{}, prefix[1:]...), "journalctl"), "--user", "-u", deref(s.Unit, ""), "-n", "200", "--no-pager")
			return runCommandTimeout(timeout, prefix[0], full, "", nil)
		}
		return runPrefixedCommand(prefix, "journalctl", []string{"--user", "-u", deref(s.Unit, ""), "-n", "200", "--no-pager"})
	}
	return CmdOutput{Code: 2, Text: "logs unavailable for this service type"}
}

func runFixedAction(ctx *Context, s Service, action string) CmdOutput {
	return runFixedActionWithTimeout(ctx, s, action, 0)
}

func runFixedActionWithTimeout(ctx *Context, s Service, action string, timeout time.Duration) CmdOutput {
	switch s.Kind {
	case "compose":
		args, ok := composeArgs(ctx, s)
		if !ok {
			return CmdOutput{Code: 2, Text: "compose service is missing path"}
		}
		envs, err := composeEnvValuesStrict(ctx, s)
		if err != nil {
			return CmdOutput{Code: 1, Text: err.Error()}
		}
		switch action {
		case "start":
			args = append(args, "up", "-d")
		case "stop":
			args = append(args, "down")
		case "restart":
			args = append(args, "restart")
		default:
			return CmdOutput{Code: 2, Text: "unsupported action " + action}
		}
		if timeout > 0 {
			return runCommandTimeout(timeout, "docker", args, "", envs)
		}
		return runCommandWithEnvValues("docker", args, "", envs)
	case "systemd":
		switch action {
		case "start", "stop", "restart":
		default:
			return CmdOutput{Code: 2, Text: "unsupported action " + action}
		}
		if timeout > 0 {
			return runCommandTimeout(timeout, "systemctl", []string{action, deref(s.Unit, "")}, "", nil)
		}
		return runCommand("systemctl", []string{action, deref(s.Unit, "")}, "", nil)
	case "user-systemd":
		prefix, ok := userSystemdPrefix(deref(s.User, ""))
		if !ok {
			return CmdOutput{Code: 2, Text: "user not found"}
		}
		switch action {
		case "start", "stop", "restart":
		default:
			return CmdOutput{Code: 2, Text: "unsupported action " + action}
		}
		if timeout > 0 {
			full := append(append(append([]string{}, prefix[1:]...), "systemctl"), "--user", action, deref(s.Unit, ""))
			return runCommandTimeout(timeout, prefix[0], full, "", nil)
		}
		return runPrefixedCommand(prefix, "systemctl", []string{"--user", action, deref(s.Unit, "")})
	}
	return CmdOutput{Code: 2, Text: "this service type has no fixed action"}
}
