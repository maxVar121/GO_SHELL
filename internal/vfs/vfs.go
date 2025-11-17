package vfs

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"strings"
)

type NodeType string

const (
	Dir  NodeType = "dir"
	File NodeType = "file"
)

type Node struct {
	Name     string            `json:"name"`
	Type     NodeType          `json:"type"`
	Content  string            `json:"content,omitempty"`
	Children map[string]*Node  `json:"children,omitempty"`
	parent   *Node
}

type VFS struct {
	root *Node
	cwd  *Node
}

func LoadFromFile(filePath string) (*VFS, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("не удалось прочитать VFS-файл %q: %w", filePath, err)
	}

	var root Node
	if err := json.Unmarshal(data, &root); err != nil {
		return nil, fmt.Errorf("ошибка парсинга JSON: %w", err)
	}

	setParent(&root, nil)

	vfs := &VFS{
		root: &root,
		cwd:  &root,
	}
	return vfs, nil
}

func setParent(node *Node, parent *Node) {
	node.parent = parent
	if node.Type == Dir {
		for _, child := range node.Children {
			setParent(child, node)
		}
	}
}

func (vfs *VFS) ResolvePath(p string) (*Node, error) {
	if p == "" {
		return vfs.cwd, nil
	}

	var parts []string
	if path.IsAbs(p) || (len(p) > 0 && p[0] == '/') {
		parts = splitPath(p[1:])
		current := vfs.root
		return vfs.traverse(current, parts)
	}

	parts = splitPath(p)
	current := vfs.cwd
	return vfs.traverse(current, parts)
}

func splitPath(p string) []string {
	if p == "" {
		return []string{}
	}
	parts := strings.Split(p, "/")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		if part == "" || part == "." {
			continue
		}
		result = append(result, part)
	}
	return result
}

func (vfs *VFS) traverse(current *Node, parts []string) (*Node, error) {
	for _, part := range parts {
		if part == ".." {
			if current.parent != nil {
				current = current.parent
			}
			continue
		}

		if current.Type != Dir {
			return nil, fmt.Errorf("путь не является директорией")
		}

		child, ok := current.Children[part]
		if !ok {
			return nil, fmt.Errorf("путь не найден: %s", part)
		}
		current = child
	}
	return current, nil
}

func (vfs *VFS) List(p string) ([]string, error) {
	node, err := vfs.ResolvePath(p)
	if err != nil {
		return nil, err
	}
	if node.Type != Dir {
		return nil, fmt.Errorf("%s не является директорией", p)
	}

	names := make([]string, 0, len(node.Children))
	for name := range node.Children {
		names = append(names, name)
	}
	return names, nil
}

func (vfs *VFS) ChangeDir(p string) error {
	node, err := vfs.ResolvePath(p)
	if err != nil {
		return err
	}
	if node.Type != Dir {
		return fmt.Errorf("%s не является директорией", p)
	}
	vfs.cwd = node
	return nil
}

func (vfs *VFS) GetCWDPath() string {
	if vfs.cwd == vfs.root {
		return "/"
	}

	pathParts := []string{}
	current := vfs.cwd
	for current != vfs.root {
		pathParts = append([]string{current.Name}, pathParts...)
		current = current.parent
	}
	return "/" + strings.Join(pathParts, "/")
}

func (vfs *VFS) ReadFile(p string) (string, error) {
	node, err := vfs.ResolvePath(p)
	if err != nil {
		return "", err
	}
	if node.Type != File {
		return "", fmt.Errorf("%s не является файлом", p)
	}
	decoded, err := base64.StdEncoding.DecodeString(node.Content)
	if err != nil {
		return "", fmt.Errorf("ошибка декодирования содержимого файла: %w", err)
	}
	return string(decoded), nil
}

func (vfs *VFS) MakeDir(p string) error {
	parentPath := path.Dir(p)
	dirName := path.Base(p)

	parent, err := vfs.ResolvePath(parentPath)
	if err != nil {
		return err
	}
	if parent.Type != Dir {
		return fmt.Errorf("parent is not a directory")
	}
	if _, exists := parent.Children[dirName]; exists {
		return fmt.Errorf("directory already exists")
	}

	newDir := &Node{
		Name:     dirName,
		Type:     Dir,
		Children: make(map[string]*Node),
		parent:   parent,
	}
	parent.Children[dirName] = newDir
	return nil
}