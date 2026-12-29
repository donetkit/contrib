package files

import (
	"errors"
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

var CurrentPath = getCurrentPath()

// getCurrentPath 获取当前文件的路径，直接返回string
func getCurrentPath() string {
	cwd, e := os.Getwd()
	if e != nil {
		panic(e)
	}
	return cwd
}

func FileExists(path string) (bool, error) {
	_, err := os.Stat(path)
	if err == nil {
		return true, nil
	}
	if os.IsNotExist(err) {
		return false, nil
	}
	return false, err
}

// CopyFile 拷贝文件
func CopyFile(src, dst string) bool {
	if src == "" || dst == "" {
		return false
	}
	in, err := os.Open(src)
	if err != nil {
		return false
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	if dest, err := os.Stat(dst); err == nil && os.SameFile(info, dest) {
		return true
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		return false
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, info.Mode().Perm())
	if err != nil {
		return false
	}
	_, err = io.Copy(out, in)
	return out.Close() == nil && err == nil
}

// CopyPath copies a directory tree, rejecting nested destinations.
func CopyPath(src, dst string) bool {
	if src == "" || dst == "" {
		return false
	}
	root, err := filepath.Abs(src)
	if err != nil {
		return false
	}
	target, err := filepath.Abs(dst)
	if err != nil {
		return false
	}
	if rel, err := filepath.Rel(root, target); err == nil && filepath.IsLocal(rel) {
		return false
	}
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return false
	}
	err = filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		dest := filepath.Join(target, rel)
		if entry.IsDir() {
			return os.MkdirAll(dest, 0755)
		}
		if !CopyFile(path, dest) {
			return errors.New(path + " copy failed")
		}
		return nil
	})
	return err == nil
}

// GetFileInfo 获取文件信息
func GetFileInfo(src string) os.FileInfo {
	if fileInfo, e := os.Stat(src); e != nil {
		if os.IsNotExist(e) {
			return nil
		}
		return nil
	} else {
		return fileInfo
	}
}

func WriteFile(filePath, content string) error { return os.WriteFile(filePath, []byte(content), 0644) }

func RemoveFile(filePath string) error {
	return os.Remove(filePath)
}

func DirDot() string {
	if runtime.GOOS == "windows" {
		return "\\"
	} else {
		return "/"
	}
}

func GetCurrentDirectory() string {
	dir, err := filepath.Abs(filepath.Dir(os.Args[0])) //返回绝对路径  filepath.Dir(os.Args[0])去除最后一个元素的路径
	if err != nil {
		log.Fatal(err)
	}
	return strings.Replace(dir, "\\", "/", -1) //将\替换成/
}

func PathExists(path string) (bool, error) { return FileExists(path) }

func CreateDir(filePath string) error {
	err := os.MkdirAll(filePath, 0755)
	if err != nil {
		return err
	}
	return nil
}

// IsNotExistMkDir create a directory if it does not exist
func IsNotExistMkDir(src string) error {
	notExist, err := PathExists(src)
	if err != nil {
		return err
	}
	if !notExist {
		if err = MkDir(src); err != nil {
			return err
		}
	}
	return nil
}

// MkDir create a directory
func MkDir(src string) error {
	err := os.MkdirAll(src, os.FileMode(0755))
	if err != nil {
		return err
	}

	return nil
}
