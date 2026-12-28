package data

import (
	"bytes"
	"fmt"
	"io"
	"os"

	"github.com/modified7827/flare/config/model"
	yaml "go.yaml.in/yaml/v3"
)

func readConfigDocument(raw []byte) (*yaml.Node, model.Application, error) {
	var doc yaml.Node
	var app model.Application
	decoder := yaml.NewDecoder(bytes.NewReader(raw))
	if err := decoder.Decode(&doc); err != nil {
		return nil, app, err
	}
	if len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, app, fmt.Errorf("configuration must be a mapping")
	}
	var extra yaml.Node
	if err := decoder.Decode(&extra); err != io.EOF {
		return nil, app, fmt.Errorf("multiple YAML documents are not supported")
	}
	if err := doc.Decode(&app); err != nil {
		return nil, app, err
	}
	return &doc, app, nil
}

func requireRegularConfig(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("configuration must be a regular file; symbolic links are read-only")
	}
	return nil
}

// Aliases and merge keys can make a search edit mutate another section through
// a shared anchor. Refuse a changed save rather than guessing at that intent.
func rejectSharedConfigNodes(node *yaml.Node) error {
	if node.Kind == yaml.AliasNode || node.Tag == "!!merge" {
		return fmt.Errorf("configuration aliases/merge keys cannot be safely edited; original file retained")
	}
	for _, child := range node.Content {
		if err := rejectSharedConfigNodes(child); err != nil {
			return err
		}
	}
	return nil
}

func commitConfigDocument(path string, raw, out []byte, upgrading bool) error {
	return commitConfigDocumentWithBackup(path, raw, out, upgrading, retainSearchBackup)
}

func commitConfigDocumentWithBackup(path string, raw, out []byte, upgrading bool, backup func([]byte, bool) error) error {
	if err := requireRegularConfig(path); err != nil {
		return err
	}
	current, err := readFile(path)
	if err != nil || !bytes.Equal(raw, current) {
		return fmt.Errorf("configuration changed during save; reload and retry")
	}
	if err = backup(raw, upgrading); err != nil {
		return fmt.Errorf("backup: %w", err)
	}
	if err = requireRegularConfig(path); err != nil {
		return err
	}
	current, err = readFile(path)
	if err != nil || !bytes.Equal(raw, current) {
		return fmt.Errorf("configuration changed during save; reload and retry")
	}
	if !saveConfigAtomically(path, out) {
		return fmt.Errorf("atomic replacement failed; original backup retained")
	}
	invalidateFileCache("config")
	return nil
}
