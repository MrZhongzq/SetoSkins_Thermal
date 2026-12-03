// Package atomicfile 提供「唯一名字的临时文件 + fsync + rename」的原子写入。
//   - 唯一名字: 多个写入者并存时各自 rename 的都是完整文件, 只是后写的覆盖先写的
//   - fsync: 写到一半遇到强制重启时, 不会留下 0 字节或半截文件
package atomicfile

import (
	"os"
	"path/filepath"
)

// Write 把 data 原子地写到 path, 权限为 perm。
func Write(path string, data []byte, perm os.FileMode) error {
	f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp.*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(tmp, perm)
	}
	if err == nil {
		err = os.Rename(tmp, path)
	}
	if err != nil {
		os.Remove(tmp)
	}
	return err
}
