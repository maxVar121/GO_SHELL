package main

import (
	"bufio"
	"flag"
	"fmt"
	"go_shell/internal/vfs"
	"os"
	"os/user"
	"regexp"
	"sort"
	"strings"
)

type Config struct {
	VFSPath    string
	ScriptPath string
}

var globalVFS *vfs.VFS

func main() {
	var cfg Config
	flag.StringVar(&cfg.VFSPath, "vfs", "", "Путь к VFS JSON-файлу")
	flag.StringVar(&cfg.ScriptPath, "script", "", "Путь к стартовому скрипту")
	flag.Parse()

	fmt.Fprintf(os.Stderr, "[DEBUG] Конфигурация:\n")
	fmt.Fprintf(os.Stderr, "  VFS:    %q\n", cfg.VFSPath)
	fmt.Fprintf(os.Stderr, "  Script: %q\n", cfg.ScriptPath)
	fmt.Fprintln(os.Stderr)

	if cfg.VFSPath == "" {
		fmt.Fprintln(os.Stderr, "Ошибка: параметр --vfs обязателен на этапе 3")
		os.Exit(1)
	}

	var err error
	globalVFS, err = vfs.LoadFromFile(cfg.VFSPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Ошибка загрузки VFS: %v\n", err)
		os.Exit(1)
	}

	if cfg.ScriptPath != "" {
		if err := runScript(cfg.ScriptPath); err != nil {
			fmt.Fprintf(os.Stderr, "Ошибка выполнения скрипта: %v\n", err)
			os.Exit(1)
		}
		return
	}

	runREPL()
}

func runREPL() {
	reader := bufio.NewReader(os.Stdin)
	for {
		prompt := generateInvite()
		fmt.Print(prompt)

		input, err := reader.ReadString('\n')
		if err != nil {
			fmt.Fprintln(os.Stderr, "Ошибка чтения ввода:", err)
			continue
		}

		input = strings.TrimSuffix(input, "\n")
		input = expandEnvVars(input)

		if err := execCommand(input); err != nil {
			fmt.Fprintln(os.Stderr, "Ошибка:", err)
			continue
		}
	}
}

func runScript(scriptPath string) error {
	file, err := os.Open(scriptPath)
	if err != nil {
		return fmt.Errorf("не удалось открыть скрипт %q: %w", scriptPath, err)
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	lineNumber := 0

	for scanner.Scan() {
		lineNumber++
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		fmt.Println(line)
		expandedLine := expandEnvVars(line)
		if err := execCommand(expandedLine); err != nil {
			return fmt.Errorf("ошибка на строке %d: %w", lineNumber, err)
		}
	}

	return scanner.Err()
}

func expandEnvVars(input string) string {
	re := regexp.MustCompile(`\$([a-zA-Z_][a-zA-Z0-9_]*)|\$\{([a-zA-Z_][a-zA-Z0-9_]*)\}`)
	return re.ReplaceAllStringFunc(input, func(match string) string {
		var varName string
		if strings.HasPrefix(match, "${") {
			varName = match[2 : len(match)-1]
		} else {
			varName = match[1:]
		}
		return os.Getenv(varName)
	})
}

func execCommand(input string) error {
	args := strings.Fields(input)
	if len(args) == 0 {
		return nil
	}

	cmd := args[0]

	switch cmd {
	case "exit":
		os.Exit(0)

	case "ls":
		target := "."
		if len(args) > 1 {
			target = args[1]
		}
		entries, err := globalVFS.List(target)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			fmt.Println(entry)
		}

	case "cd":
		if len(args) < 2 {
			return globalVFS.ChangeDir("/")
		}
		if err := globalVFS.ChangeDir(args[1]); err != nil {
			return err
		}

	case "wc":
		if len(args) < 2 {
			return fmt.Errorf("usage: wc <file>")
		}
		content, err := globalVFS.ReadFile(args[1])
		if err != nil {
			return err
		}
		lines := strings.Count(content, "\n")
		words := len(strings.Fields(content))
		bytes := len(content)
		fmt.Printf("%d %d %d %s\n", lines, words, bytes, args[1])

	case "tree":
		root, err := globalVFS.ResolvePath(".")
		if err != nil {
			return err
		}
		printTree(root, "", true)

	case "mkdir":
		if len(args) < 2 {
			return fmt.Errorf("usage: mkdir <path>")
		}
		if err := globalVFS.MakeDir(args[1]); err != nil {
			return err
		}

	default:
		return fmt.Errorf("команда '%s' не поддерживается", cmd)
	}

	return nil
}

func printTree(node *vfs.Node, prefix string, isLast bool) {
	connector := "├── "
	if isLast {
		connector = "└── "
	}
	fmt.Println(prefix + connector + node.Name)
	if node.Type == vfs.Dir {
		keys := make([]string, 0, len(node.Children))
		for k := range node.Children {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for i, k := range keys {
			child := node.Children[k]
			isLastChild := i == len(keys)-1
			newPrefix := prefix
			if isLast {
				newPrefix += "    "
			} else {
				newPrefix += "│   "
			}
			printTree(child, newPrefix, isLastChild)
		}
	}
}

func generateInvite() string {
	currentUser, err := user.Current()
	if err != nil {
		return "user@vfs:/$ "
	}
	username := currentUser.Username
	if idx := strings.LastIndex(username, "\\"); idx != -1 {
		username = username[idx+1:]
	}

	hostName, _ := os.Hostname()
	if hostName == "" {
		hostName = "vfs"
	}

	cwdPath := globalVFS.GetCWDPath()
	if cwdPath == "/" {
		cwdPath = "~"
	} else if strings.HasPrefix(cwdPath, "/home") {
		cwdPath = "~" + cwdPath[5:]
	}

	return fmt.Sprintf("%s@%s:%s$ ", username, hostName, cwdPath)
}
//go run . --vfs vfs_with_files.json
//go run . --vfs vfs_with_files.json --script scripts/config_test_simple.txt
//go run . --vfs vfs_minimal.json --script scripts/vfs_test.txt go run . --vfs vfs_with_files.json --script scripts/vfs_test.txt go run . --vfs vfs_deep.json --script scripts/vfs_test.txt
//go run . --vfs vfs_deep.json --script scripts/commands_stage4.txt
//go run . --vfs vfs_with_files.json --script scripts/commands_stage5.txt
//go run . --vfs vfs_with_files.json --script scripts/final_test.txt