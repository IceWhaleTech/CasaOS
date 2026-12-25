package service

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	model2 "github.com/IceWhaleTech/CasaOS/service/model"
	"gotest.tools/assert"
)

func TestSharesConfigAccess(t *testing.T) {
	config := sharesConfig([]model2.SharesDBModel{
		{Path: "/DATA/Media", Anonymous: true},
		{Path: "/DATA/Private", Anonymous: false},
	})
	sections := strings.Split(config, "[Private]")
	assert.Equal(t, len(sections), 2)
	public, protected := sections[0], sections[1]

	assert.Assert(t, strings.Contains(public, "[Media]"))
	assert.Assert(t, strings.Contains(public, "guest ok = Yes"))
	assert.Assert(t, !strings.Contains(public, "valid users"))

	assert.Assert(t, strings.Contains(protected, "path = /DATA/Private"))
	assert.Assert(t, strings.Contains(protected, "guest ok = No"))
	assert.Assert(t, strings.Contains(protected, "valid users = "+ShareUsername))
	assert.Assert(t, !strings.Contains(protected, "guest ok = Yes"))
}

func TestFindAccessConflict(t *testing.T) {
	root := t.TempDir()
	private := filepath.Join(root, "data", "private")
	assert.NilError(t, os.MkdirAll(private, 0o755))
	assert.NilError(t, os.Mkdir(filepath.Join(root, "data2"), 0o755))
	link := filepath.Join(root, "link")
	assert.NilError(t, os.Symlink(private, link))
	data := filepath.Join(root, "data")

	open := []model2.SharesDBModel{{Path: data, Anonymous: true}}
	protected := []model2.SharesDBModel{{Path: private, Anonymous: false}}

	assert.Equal(t, findAccessConflict(open, private, false), data)
	assert.Equal(t, findAccessConflict(open, link, false), data)
	assert.Equal(t, findAccessConflict(open, filepath.Join(root, "data2"), false), "")
	assert.Equal(t, findAccessConflict(open, private, true), "")
	assert.Equal(t, findAccessConflict(open, data, false), "")

	assert.Equal(t, findAccessConflict(protected, data, true), private)
	assert.Equal(t, findAccessConflict(protected, "/", true), private)
	assert.Equal(t, findAccessConflict(protected, data, false), "")
}
