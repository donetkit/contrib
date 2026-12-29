package config

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/donetkit/contrib/utils/files"
	"go.yaml.in/yaml/v4"
)

type YMLConfig struct {
}

func (c *YMLConfig) LoadFullPath(filePath string, data interface{}) error {
	if filePath == "" {
		return errors.New("file path is empty")
	}
	file, err := os.Open(filePath)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	if err = yaml.NewDecoder(file).Decode(data); err != nil {
		return err
	}
	return nil
}

func (c *YMLConfig) SaveFullPath(filePath string, data interface{}) error {
	if filePath == "" {
		return errors.New("file path is empty")
	}
	// Encode before replacing the file so an encoding error preserves the current config.
	b, err := yaml.Marshal(data)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(filePath), ".config-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if current, statErr := os.Stat(filePath); statErr == nil {
		if err := tmp.Chmod(current.Mode().Perm()); err != nil {
			_ = tmp.Close()
			return err
		}
	}
	if _, err := tmp.Write(b); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), filePath)
}

func (c *YMLConfig) Load(filePath, fileName string, data interface{}, save ...bool) error {
	if filePath == "" {
		return errors.New("file path is empty")
	}
	if fileName == "" {
		return errors.New("file name is empty")
	}
	err := c.LoadFullPath(filepath.Join(files.CurrentPath, filePath, fileName), data)
	if errors.Is(err, os.ErrNotExist) && len(save) > 0 && save[0] {
		if saveErr := c.Save(filePath, fileName, data); saveErr != nil {
			return saveErr
		}
	}
	return err
}

func (c *YMLConfig) Save(filePath, fileName string, data interface{}) error {
	if filePath == "" {
		return errors.New("file path is empty")
	}
	if fileName == "" {
		return errors.New("file name is empty")
	}
	dir := filepath.Join(files.CurrentPath, filePath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	return c.SaveFullPath(filepath.Join(dir, fileName), data)
}
