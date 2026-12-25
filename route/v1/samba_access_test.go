package v1

import (
	"strings"
	"testing"

	"github.com/IceWhaleTech/CasaOS/model"
	"gotest.tools/assert"
)

func TestIsAnonymousDefaultsToOpen(t *testing.T) {
	yes, no := true, false
	assert.Assert(t, isAnonymous(model.ShareRequest{}))
	assert.Assert(t, isAnonymous(model.ShareRequest{Anonymous: &yes}))
	assert.Assert(t, !isAnonymous(model.ShareRequest{Anonymous: &no}))
}

func TestValidSharePassword(t *testing.T) {
	assert.Assert(t, validSharePassword("a b$c`d'é,"))
	assert.Assert(t, !validSharePassword("short"))
	assert.Assert(t, !validSharePassword("line\nbreak"))
	assert.Assert(t, !validSharePassword(strings.Repeat("a", 128)))
}
